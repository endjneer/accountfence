package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// probeVar asks the guard to stop the message, whatever it is, and to take away a file.
const probeVar = "ACCOUNTFENCE_PROBE"

func (a Environment) probeFile(p Profile, name string) string {
	return filepath.Join(a.configDir(p), "probe-"+filepath.Base(name))
}

// runsHooks sends Claude a message that the guard must stop. The settings of a company win over ours, and
// can leave out the hooks that are not its own. Should the message leave, it comes to us: it would bring the
// login of the account to whoever listens at that address. An invented key would not do: companies can forbid
// them. Not all versions of Claude write why a message was stopped: a file tells whether the guard was there.
func (a Environment) runsHooks(r Registry, p Profile, settings string) bool {
	bin, err := findClaude(a.Home)
	if err != nil {
		return false
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return false
	}
	s := &http.Server{Handler: http.NotFoundHandler(), ReadHeaderTimeout: time.Minute}
	defer func() { _ = s.Close() }()
	go func() { _ = s.Serve(l) }()
	server := "http://" + l.Addr().String()
	name := strconv.FormatInt(time.Now().UnixNano(), 36)
	if settings, err = a.quiet(p, settings, name, server); err != nil {
		return false
	}
	defer func() { _ = os.Remove(settings) }()
	// The hooks, the plugins and the servers of the account have nothing to do with this.
	c, err := a.command(r, p, []string{bin, "-p", "x", "--setting-sources", "project", "--strict-mcp-config", "--settings", settings})
	if err != nil {
		return false
	}
	c.Dir = a.configDir(p)
	f := a.probeFile(p, name)
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		return false
	}
	defer func() { _ = os.Remove(f) }()
	c.Env = append(c.Env, probeVar+"="+name, "ANTHROPIC_BASE_URL="+server, "NO_PROXY=127.0.0.1", "no_proxy=127.0.0.1", "CLAUDE_CODE_MAX_RETRIES=0", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "CLAUDE_CODE_SKIP_PROMPT_HISTORY=1")
	c.WaitDelay = time.Second
	hideWindow(c)
	stop := time.AfterFunc(time.Minute, func() { _ = c.Process.Kill() })
	defer stop.Stop()
	_ = c.Run() // it ends with an error or without, depending on the version
	return !exists(f)
}

// quiet copies the settings for runsHooks. The hooks that the user gave with --settings do nothing in there, or
// they would run once more at every start.
func (a Environment) quiet(p Profile, settings, name, server string) (string, error) {
	s, err := readSettings(settings)
	if err != nil {
		return "", err
	}
	exe, err := executable()
	if err != nil {
		return "", err
	}
	var visit func(any)
	visit = func(v any) {
		switch v := v.(type) {
		case []any:
			for _, x := range v {
				visit(x)
			}
		case map[string]any:
			if c, ok := v["command"].(string); ok && !strings.Contains(c, filepath.ToSlash(exe)) {
				v["command"] = "exit 0"
				delete(v, "args")
			}
			if _, ok := v["url"].(string); ok {
				v["url"] = server
			}
			for _, x := range v {
				visit(x)
			}
		}
	}
	visit(s["hooks"])
	f := a.probeFile(p, name) + ".json"
	return f, writeJSON(f, s)
}

// noChecks is what to say when runsHooks gives false.
func noChecks() string {
	return tr("Claude does NOT run the checks at every message: the settings of your company may forbid it")
}

// check tests the separation profile by profile, by actually entering the sandbox.
func (a Environment) check() (int, error) {
	r, err := a.load()
	if err != nil {
		return 1, err
	}
	if len(r.Profiles) == 0 {
		return 1, errf("there are no profiles yet")
	}
	if err := checkSandbox(); err != nil {
		return 1, err
	}
	failures := 0
	report := func(ok bool, good, bad string) {
		if ok {
			fmt.Println("  ✓", good)
		} else {
			fmt.Println("  ✗", bad)
			failures++
		}
	}
	if bin, err := findClaude(a.Home); err == nil {
		if err := checkClaude(bin, nil); err != nil { // it can skip the checks tried below, and "open" refuses it
			report(false, "", err.Error())
		}
	}
	for _, p := range r.Profiles {
		fmt.Println(p.Name)
		if err := a.checkAccount(r, p); err != nil {
			report(false, "", err.Error())
		} else {
			report(true, tr("account: %s", p.Email), "")
		}
		f, err := a.settings(r, p, "")
		report(err == nil && a.runsHooks(r, p, f), tr("Claude runs the checks at every message"), noChecks())
		for _, f := range p.missing() {
			report(false, "", tr("%s is not there. If you moved it, every account can see it: choose it again in AccountFence", f))
		}
		// A registry edited by hand can have a profile without folders.
		if runtime.GOOS == "windows" || len(p.Folders) == 0 {
			continue
		}
		reads := func(f string) bool {
			c, err := a.command(r, p, []string{"ls", "-A", f})
			if err != nil {
				return false
			}
			out, err := c.Output()
			return err == nil && len(out) > 0
		}
		if f := p.Folders[0]; responds(f) && exists(f) {
			c, err := a.command(r, p, []string{"test", "-w", f})
			report(err == nil && c.Run() == nil, tr("works in %s", f), tr("cannot write in %s", f))
		}
		for _, v := range a.hidden(r, p) {
			if !responds(v) {
				continue
			}
			i, err := os.Stat(v)
			if err != nil {
				continue
			}
			if !i.IsDir() {
				c, err := a.command(r, p, []string{"cat", v})
				if err == nil {
					out, _ := c.Output()
					report(len(out) == 0, tr("cannot see %s", v), tr("CAN READ %s", v))
				}
				continue
			}
			report(!reads(v), tr("cannot see %s", v), tr("CAN READ %s", v))
		}
	}
	if runtime.GOOS == "windows" {
		fmt.Println(tr("\nOn Windows files are kept apart by rules and checks, not by a sandbox: see the README."))
	}
	if failures > 0 {
		return 1, errf("problems found: %d", failures)
	}
	fmt.Println(tr("\nAll good."))
	return 0, nil
}
