//go:build linux

package main

import (
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// WSL shows the whole disk a second time, Docker some folders: what is hidden must be hidden there too.
func TestOtherViews(t *testing.T) {
	needSandbox(t)
	a := realEnv(t)
	create(t, a, "uno", "~/a")
	two := create(t, a, "due", "~/b/c")
	write(t, filepath.Join(two.Folders[0], "in", "f"), "S")
	write(t, filepath.Join(a.configDir(two), "f"), "S")
	view := func(n string) string {
		d := filepath.Join(a.Home, "views", n)
		os.MkdirAll(d, 0o755)
		return d
	}
	args := []string{"--dev-bind", "/", "/"}
	var files []string
	for n, x := range map[string][2]string{"the same": {two.Folders[0], "in/f"}, "above": {filepath.Dir(two.Folders[0]), "c/in/f"}, "inside": {filepath.Join(two.Folders[0], "in"), "f"}, "data": {filepath.Dir(a.Data), "profili/due/f"}, "disk": {"/", filepath.Join(two.Folders[0], "in", "f")}} {
		args = append(args, "--bind", x[0], view(n))
		files = append(files, filepath.Join(view(n), x[1]))
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	read := append([]string{"cat"}, files...)
	reads := func(argv ...string) string {
		c := exec.Command("bwrap", append(append(args[:len(args):len(args)], "--"), argv...)...)
		out, _ := c.Output()
		return string(out)
	}
	if s := reads(read...); s != "SSSSS" {
		t.Skipf("the folders cannot be shown twice here: %q", s)
	}
	if s := reads(append([]string{exe, "--test-session"}, read...)...); s != "" {
		t.Errorf("reads %q", s)
	}
	if s := reads(exe, "--test-session", "echo", "works"); s != "works\n" {
		t.Errorf("the sandbox does not start: %q", s)
	}
}

// A network disk that has gone away keeps waiting whoever looks at it. The accounts that do not need it must
// open, and find it hidden when it comes back.
func TestDiskAway(t *testing.T) {
	needSandbox(t)
	a := fakeEnv(t)
	one, two := create(t, a, "uno", "~/a"), create(t, a, "due", "~/b")
	write(t, filepath.Join(two.Folders[0], "f"), "S")
	stuck := &question{time.Now().Add(-patience), make(chan struct{})}
	questions.Store(two.Folders[0], stuck)
	start := time.Now()
	if responds(two.Folders[0]) {
		t.Fatal("it does not respond")
	}
	if d := time.Since(start); d > patience/2 {
		t.Errorf("each question waits by itself: %v", d)
	}
	if v := two.missing(); len(v) != 0 {
		t.Error("a disk that does not respond is not a folder that has been moved")
	}
	r, _ := a.load()
	if args := strings.Join(a.bwrapArgs(r, one), " "); strings.Contains(args, two.Folders[0]) {
		t.Error("bubblewrap would wait too:", args)
	}
	run := session(t, a, one)
	if s := run("cat '" + two.Folders[0] + "/f'"); s != "S" {
		t.Fatalf("hidden from the start, there is nothing to try: %q", s)
	}
	questions.Delete(two.Folders[0])
	close(stuck.answered)
	for end := time.Now().Add(6 * time.Second); run("cat '"+two.Folders[0]+"/f'") != "" && time.Now().Before(end); {
		time.Sleep(100 * time.Millisecond)
	}
	if s := run("cat '" + two.Folders[0] + "/f'"); s != "" {
		t.Errorf("reads %q", s)
	}
}

// An account added while a session is open is hidden from it, even if it is the first one with a folder of
// its own; and after restoring only the list of accounts, each of them can start.
func TestAddedWhileOpen(t *testing.T) {
	needSandbox(t)
	a := fakeEnv(t)
	first, err := a.setProfile(Profile{Name: "uno", Email: "uno@b.it", Folders: []string{"~/a"}, Default: true})
	if err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(a.Data)
	os.RemoveAll(a.configDir(first))
	run := session(t, a, first)
	two := create(t, a, "due", "~/b")
	file := filepath.Join(a.configDir(two), "f")
	write(t, file, "S")
	if s := run("cat '" + file + "'"); s != "" {
		t.Errorf("reads %q", s)
	}
	os.RemoveAll(a.Data)
	if s := inProfile(t, a, two, "echo ok"); s != "ok\n" {
		t.Error(s)
	}
}

// "sudo accountfence" would leave files that the user can no longer change.
func TestWithSudo(t *testing.T) {
	d := t.TempDir()
	if withSudo(d) || withSudo("/nowhere") {
		t.Error("its own home is refused")
	}
	if os.Getuid() == 0 {
		if err := os.Chown(d, 1234, 1234); err != nil {
			t.Fatal(err)
		}
		if !withSudo(d) {
			t.Error("the home of another user is accepted")
		}
		t.Setenv("HOME", d)
		if _, err := newEnvironment(); err == nil {
			t.Error("files of root in the home of another user")
		}
	}
}

// A terminal or a browser that ends at once with an error did not open: the next one is tried.
func TestSpawn(t *testing.T) {
	t.Parallel()
	if spawn("false") == nil || spawn("/nowhere") == nil {
		t.Error("nobody notices")
	}
	if err := spawn("sleep", "2"); err != nil {
		t.Error(err)
	}
}

// A terminal opened from the window has the PATH of the user's shell, where nvm puts Node.
func TestShellPath(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is missing")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", bash)
	t.Setenv("PATH", "/usr/bin:/bin")
	for text, expected := range map[string]string{
		"echo hello; PATH=/x/node:$PATH; trap 'echo bye' EXIT": "/x/node:/usr/bin:/bin",
		"exec false":           "/usr/bin:/bin",
		"PATH='[/x /usr/bin]'": "/usr/bin:/bin", // as nushell writes it
	} {
		os.Setenv("PATH", "/usr/bin:/bin")
		write(t, filepath.Join(home, ".bashrc"), text)
		if useShellPath(); os.Getenv("PATH") != expected {
			t.Errorf("%s: PATH is %s", text, os.Getenv("PATH"))
		}
	}
}

// On a full disk settings.json stays as it was. The limit on the size of a file stands in for it: there is room
// for the copy, not for the line to add. Another process has it, or it would stop the log of "go test" too.
func TestDiskFull(t *testing.T) {
	const before = `{"a": 1}`
	if f := os.Getenv("TEST_DISK_FULL"); f != "" {
		signal.Ignore(syscall.SIGXFSZ)
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: uint64(len(before)) + 1, Max: uint64(len(before)) + 1}); err != nil {
			t.Fatal(err)
		}
		if _, err := connectEditor(f, "/x/"+vscodeName); err == nil {
			t.Error("nobody notices")
		}
		return
	}
	f := filepath.Join(t.TempDir(), "settings.json")
	write(t, f, before)
	c := exec.Command(os.Args[0], "-test.run=^TestDiskFull$")
	c.Env = append(os.Environ(), "TEST_DISK_FULL="+f)
	if out, err := c.CombinedOutput(); err != nil {
		t.Errorf("%v: %s", err, out)
	}
	if b, _ := os.ReadFile(f); string(b) != before || !exists(f+".bak-accountfence") {
		t.Errorf("%s", b)
	}
}

// A request to close that arrives before Claude does must not get lost. The sandbox is kept from starting it by
// a full pipe, where it cannot write that it is ready.
func TestClosedWhileOpening(t *testing.T) {
	t.Parallel()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	w.SetWriteDeadline(time.Now().Add(200 * time.Millisecond))
	for err == nil {
		_, err = w.Write(make([]byte, 4096))
	}
	c := exec.Command(os.Args[0], "--inside", "sleep", "20")
	c.Env = append(os.Environ(), readyVar+"=1")
	c.ExtraFiles = []*os.File{w} // waits for room from now on
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	stop := time.AfterFunc(5*time.Second, func() { c.Process.Kill() })
	time.Sleep(500 * time.Millisecond)
	c.Process.Signal(syscall.SIGTERM)
	if c.Wait(); !stop.Stop() || c.ProcessState.ExitCode() != 1 {
		t.Error("it does not close:", c.ProcessState)
	}
}

// What stands in place of a hidden folder is outside the home, where the programs that make copies would
// complain about it, if there is such a place. Nobody can open it, and no session starts without it.
func TestEmptyFolder(t *testing.T) {
	needSandbox(t)
	a := fakeEnv(t)
	one, two := create(t, a, "uno", "~/a"), create(t, a, "due", "~/b")
	write(t, filepath.Join(two.Folders[0], "f"), "S")
	run := t.TempDir()
	for dir, want := range map[string]string{run: filepath.Join(run, "accountfence-hidden"), "": filepath.Join(a.Conf, "hidden"), "/nowhere": filepath.Join(a.Conf, "hidden")} {
		os.Remove(filepath.Join(a.Conf, "hidden"))
		t.Setenv("XDG_RUNTIME_DIR", dir)
		if s := inProfile(t, a, one, "ls '"+two.Folders[0]+"' 2>/dev/null; echo ok"); s != "ok\n" && os.Getuid() != 0 {
			t.Errorf("%q: %q", dir, s)
		}
		if i, err := os.Stat(want); err != nil || i.Mode().Perm() != 0 {
			t.Errorf("%q: %v", dir, err)
		}
	}
}

// The logs of the servers that cannot be made are not worth a session: nobody else can make them either.
func TestCacheReadOnly(t *testing.T) {
	needSandbox(t)
	a := fakeEnv(t)
	cache := filepath.Join(a.Home, "cache")
	write(t, cache, "") // a file, where the folder should be
	t.Setenv("XDG_CACHE_HOME", cache)
	if s := inProfile(t, a, create(t, a, "uno", "~/a"), "echo ok"); s != "ok\n" {
		t.Error(s)
	}
}

// In the sandbox the files of root look like somebody else's: ssh refuses the ones its settings include.
func TestSSHFiles(t *testing.T) {
	needSandbox(t)
	a := fakeEnv(t)
	p := create(t, a, "uno", "~/x")
	write(t, filepath.Join(a.Home, ".ssh", "config"), "Host *\n  include=\"/etc/hosts\" more/*\nInclude config\n")
	write(t, filepath.Join(a.Home, ".ssh", "more", "x"), "INCLUDE /etc/passwd")
	run := session(t, a, p)
	if s := run("[ -O /etc/hosts ] && [ -O /etc/passwd ] && echo mine"); s != "mine\n" {
		t.Error("they belong to others")
	}
	want, _ := os.ReadFile("/etc/passwd")
	if s := run("cat /etc/passwd"); s != string(want) {
		t.Errorf("not the same: %q", s)
	}
}
