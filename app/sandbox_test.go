package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func needSandbox(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("no sandbox on Windows")
	}
	if err := checkSandbox(); err != nil {
		if os.Getenv("CI") != "" { // skipped there, nobody would notice
			t.Fatal(err)
		}
		t.Skip(err)
	}
}

// inProfile runs a shell command inside the sandbox of p.
func inProfile(t *testing.T, a Environment, p Profile, script string) string {
	t.Helper()
	r, err := a.load()
	if err != nil {
		t.Fatal(err)
	}
	c, err := a.command(r, p, []string{"sh", "-c", script})
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.CombinedOutput()
	if err != nil {
		t.Errorf("the sandbox does not start: %s %v", out, err)
	}
	return string(out)
}

// session opens a shell inside the sandbox of p that stays open: each line sent is run, and its
// output comes back.
func session(t *testing.T, a Environment, p Profile) func(string) string {
	t.Helper()
	r, err := a.load()
	if err != nil {
		t.Fatal(err)
	}
	c, err := a.command(r, p, []string{"sh", "-c", `while read -r x; do eval "$x" 2>/dev/null; printf '\n<end>\n'; done`})
	if err != nil {
		t.Fatal(err)
	}
	in, _ := c.StdinPipe()
	out, _ := c.StdoutPipe()
	if _, err := launch(c, func() []string { return a.covered(r, p) }, make(chan os.Signal, 1), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(); c.Process.Kill(); c.Wait() })
	lines := bufio.NewReader(out)
	return func(s string) string {
		t.Helper()
		io.WriteString(in, s+"\n")
		var b strings.Builder
		for {
			x, err := lines.ReadString('\n')
			if err != nil {
				t.Fatal("the session has ended:", err)
			}
			if x == "<end>\n" {
				return strings.TrimSuffix(b.String(), "\n")
			}
			b.WriteString(x)
		}
	}
}

// Claude Code replaces ~/.claude.json at every start, and a project can be deleted and cloned
// again: an open session of another account must go on not seeing them.
func TestReplacedWhileOpen(t *testing.T) {
	needSandbox(t)
	a := fakeEnv(t)
	file := filepath.Join(a.Home, ".claude.json")
	write(t, file, "S")
	one, two := create(t, a, "uno", "~/a"), create(t, a, "due", "~/b/c")
	write(t, filepath.Join(two.Folders[0], "f"), "S")
	run := session(t, a, one)
	reads := func() string { return run("cat '" + file + "' '" + two.Folders[0] + "/f'") }
	if s := reads(); s != "" {
		t.Fatalf("reads %q from the start", s)
	}
	for i := range 5 {
		write(t, file+".tmp", "S")
		if err := os.Rename(file+".tmp", file); err != nil {
			t.Fatal(err)
		}
		time.Sleep(150 * time.Millisecond)
		if s := reads(); s != "" {
			t.Fatalf("replacement %d: reads %q", i+1, s)
		}
	}
	if err := os.RemoveAll(filepath.Dir(two.Folders[0])); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(two.Folders[0], "f"), "S")
	// Its parent folder is new too: it is noticed by looking from time to time.
	for end := time.Now().Add(5 * time.Second); reads() != "" && time.Now().Before(end); {
		time.Sleep(100 * time.Millisecond)
	}
	if s := reads(); s != "" {
		t.Errorf("folder created again: reads %q", s)
	}
	if b, _ := os.ReadFile(file); string(b) != "S" {
		t.Errorf("the other account has lost its file: %q", b)
	}
	if s := run("echo x > '" + one.Folders[0] + "/mio' && cat '" + one.Folders[0] + "/mio'"); s != "x\n" {
		t.Errorf("cannot work in its own folder: %q", s)
	}
}

// What covers the files of the others must not leave Claude the right to uncover them.
func TestNoRightsLeft(t *testing.T) {
	needSandbox(t)
	if runtime.GOOS != "linux" || os.Getuid() == 0 {
		t.Skip("only for a normal user on Linux")
	}
	a := fakeEnv(t)
	write(t, filepath.Join(a.Home, ".claude.json"), "S")
	one := create(t, a, "uno", "~/a")
	if s := inProfile(t, a, one, "grep -E 'Cap(Prm|Eff|Amb)' /proc/self/status | grep -v 0000000000000000; true"); s != "" {
		t.Error(s)
	}
}

// A folder and one of its subfolders in the same profile must not stop the others from starting.
func TestSubfolder(t *testing.T) {
	needSandbox(t)
	a := fakeEnv(t)
	one := create(t, a, "uno", "~/a")
	for name, folders := range map[string][]string{"due": {"~/b", "~/b/sub"}, "tre": {"~/c/sub", "~/c"}} {
		p, err := a.setProfile(Profile{Name: name, Email: name + "@b.it", Folders: folders})
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range p.Folders {
			write(t, filepath.Join(x, "f"), "S")
		}
	}
	if s := inProfile(t, a, one, "cd '"+a.Home+"' && cat b/f b/sub/f c/f c/sub/f 2>/dev/null; echo ok > a/mio"); s != "" || !exists(one.Folders[0]+"/mio") {
		t.Errorf("%q", s)
	}
}

// Whoever keeps ~/.config or ~/.local on another disk, or among the dotfiles, has links there. The
// same goes for a project moved elsewhere after it was given to a profile.
func TestFoldersBehindLinks(t *testing.T) {
	needSandbox(t)
	a := fakeEnv(t)
	other := filepath.Join(a.Home, "disk")
	for _, d := range []string{"config", "share"} {
		os.MkdirAll(filepath.Join(other, d), 0o755)
	}
	os.MkdirAll(filepath.Join(a.Home, ".local"), 0o755)
	if os.Symlink(filepath.Join(other, "config"), filepath.Join(a.Home, ".config")) != nil || os.Symlink(filepath.Join(other, "share"), filepath.Join(a.Home, ".local", "share")) != nil {
		t.Skip("links not available")
	}
	one, two := create(t, a, "uno", "~/a"), create(t, a, "due", "~/b")
	write(t, filepath.Join(a.configDir(two), "f"), "S")
	write(t, filepath.Join(two.Folders[0], "f"), "S")
	if os.Rename(two.Folders[0], filepath.Join(other, "b")) != nil || os.Symlink(filepath.Join(other, "b"), two.Folders[0]) != nil {
		t.Fatal("project not moved")
	}
	hidden := []string{a.configDir(two) + "/f", other + "/share/accountfence/profili/due/f", two.Folders[0] + "/f", other + "/b/f"}
	if s := inProfile(t, a, one, "cat '"+strings.Join(hidden, "' '")+"' 2>/dev/null; echo ok > '"+a.configDir(one)+"/mio'; echo ok > '"+one.Folders[0]+"/mio'; echo x > '"+a.registryPath()+"'; true"); strings.Contains(s, "S") {
		t.Errorf("reads %q", s)
	}
	if !exists(a.configDir(one)+"/mio") || !exists(one.Folders[0]+"/mio") {
		t.Error("cannot write where it should")
	}
	r, err := a.load()
	if err != nil {
		t.Error("Claude changed the registry")
	}
	// The project still belongs to its profile.
	if x := r.owner(filepath.Join(other, "b", "sub")); x == nil || x.ID != two.ID {
		t.Error("the moved project no longer belongs to anyone")
	}
	if _, err := a.setProfile(Profile{Name: "tre", Email: "tre@b.it", Folders: []string{filepath.Join(other, "b", "sub")}}); err == nil {
		t.Error("the same project given to two accounts")
	}
}

// VS Code and the terminal ask the session to close: Claude must have the time to save.
func TestCloseRequest(t *testing.T) {
	needSandbox(t)
	home, _ := filepath.EvalSymlinks(t.TempDir())
	t.Setenv("HOME", home)
	a, err := newEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	create(t, a, "uno", "~/a")
	log := filepath.Join(home, "log")
	for _, s := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		os.Remove(log)
		c := exec.Command(os.Args[0], "--test-session", "sh", "-c", `trap 'sleep .3; echo saved >> '"'"'`+log+`'"'"'; exit 7' TERM HUP; echo ready >> '`+log+`'; while :; do sleep .05; done`)
		c.Stderr = os.Stderr
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		ended := make(chan error, 1)
		go func() { ended <- c.Wait() }()
		for end := time.Now().Add(10 * time.Second); !exists(log) && time.Now().Before(end); {
			time.Sleep(20 * time.Millisecond)
		}
		c.Process.Signal(s)
		select {
		case <-ended:
		case <-time.After(10 * time.Second):
			c.Process.Kill()
			t.Errorf("%v: the session does not close", s)
		}
		if b, _ := os.ReadFile(log); string(b) != "ready\nsaved\n" || c.ProcessState.ExitCode() != 7 {
			t.Errorf("%v: %q, exit code %d", s, b, c.ProcessState.ExitCode())
		}
	}
}

// Claude can be asked to rename a folder that holds, somewhere inside, those of the other accounts:
// under the new name they must not come back into view.
func TestFolderAboveRenamed(t *testing.T) {
	needSandbox(t)
	a := fakeEnv(t)
	one, two := create(t, a, "uno", "~/Claude/a"), create(t, a, "due", "~/Claude/b")
	write(t, filepath.Join(two.Folders[0], "f"), "S")
	write(t, filepath.Join(a.configDir(two), "f"), "S")
	s := inProfile(t, a, one, `{ cd '`+a.Home+`'; mv Claude x; mv .local y; cat Claude/b/f x/b/f .local/share/accountfence/profili/due/f y/share/accountfence/profili/due/f; } 2>/dev/null; true`)
	if s != "" {
		t.Errorf("reads %q", s)
	}
}

// What the account of ~/.claude leaves outside that folder: the copies of its file, and what its MCP
// servers print.
func TestLeftElsewhere(t *testing.T) {
	needSandbox(t)
	a := fakeEnv(t)
	t.Setenv("HOME", a.Home)
	t.Setenv("XDG_CACHE_HOME", "")
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	log, saved := filepath.Join(cache, "claude-cli-nodejs", "project", "log"), filepath.Join(a.Home, ".claude.json.backup")
	half := filepath.Join(a.Home, ".claude.json.tmp.1.ab") // of a save cut short
	console := filepath.Join(a.consoleDir(), "credentials", "default.json")
	for _, f := range []string{log, saved, half, console} {
		write(t, f, "S")
	}
	hour := time.Now().Add(-time.Hour)
	os.Chtimes(half, hour, hour)
	// What the user gives to an account with --settings can hold its keys.
	conf := filepath.Join(a.Conf, "claude-")
	write(t, conf+"uno-0123456789ab.json", "own")
	write(t, conf+"uno-due-0123456789ab.json", "S")
	if s := inProfile(t, a, create(t, a, "uno", "~/a"), "cat '"+log+"' '"+saved+"' '"+half+"' '"+console+"' '"+conf+"'* 2>/dev/null; true"); s != "own" {
		t.Errorf("reads %q", s)
	}
	both, err := a.setProfile(Profile{Name: "due", Email: "due@b.it", Folders: []string{"~/b"}, Default: true})
	if err != nil {
		t.Fatal(err)
	}
	if s := inProfile(t, a, both, "cat '"+log+"' '"+saved+"'"); s != "SS" {
		t.Errorf("its own account reads %q", s)
	}
}

// git and Node look at every folder above the file they open, also above the account's own.
func TestFoldersAboveSeen(t *testing.T) {
	needSandbox(t)
	a := fakeEnv(t)
	one := create(t, a, "uno", "~/a")
	create(t, a, "due", "~/b")
	s := inProfile(t, a, one, `d='`+a.configDir(one)+`'; while [ "$d" != / ]; do ls -ld "$d" >/dev/null || echo "$d"; d="$(dirname "$d")"; done; ls '`+a.Data+`' 2>/dev/null | grep due; ps -p $$ >/dev/null || echo ps`)
	if s != "" {
		t.Error(s)
	}
}

// The settings of a project or of an account must not be able to switch off the checks, nor must the
// checks let everything through when their program is not there.
func TestHooksStayOn(t *testing.T) {
	a := fakeEnv(t)
	p := create(t, a, "uno", "~/x")
	r, _ := a.load()
	for _, extra := range []string{"", `{"disableAllHooks":true,"teammateMode":"tmux"}`} {
		f, err := a.settings(r, p, extra)
		if err != nil {
			t.Fatal(err)
		}
		var s struct {
			Off   *bool  `json:"disableAllHooks"`
			Mates string `json:"teammateMode"`
			Hooks map[string][]struct {
				Hooks []struct{ Command, OnFailure string }
			}
		}
		b, _ := os.ReadFile(f)
		json.Unmarshal(b, &s)
		if s.Off == nil || *s.Off || s.Mates != "in-process" {
			t.Errorf("%q: %s", extra, b)
		}
		if runtime.GOOS == "windows" {
			continue
		}
		exe, _ := executable()
		for _, e := range []string{"SessionStart", "UserPromptSubmit", "PreToolUse"} {
			if len(s.Hooks[e]) != 1 {
				t.Fatalf("%s: %s", e, b)
			}
			line := s.Hooks[e][0].Hooks[0].Command
			if s.Hooks[e][0].Hooks[0].OnFailure != "block" {
				t.Errorf("%s can fail without stopping Claude", e)
			}
			moved := strings.Replace(line, quote(exe), quote("/it's not here"), 1)
			if c := exec.Command("sh", "-c", moved); moved == line || c.Run() == nil || c.ProcessState.ExitCode() != 2 {
				t.Errorf("%s does not block without its program: %s", e, line)
			}
		}
	}
}
