package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// This program is also the others that a session needs: Claude, when it is started under that name, the
// checks that Claude runs and, for the tests that need a session of its own, AccountFence.
func TestMain(m *testing.M) {
	switch {
	case strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") == "claude":
		fakeClaude(os.Args[1:])
	case len(os.Args) == 2 && slices.Contains([]string{"guard", "filter"}, os.Args[1]):
		main()
	case len(os.Args) > 2 && os.Args[1] == "--test-session": // the first profile runs the rest of the line
		a, err := newEnvironment()
		if err != nil {
			panic(err)
		}
		r, err := a.load()
		if err != nil {
			panic(err)
		}
		c, err := a.command(r, r.Profiles[0], os.Args[2:])
		if err != nil {
			panic(err)
		}
		os.Exit(run(c, func() []string { return a.covered(r, r.Profiles[0]) }))
	}
	// What a test writes must not end up among the files of whoever runs it.
	home, err := os.MkdirTemp("", "home")
	if err != nil {
		panic(err)
	}
	inHome(home, func(name, value string) { _ = os.Setenv(name, value) })
	// A key in the terminal of whoever runs the tests would stop every message.
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); isAccountVar(name) {
			os.Unsetenv(name)
		}
	}
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}

// inHome sets the variables that lead to the files of the user.
func inHome(home string, set func(name, value string)) {
	for name, d := range map[string]string{"HOME": "", "USERPROFILE": "", "LOCALAPPDATA": "AppData/Local", "APPDATA": "AppData/Roaming"} {
		set(name, filepath.Join(home, d))
	}
	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
		set(name, "")
	}
}

// seen is what the fake Claude leaves in its folder: what it was started with.
type seen struct {
	Args, Env  []string
	Dir, Place string
}

// fakeClaude does what matters here of the real one: the variables of the settings win over the others, a
// message leaves only if no hook ends with 2, and a value of the wrong type cancels all the settings. It is the
// one of a company that forbids the keys: with a key it ends before the hooks.
func fakeClaude(args []string) {
	if slices.Contains(args, "--version") {
		fmt.Println("2.1.358 (Claude Code)")
		os.Exit(0)
	}
	if strings.Join(args, " ") == "auth status" {
		email := os.Getenv("TEST_EMAIL")
		if email == "" {
			os.Exit(1)
		}
		// As the scripts of some companies do, it leaves behind a program that holds the output.
		c := exec.Command("sleep", "20")
		c.Stdout = os.Stdout
		if err := c.Start(); err != nil {
			panic(err)
		}
		fmt.Printf(`{"email":%q}`, email)
		os.Exit(0)
	}
	var s struct {
		Env   map[string]string
		Hooks map[string][]struct {
			Hooks []struct {
				Command string
				Args    []string
			}
		}
		CleanupPeriodDays int
	}
	if i := slices.Index(args, "--settings"); i >= 0 {
		b, err := os.ReadFile(args[i+1])
		if err == nil {
			err = json.Unmarshal(b, &s)
		}
		if _, wrong := err.(*json.UnmarshalTypeError); wrong {
			s.Env, s.Hooks = nil, nil
		} else if err != nil {
			panic(err)
		}
	}
	for name, value := range s.Env {
		os.Setenv(name, value)
	}
	home, _ := os.UserHomeDir()
	dir, _ := os.Getwd()
	place, _ := os.Readlink("/proc/self/ns/mnt")
	b, _ := json.Marshal(seen{args, os.Environ(), dir, place})
	if err := os.WriteFile(filepath.Join(cmp.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude")), "seen.json"), b, 0o600); err != nil {
		panic(err)
	}
	if os.Getenv("ANTHROPIC_API_KEY") != "" {
		os.Exit(1)
	}
	if os.Getenv("TEST_WITHOUT_HOOKS") == "" {
		for _, e := range s.Hooks["UserPromptSubmit"] {
			for _, h := range e.Hooks {
				c := exec.Command("sh", "-c", h.Command)
				if runtime.GOOS == "windows" {
					c = exec.Command(h.Command, h.Args...)
				}
				c.Stdin = strings.NewReader("{}")
				if _ = c.Run(); c.ProcessState.ExitCode() == 2 {
					os.Exit(0) // without a word, like the versions of some months ago
				}
			}
		}
	}
	os.Exit(0)
}

// printed gives what f writes on a file such as os.Stderr.
func printed(t *testing.T, file **os.File, f func()) string {
	t.Helper()
	w, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer func(before *os.File) { *file = before }(*file)
	*file = w
	f()
	b, _ := os.ReadFile(w.Name())
	return string(b)
}

// realEnv is like fakeEnv, but also for the programs started from here, which find the fake Claude.
func realEnv(t *testing.T) Environment {
	t.Helper()
	home, _ := filepath.EvalSymlinks(t.TempDir())
	inHome(home, t.Setenv)
	t.Setenv(profileVar, "")
	a, err := newEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	claude := filepath.Join(home, ".local", "bin", "claude")
	if runtime.GOOS != "windows" {
		os.MkdirAll(filepath.Dir(claude), 0o755)
		err = os.Symlink(exe, claude)
	} else if b, e := os.ReadFile(exe); e == nil {
		write(t, claude+".exe", string(b))
	}
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// signedIn leaves in the folder of p what Claude leaves after the login.
func signedIn(t *testing.T, a Environment, p Profile) {
	t.Helper()
	write(t, a.accountFile(p), `{"oauthAccount":{"emailAddress":"`+p.Email+`"}}`)
}

// started opens p in its first folder, or outside any project for the login, and tells what Claude saw.
func started(t *testing.T, a Environment, p Profile, index int, args ...string) (s seen) {
	t.Helper()
	here, _ := os.Getwd()
	defer os.Chdir(here)
	file := filepath.Join(a.configDir(p), "seen.json")
	os.Remove(file)
	if n, err := a.start(p.ID, index, args); err != nil || n != 0 {
		t.Fatalf("%v: %d %v", args, n, err)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return s
}
