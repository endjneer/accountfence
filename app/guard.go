package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

func (a Environment) currentProfile() (Registry, Profile, error) {
	r, err := a.load()
	if err != nil {
		return r, Profile{}, err
	}
	i, err := r.find(os.Getenv(profileVar))
	if err != nil {
		return r, Profile{}, errf("this session does not belong to any profile: reopen it from AccountFence")
	}
	return r, r.Profiles[i], nil
}

// inTime gives an error when a check does not finish. Past the time given to a hook (see settings)
// Claude goes on without the answer: a disk that does not respond would let everything through.
func inTime(check func() error) error {
	done := make(chan error, 1)
	go func() { done <- check() }()
	select {
	case err := <-done:
		return err
	case <-time.After(checkTime):
		return errf("the checks on this session do not finish: maybe a disk is not responding. Try again in a moment")
	}
}

// checkTime is less than the time of the hooks and more than the longest wait of the guard.
var checkTime = 25 * time.Second

// guard is the hook run at every message. An error blocks the message.
func (a Environment) guard(sandbox bool) error {
	r, p, err := a.currentProfile()
	if err != nil {
		return err
	}
	if f := os.Getenv(probeVar); f != "" {
		return errors.Join(errors.New("probe"), os.Remove(a.probeFile(p, f))) // see runsHooks
	}
	if err := a.checkAccount(r, p); err != nil {
		return err
	}
	dir, _ := os.Getwd() // it can have been deleted
	// After /cd Claude follows the settings of the new folder, which is not that of the session.
	found := append(a.overrides(p, cmp.Or(os.Getenv("CLAUDE_PROJECT_DIR"), dir), choices{}), a.overrides(p, dir, choices{})...)
	slices.Sort(found)
	found = slices.Compact(found)
	// What the settings choose arrives here with the environment of Claude. Those that were there when the
	// session was opened have no effect: here come a file changed later and the rules of a company.
	for _, kv := range os.Environ() {
		name, value, _ := strings.Cut(kv, "=")
		if value != "" && (reLogin.MatchString(name) || slices.Contains(found, kv) && !reOurs.MatchString(name)) {
			return errf("%s, in the settings of this folder, of the account or of your company, would make Claude use another account. Open the session again from AccountFence or, if that is not enough, take it out of the settings", name)
		}
	}
	// When a session starts Claude reads from this file what to prepare for the commands it runs. The user can
	// have one with this name, good for every account: it is not ours to write in.
	if f := os.Getenv("CLAUDE_ENV_FILE"); strings.Contains(filepath.ToSlash(f), "/session-env/") {
		if err := a.prepare(f, p, found); err != nil {
			return err
		}
	}
	// The folder of this session may have gone to another account in the meantime.
	if x := r.owner(dir); x != nil && x.ID != p.ID {
		return errf("%s belongs to the profile %s, not to %s", dir, x.Name, p.Name)
	}
	if !sandbox {
		return nil
	}
	// On Mac the sandbox stays as it was at launch: a folder assigned later would still be visible. On
	// Linux keepHidden hides it in a moment, as it does with what another Claude has just replaced.
	for _, v := range append(a.forbidden(r, p), a.otherConfigs(p)...) {
		for start := time.Now(); responds(v) && readable(v); time.Sleep(50 * time.Millisecond) {
			if time.Since(start) > hidingTime {
				// Claude's background service stays as it was when the first session that needed it was opened.
				return errf("this session can read %s, which belongs to another account. Close it and reopen it from AccountFence. If that is not enough, first end the sessions left in the background: accountfence open %s daemon stop --any", v, p.ID)
			}
		}
	}
	return nil
}

// reLogin are the variables that count more than the login: the list is in
// https://code.claude.com/docs/en/authentication#authentication-precedence.
var reLogin = regexp.MustCompile(`(?i)^(ANTHROPIC_(API_KEY|AUTH_TOKEN|PROFILE|FEDERATION_RULE_ID|IDENTITY_TOKEN(_FILE)?)` +
	`|CLAUDE_CODE_(OAUTH_TOKEN|USE_(ANTHROPIC_.*|BEDROCK|FOUNDRY|GATEWAY.*|MANTLE|VERTEX)))$`)

// launchVar tells apart the launches: see prepare.
const launchVar = "ACCOUNTFENCE_LAUNCH"

// prepare writes in the file what the commands of Claude need: the variables emptied by settings, as they
// were, and a tmux of their own. In the one opened by the user what they start would be out of the fence, and
// in one opened by them the user would be inside it. Every launch has its own, because tmux goes on after the
// session, in the sandbox of that time: it would still show what was hidden later.
func (a Environment) prepare(file string, p Profile, variables []string) error {
	var lines string
	if runtime.GOOS != "windows" {
		d := filepath.Join(cmp.Or(a.tempDir(p), fmt.Sprintf("/tmp/claude-%d", os.Getuid())), filepath.Base(os.Getenv(launchVar)))
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
		// Without its folder, which can be deleted as an old temporary file, tmux would go back to that of the user.
		lines = "unset TMUX TMUX_PANE\nexport TMUX_TMPDIR=" + quote(d) + "\n[ -d \"$TMUX_TMPDIR\" ] || mkdir -p \"$TMUX_TMPDIR\"\n"
	}
	for _, kv := range variables {
		if name, value, _ := strings.Cut(kv, "="); isAccountVar(name) && !reOurs.MatchString(name) {
			lines += "export " + name + "=" + quote(value) + "\n"
		}
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(lines)
	return errors.Join(err, f.Close())
}

// hidingTime is more than keepHidden takes to notice a change.
var hidingTime = 3 * time.Second

// readable tells whether there is something to read: what the sandbox hides does not open or is empty.
func readable(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	if names, _ := f.Readdirnames(1); len(names) > 0 {
		return true
	}
	n, _ := f.Read(make([]byte, 1))
	return n > 0
}

func (a Environment) status() string {
	_, p, err := a.currentProfile()
	if err != nil {
		return "\x1b[1;31m⛔ " + err.Error() + "\x1b[0m"
	}
	if e := a.signedInAs(p); e != "" && !strings.EqualFold(e, p.Email) {
		return "\x1b[1;31m⛔ " + tr("WRONG ACCOUNT: %s (expected %s)", e, p.Email) + "\x1b[0m"
	}
	var r, g, b int
	_, _ = fmt.Sscanf(p.Color, "#%02x%02x%02x", &r, &g, &b)
	return fmt.Sprintf("\x1b[1;38;2;%d;%d;%dm● %s\x1b[0m · %s", r, g, b, p.Name, p.Email)
}
