package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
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

// guard is the hook run at every message. An error blocks the message.
func (a Environment) guard(sandbox bool) error {
	r, p, err := a.currentProfile()
	if err != nil {
		return err
	}
	if e := a.actualEmail(r, p); !strings.EqualFold(e, p.Email) {
		return errors.New(accountMessage(p, e))
	}
	if !sandbox {
		return nil
	}
	// The sandbox is set up at launch: a folder assigned later would stay visible.
	for _, v := range a.forbidden(r, p) {
		if entries, err := os.ReadDir(v); err == nil && len(entries) > 0 {
			return errf("this session can read %s, which belongs to another account. Close it and reopen it from AccountFence", v)
		}
	}
	return nil
}

func (a Environment) status() string {
	_, p, err := a.currentProfile()
	if err != nil {
		return "\x1b[1;31m⛔ " + err.Error() + "\x1b[0m"
	}
	if e := a.signedInEmail(p); e != "" && !strings.EqualFold(e, p.Email) {
		return "\x1b[1;31m⛔ " + tr("WRONG ACCOUNT: %s (expected %s)", e, p.Email) + "\x1b[0m"
	}
	var r, g, b int
	_, _ = fmt.Sscanf(p.Color, "#%02x%02x%02x", &r, &g, &b)
	return fmt.Sprintf("\x1b[1;38;2;%d;%d;%dm● %s\x1b[0m · %s", r, g, b, p.Name, p.Email)
}

var reDrive = regexp.MustCompile(`(^|[^a-z0-9/])/(?:mnt/|cygdrive/)?([a-z])/`)

// mentions tells whether a command names a path, in the forms used by cmd, PowerShell and Git Bash.
func mentions(text, path, home string) bool {
	n := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, `\`, "/")) }
	t, h, v := n(text), n(home), strings.TrimSuffix(n(path), "/")
	for _, x := range []string{"$env:userprofile", "${env:userprofile}", "%userprofile%", "${home}", "$home"} {
		t = strings.ReplaceAll(t, x, h)
	}
	t = strings.ReplaceAll(t, "~/", h+"/")
	for strings.Contains(t, "//") {
		t = strings.ReplaceAll(t, "//", "/")
	}
	t = reDrive.ReplaceAllString(t, "$1$2:/")
	for i := 0; ; {
		j := strings.Index(t[i:], v)
		if j < 0 {
			return false
		}
		i += j + len(v)
		// "c:/lavoro" must not block "c:/lavoro2".
		if i == len(t) || !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz0123456789_-.", rune(t[i])) {
			return true
		}
	}
}

// filter is the PreToolUse hook used on Windows, where there is no sandbox: it stops the tools that
// point to the files of another account.
func (a Environment) filter(in io.Reader) error {
	r, p, err := a.currentProfile()
	if err != nil {
		return err
	}
	var d struct {
		Cwd   string         `json:"cwd"`
		Input map[string]any `json:"tool_input"`
	}
	if err := json.NewDecoder(in).Decode(&d); err != nil {
		return errf("unreadable request: %w", err)
	}
	forbidden := append(a.forbidden(r, p), a.otherConfigs(p)...)
	for _, field := range []string{"command", "file_path", "path", "notebook_path", "pattern"} {
		s, _ := d.Input[field].(string)
		if s == "" {
			continue
		}
		forms := []string{s}
		if field != "command" && !filepath.IsAbs(s) {
			forms = append(forms, filepath.Join(d.Cwd, s))
		}
		for _, v := range forbidden {
			for _, f := range forms {
				if mentions(f, v, a.Home) {
					return errf("%s belongs to another Claude account and is off limits here by the user's choice: do not look for another way in", v)
				}
			}
		}
	}
	return nil
}
