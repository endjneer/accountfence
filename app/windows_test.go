//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// On Windows rules and hooks are all there is. They must cover the folders with brackets in the name, a
// project must not speak for another profile, and a hook that does not start must stop Claude.
func TestSettingsWindows(t *testing.T) {
	a := fakeEnv(t)
	p := create(t, a, "uno", "~/uno")
	create(t, a, "due", "~/[2026] Cliente [A]")
	r, err := a.load()
	if err != nil {
		t.Fatal(err)
	}
	f, err := a.settings(r, p, "")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f)
	var s struct {
		Env         map[string]string
		Permissions struct{ Deny []string }
		Hooks       map[string][]struct{ Hooks []struct{ OnFailure string } }
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	rules := strings.Join(s.Permissions.Deny, "\n")
	if strings.Contains(rules, "[") || !strings.Contains(rules, "/?2026? Cliente ?A?/**)") {
		t.Error(rules)
	}
	if s.Env[profileVar] != p.ID {
		t.Error(s.Env)
	}
	for name, h := range s.Hooks {
		if h[0].Hooks[0].OnFailure != "block" {
			t.Errorf("%s can fail without stopping Claude", name)
		}
	}
	if _, err := a.checkFolder(r, p, `\\server\share\x`); err == nil {
		t.Error("folder without rules accepted")
	}
}

// The hooks read the registry all the time, and the antivirus reads everything: a file open elsewhere
// for a moment must not make a change fail.
func TestReplaceWhileRead(t *testing.T) {
	f := filepath.Join(t.TempDir(), "x.json")
	write(t, f, "{}")
	open, err := os.Open(f)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = open.Close()
	}()
	if err := writeAtomic(f, []byte("[]"), 0o600); err != nil {
		t.Error(err)
	}
}

// The window has no console: what it opens must get the keyboard and the screen of the new one.
func TestConsole(t *testing.T) {
	if f := os.Getenv("ACCOUNTFENCE_TEST_CONSOLE"); f != "" {
		attachConsole()
		var found []string
		for _, x := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
			var mode uint32
			found = append(found, fmt.Sprint(syscall.GetConsoleMode(syscall.Handle(x.Fd()), &mode) == nil))
		}
		_ = os.WriteFile(f, []byte(strings.Join(found, " ")), 0o600)
		return
	}
	f := filepath.Join(t.TempDir(), "found")
	c := exec.Command(os.Args[0], "-test.run=^TestConsole$")
	c.Env = append(os.Environ(), "ACCOUNTFENCE_TEST_CONSOLE="+f)
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x10} // CREATE_NEW_CONSOLE, as in openTerminal
	err := c.Run()
	if b, _ := os.ReadFile(f); string(b) != "true true true" {
		t.Errorf("keyboard, output and errors on the console: %q (%v)", b, err)
	}
}
