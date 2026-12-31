package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const profileVar = "ACCOUNTFENCE_ID"

// These variables would make Claude use an account other than the profile's.
var accountVars = []string{
	"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "ANTHROPIC_CUSTOM_HEADERS",
	"ANTHROPIC_PROFILE", "ANTHROPIC_FEDERATION_RULE_ID", "ANTHROPIC_ORGANIZATION_ID",
	"CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CODE_OAUTH_REFRESH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR",
	"CLAUDE_CODE_API_KEY_FILE_DESCRIPTOR",
	"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
	"CLAUDE_CONFIG_DIR", "CLAUDECODE", profileVar,
}

func (a Environment) environ(p Profile, base []string) []string {
	var env []string
	for _, kv := range base {
		name, _, _ := strings.Cut(kv, "=")
		dropped := p.GitHub && (strings.EqualFold(name, "GH_TOKEN") || strings.EqualFold(name, "GITHUB_TOKEN") || strings.EqualFold(name, "GH_CONFIG_DIR"))
		for _, v := range accountVars {
			dropped = dropped || strings.EqualFold(name, v)
		}
		if !dropped {
			env = append(env, kv)
		}
	}
	env = append(env, profileVar+"="+p.ID)
	if !p.Default {
		env = append(env, "CLAUDE_CONFIG_DIR="+a.configDir(p))
	}
	if p.GitHub {
		env = append(env, "GH_CONFIG_DIR="+filepath.Join(a.configDir(p), "gh"))
	}
	return env
}

func findClaude(home string) (string, error) {
	name := "claude"
	if runtime.GOOS == "windows" {
		name = "claude.exe"
	}
	b := filepath.Join(home, ".local", "bin", name)
	if _, err := os.Stat(b); err == nil {
		return b, nil
	}
	if b, err := exec.LookPath("claude"); err == nil {
		return b, nil
	}
	// Apps opened from the Finder do not see the terminal's PATH.
	for _, b := range []string{"/opt/homebrew/bin/claude", "/usr/local/bin/claude"} {
		if runtime.GOOS == "darwin" && exists(b) {
			return b, nil
		}
	}
	return "", errf("Claude Code is not installed: see https://code.claude.com/docs/en/setup")
}

func findGitBash() string {
	if p := os.Getenv("CLAUDE_CODE_GIT_BASH_PATH"); p != "" {
		return p
	}
	for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
		for _, sub := range []string{`Git\bin\bash.exe`, `Programs\Git\bin\bash.exe`} {
			p := filepath.Join(os.Getenv(v), sub)
			if _, err := os.Stat(p); err == nil && os.Getenv(v) != "" {
				return p
			}
		}
	}
	return ""
}

// settings generates the file for "claude --settings": guard, status line and, on Windows, deny
// rules. It adds to the profile's settings, which are not modified.
func (a Environment) settings(r Registry, p Profile, extra string) (string, error) {
	base, err := readSettings(extra)
	if err != nil {
		return "", err
	}
	exe, err := executable()
	if err != nil {
		return "", err
	}
	exe = filepath.ToSlash(exe)
	hook := func(cmd string) []any {
		return []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": exe, "args": []any{cmd}, "timeout": 30}}}}
	}
	hooks := map[string]any{"SessionStart": hook("guard"), "UserPromptSubmit": hook("guard")}
	status := `"` + exe + `" stato`
	s := map[string]any{"hooks": hooks}
	if runtime.GOOS == "windows" {
		hooks["PreToolUse"] = hook("filter")
		if findGitBash() == "" {
			status = "& " + status
		}
		var deny []any
		for _, v := range append(a.forbidden(r, p), a.otherConfigs(p)...) {
			// C:\Users\x -> //c/Users/x, the form required by Claude Code's rules.
			u := filepath.ToSlash(v)
			if len(u) < 3 || u[1] != ':' {
				continue
			}
			u = "//" + strings.ToLower(u[:1]) + u[2:]
			for _, t := range []string{"Read", "Edit"} {
				deny = append(deny, t+"("+u+")", t+"("+u+"/**)")
			}
		}
		// Without a sandbox, the registry and the hooks must at least be protected from Claude's
		// changes.
		if u := filepath.ToSlash(a.Conf); len(u) >= 3 && u[1] == ':' {
			u = "//" + strings.ToLower(u[:1]) + u[2:]
			deny = append(deny, "Edit("+u+")", "Edit("+u+"/**)")
		}
		s["permissions"] = map[string]any{"deny": deny}
	}
	s["statusLine"] = map[string]any{"type": "command", "command": status}
	merge(base, s)
	// With extra settings the file differs at every launch: the name depends on the content.
	name := "claude-" + p.ID
	if extra != "" {
		b, err := json.Marshal(base)
		if err != nil {
			return "", err
		}
		name += fmt.Sprintf("-%x", sha256.Sum256(b))[:13]
	}
	f := filepath.Join(a.Conf, name+".json")
	a.cleanSettings()
	return f, writeJSON(f, base)
}

var reOldSettings = regexp.MustCompile(`^claude-.+-[0-9a-f]{12}\.json$`)

// cleanSettings removes the files generated for a single launch and unused for a month. They are
// rewritten at every launch, so a session opened later still has its own.
func (a Environment) cleanSettings() {
	entries, _ := os.ReadDir(a.Conf)
	for _, v := range entries {
		if i, err := v.Info(); err == nil && reOldSettings.MatchString(v.Name()) && time.Since(i.ModTime()) > 30*24*time.Hour {
			_ = os.Remove(filepath.Join(a.Conf, v.Name())) // it is tried again at the next launch
		}
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// bwrapArgs builds the Linux sandbox: everything stays as it is, except what belongs to the other
// accounts.
func (a Environment) bwrapArgs(r Registry, p Profile) []string {
	args := []string{"--die-with-parent", "--dev-bind", "/", "/"}
	handled := map[string]bool{}
	for _, v := range a.forbidden(r, p) {
		// bubblewrap does not mount over a link: what it points to is hidden instead.
		if resolved, err := filepath.EvalSymlinks(v); err == nil {
			v = resolved
		}
		if handled[v] {
			continue
		}
		handled[v] = true
		info, err := os.Stat(v)
		switch {
		case err != nil:
		case info.IsDir():
			args = append(args, "--perms", "0000", "--tmpfs", v, "--remount-ro", v)
		default:
			args = append(args, "--ro-bind", "/dev/null", v)
		}
	}
	// The whole folder is masked, so profiles created later are left out too.
	if exists(a.Data) {
		args = append(args, "--perms", "0700", "--tmpfs", a.Data)
		if !p.Default {
			args = append(args, "--bind", a.configDir(p), a.configDir(p))
		}
		args = append(args, "--remount-ro", a.Data)
	}
	return append(args, "--ro-bind", a.Conf, a.Conf)
}

// command prepares the run of a program inside the profile.
func (a Environment) command(r Registry, p Profile, argv []string) (*exec.Cmd, error) {
	switch runtime.GOOS {
	case "linux":
		bwrap, err := exec.LookPath("bwrap")
		if err != nil {
			return nil, errf("bubblewrap, which keeps the accounts apart, is missing: sudo apt install bubblewrap (or your distribution's package)")
		}
		argv = append(append(append([]string{bwrap}, a.bwrapArgs(r, p)...), "--"), argv...)
	case "darwin":
		argv = append([]string{sandboxExec, "-p", a.macProfile(r, p)}, argv...)
	case "windows":
	default:
		return nil, errf("unsupported system")
	}
	c := exec.Command(argv[0], argv[1:]...)
	c.Env = a.environ(p, os.Environ())
	return c, nil
}

func run(c *exec.Cmd) int {
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	// Ctrl+C already reaches Claude from the terminal: here it only has to be ignored. The close
	// request from VS Code instead reaches only us and must be passed on to Claude, which then
	// saves the session.
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	err := c.Start()
	if err == nil {
		go func() {
			for s := range signals {
				if s == syscall.SIGTERM {
					_ = c.Process.Signal(s) // if it has already ended there is nothing to do
				}
			}
		}()
		err = c.Wait()
	}
	var e *exec.ExitError
	if errors.As(err, &e) {
		if e.ExitCode() < 0 {
			return 1
		}
		return e.ExitCode()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, tr("Error:"), err)
		return 1
	}
	return 0
}

// checkSandbox checks that bubblewrap really works on this system.
func checkSandbox() error {
	switch runtime.GOOS {
	case "darwin":
		if out, err := exec.Command(sandboxExec, "-p", "(version 1)(allow default)", "/usr/bin/true").CombinedOutput(); err != nil {
			return errf("the macOS sandbox does not start: %s", strings.TrimSpace(string(out)))
		}
		return nil
	case "windows":
		return nil
	}
	b, err := exec.LookPath("bwrap")
	if err != nil {
		return errf("bubblewrap is missing: sudo apt install bubblewrap")
	}
	out, err := exec.Command(b, "--dev-bind", "/", "/", "true").CombinedOutput()
	if err != nil {
		return errf("bubblewrap cannot isolate programs on this system (%s). See the note about the sandbox in the README", strings.TrimSpace(string(out)))
	}
	return nil
}

// actualEmail reads the account from Claude's file or, right after the login, asks Claude for it.
func (a Environment) actualEmail(r Registry, p Profile) string {
	if e := a.signedInEmail(p); e != "" {
		return e
	}
	bin, err := findClaude(a.Home)
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, bin, "auth", "status")
	c.Env = a.environ(p, os.Environ())
	hideWindow(c)
	var d struct {
		Email string `json:"email"`
	}
	// Without a readable answer the email stays empty, which means "not signed in".
	if out, err := c.Output(); err == nil {
		_ = json.Unmarshal(out, &d)
	}
	return d.Email
}

// Subcommands that do not open a session: they do not accept --settings and are needed even
// without a login.
var serviceCommands = map[string]bool{"auth": true, "update": true, "doctor": true, "install": true, "mcp": true, "plugin": true,
	"-v": true, "--version": true, "-h": true, "--help": true}

func isService(args []string) bool {
	// The VS Code extension puts options first: --setting-sources user workspace-trust.
	for i := range args {
		if args[i] == "workspace-trust" && i > 0 && args[0] == "--setting-sources" {
			return true
		}
	}
	return len(args) > 0 && (serviceCommands[args[0]] || args[0] == "workspace-trust")
}

func (a Environment) start(id string, index int, args []string) (int, error) {
	r, err := a.load()
	if err != nil {
		return 1, err
	}
	i, err := r.find(id)
	if err != nil {
		return 1, err
	}
	p := r.Profiles[i]
	bin, err := findClaude(a.Home)
	if err != nil {
		return 1, err
	}
	if index >= 0 {
		if index >= len(p.Folders) {
			return 1, errf("the folder does not exist")
		}
		if err := os.Chdir(p.Folders[index]); err != nil {
			return 1, err
		}
	}
	return a.session(r, p, []string{bin}, args)
}

// session starts argv inside the profile, after checking the folder and the account.
func (a Environment) session(r Registry, p Profile, argv, args []string) (int, error) {
	if err := checkSandbox(); err != nil {
		return 1, err
	}
	dir, err := os.Getwd()
	if err != nil {
		return 1, err
	}
	if v, err := filepath.EvalSymlinks(dir); err == nil {
		dir = v
	}
	if !isService(args) {
		if x := r.owner(dir); x != nil && x.ID != p.ID {
			return 1, errf("%s belongs to the profile %s, not to %s", dir, x.Name, p.Name)
		} else if x == nil {
			fmt.Fprint(os.Stderr, tr("Note: %s is not assigned to any profile, so every account can see it.\n", dir))
		}
		if e := a.actualEmail(r, p); !strings.EqualFold(e, p.Email) {
			return 1, errors.New(accountMessage(p, e))
		}
		var extra string
		args, extra = extractSettings(args)
		f, err := a.settings(r, p, extra)
		if err != nil {
			return 1, err
		}
		argv = append(argv, "--settings", f)
	}
	c, err := a.command(r, p, append(argv, args...))
	if err != nil {
		return 1, err
	}
	return run(c), nil
}

func (a Environment) login(id string) (int, error) {
	r, err := a.load()
	if err != nil {
		return 1, err
	}
	i, err := r.find(id)
	if err != nil {
		return 1, err
	}
	p := r.Profiles[i]
	fmt.Print(tr("Signing in to the profile %s.\nIn the browser, check that the account open on claude.ai is %s: if it is another one, copy the link\nto a private window or to another browser profile.\n\n", p.Name, p.Email))
	if n, err := a.start(p.ID, -1, []string{"auth", "login", "--email", p.Email}); err != nil || n != 0 {
		return n, err
	}
	if e := a.actualEmail(r, p); !strings.EqualFold(e, p.Email) {
		return 1, errors.New(accountMessage(p, e))
	}
	fmt.Print(tr("\nDone: %s is signed in as %s.\n", p.Name, p.Email))
	return 0, nil
}

func accountMessage(p Profile, found string) string {
	if found == "" {
		return tr("The profile %s is not signed in. Sign in with: accountfence login %s", p.Name, p.ID)
	}
	return tr("The profile %s is signed in as %s instead of %s. Sign in again with: accountfence login %s", p.Name, found, p.Email, p.ID)
}
