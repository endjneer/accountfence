package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// readyVar asks the first program in the sandbox to write its process number on descriptor 3.
const readyVar = "ACCOUNTFENCE_READY"

// The sandbox starts this same program, which becomes Claude right away.
func init() {
	if len(os.Args) > 2 && os.Args[1] == "--inside" {
		fmt.Fprintln(os.Stderr, "⛔", enter(os.Args[2:]))
		os.Exit(1)
	}
}

// enter is the first program in the sandbox. It returns only if argv cannot be started.
func enter(argv []string) error {
	// bubblewrap ignores Ctrl+C and the close requests (see launch), and what it starts inherits
	// this. A signal somebody listens to goes back to normal when the next program takes over. Until then a
	// request to close is for us: Claude would not know about it.
	asked := make(chan os.Signal, 1)
	signal.Notify(asked, os.Interrupt, syscall.SIGHUP, syscall.SIGTERM)
	go func() { <-asked; os.Exit(1) }()
	bin, err := exec.LookPath(argv[0])
	if err != nil {
		return err
	}
	if os.Getenv(readyVar) != "" {
		_ = os.Unsetenv(readyVar)
		w := os.NewFile(3, "ready")
		_, _ = fmt.Fprintln(w, os.Getpid()) // without it the launch goes on, but nothing is hidden again
		_ = w.Close()
	}
	return syscall.Exec(bin, argv, os.Environ())
}

// launch starts the sandbox c and returns the program running inside it, which is where signals
// must go: bubblewrap does not pass them on. As long as it runs, hidden stays hidden.
func launch(c *exec.Cmd, hidden func() []string, signals chan<- os.Signal, wanted ...os.Signal) (*os.Process, error) {
	if hidden == nil {
		signal.Notify(signals, wanted...)
		err := c.Start()
		return c.Process, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	c.ExtraFiles = []*os.File{w}
	c.Env = append(c.Env, readyVar+"=1")
	// If bubblewrap ends, Claude is killed on the spot and does not save the session. Ctrl+C and the
	// closing of the terminal reach every program: bubblewrap must ignore them.
	signal.Ignore(wanted...)
	err = c.Start()
	signal.Notify(signals, wanted...)
	_ = w.Close()
	if err != nil {
		return nil, err
	}
	var pid int
	if _, err := fmt.Fscanln(r, &pid); err != nil {
		return c.Process, nil // the sandbox did not start: Wait tells why
	}
	inner, err := os.FindProcess(pid)
	if err != nil {
		return c.Process, nil
	}
	go keepHidden(inner, hidden)
	return inner, nil
}

// keepHidden hides again what is replaced while the session is open. The sandbox covers the files it
// finds at launch: when another program puts a new file in the place of one of them, as Claude does
// with ~/.claude.json many times a day, the cover goes away with the old file.
func keepHidden(inner *os.Process, hidden func() []string) {
	proc := fmt.Sprintf("/proc/%d/", inner.Pid)
	root, err := os.Open(proc + "root")
	if err != nil {
		return // it has already ended
	}
	defer func() { _ = root.Close() }()
	mounts, err := os.Open(proc + "ns/mnt")
	if err != nil {
		return
	}
	defer func() { _ = mounts.Close() }()
	const getOwner = 0xb701 // NS_GET_USERNS: the user namespace the mounts belong to
	owner, _, e := syscall.Syscall(syscall.SYS_IOCTL, mounts.Fd(), getOwner, 0)
	if e != 0 {
		return
	}
	defer func() { _ = syscall.Close(int(owner)) }()

	// The kernel tells when something new appears in a folder. It does not always (there is a limit to
	// the folders watched, and disks mounted later are not reported): every now and then we look anyway.
	const interval, pause = 2 * time.Second, 50 * time.Millisecond
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		fd = -1
	}
	news := os.NewFile(uintptr(fd), "inotify") // nil if fd is not valid
	defer func() { _ = news.Close() }()
	buffer := make([]byte, 4096)
	for inner.Signal(syscall.Signal(0)) == nil {
		start := time.Now()
		paths := hidden()
		for _, v := range paths {
			if !responds(filepath.Dir(v)) {
				continue
			}
			_, _ = syscall.InotifyAddWatch(fd, filepath.Dir(v), syscall.IN_CREATE|syscall.IN_MOVED_TO)
		}
		for _, v := range paths {
			if !responds(v) {
				continue
			}
			actual, err := os.Stat(v)
			if err != nil {
				continue
			}
			seen, err := os.Stat(fmt.Sprintf("/proc/self/fd/%d%s", root.Fd(), v))
			if err != nil || !os.SameFile(actual, seen) {
				continue
			}
			// Where bubblewrap runs with administrator rights only they could: the guard stops the
			// session at the next message.
			if err := cover(owner, mounts.Fd(), v, actual.IsDir()); errors.Is(err, syscall.EPERM) {
				return
			}
		}
		if news.SetReadDeadline(time.Now().Add(interval)) != nil {
			time.Sleep(interval)
		} else if _, err := news.Read(buffer); err == nil {
			time.Sleep(pause - time.Since(start)) // a folder where files come and go must not keep us busy
		}
	}
}

// mount: point shows what is in the folder root of the disk.
type mount struct{ disk, root, point, kind string }

func readMounts() (v []mount) {
	plain := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	b, _ := os.ReadFile("/proc/self/mountinfo")
	for _, line := range strings.Split(string(b), "\n") {
		place, kind, _ := strings.Cut(line, " - ")
		if f := strings.Fields(place); len(f) > 4 {
			v = append(v, mount{f[2], plain.Replace(f[3]), plain.Replace(f[4]), kind})
		}
	}
	return v
}

// ask looks at a path, however long it takes. What has been asked to a disk kept by a program, such as sshfs,
// cannot be taken back: until it answers, whoever asked does not even end, and Claude would wait for the hook.
// There another program asks, which can be left behind.
func ask(path string) {
	for _, m := range readMounts() {
		if strings.HasPrefix(m.kind, "fuse") && inside(path, m.point) {
			_ = exec.Command("stat", "--", path).Run()
		}
	}
	_, _ = os.Stat(path)
}

// otherViews lists the other places where the same files are found. WSL shows the whole Linux disk again
// in /mnt/wslg/distro, Docker Desktop shows in /mnt/wsl the folders given to its containers, and anyone
// can mount a folder twice.
func otherViews(paths []string) []string {
	mounts := readMounts() // without them only the paths themselves are hidden
	var all []string
	for _, p := range paths {
		if !responds(p) {
			continue
		}
		var own mount
		for _, m := range mounts {
			if inside(p, m.point) && len(m.point) >= len(own.point) {
				own = m
			}
		}
		onDisk := move(p, own.point, own.root)
		for _, m := range mounts {
			view, same := "", p
			switch {
			case m.disk != own.disk:
				continue
			case inside(onDisk, m.root):
				view = move(onDisk, m.root, m.point)
			case inside(m.root, onDisk): // only a part of it
				view, same = m.point, move(m.root, onDisk, p)
			}
			if view == "" || inside(view, p) {
				continue
			}
			x, err := os.Stat(view)
			if y, err2 := os.Stat(same); err == nil && err2 == nil && os.SameFile(x, y) {
				all = append(all, view)
			}
		}
	}
	return all
}

// sshFiles gives a copy, in a folder of ours, of the files of root that the settings of ssh include. In the
// sandbox only the user has a name: those files look like somebody else's, and ssh would refuse to start,
// which stops git too. Fedora, Debian 13 and the latest versions of Ubuntu have some.
func sshFiles(home, folder string) map[string]string {
	all, seen := map[string]string{}, map[string]bool{}
	var read func(file, from string, checked bool)
	read = func(file, from string, checked bool) {
		b, err := os.ReadFile(file)
		if err != nil || seen[file] {
			return
		}
		seen[file] = true
		// The files that others can change, or that belong to another user, are refused outside too.
		if i, err := os.Stat(file); checked && err == nil && i.Sys().(*syscall.Stat_t).Uid == 0 && i.Mode()&0o22 == 0 {
			c := filepath.Join(folder, strings.ReplaceAll(file[1:], "/", "_"))
			old, err := os.ReadFile(c)
			if err != nil || string(old) != string(b) {
				_ = os.MkdirAll(folder, 0o700)
				err = writeAtomic(c, b, 0o600)
			}
			if err == nil {
				all[followLinks(file)] = c
			}
		}
		for _, line := range strings.Split(string(b), "\n") {
			w := strings.Fields(strings.Replace(line, "=", " ", 1))
			if len(w) == 0 || !strings.EqualFold(w[0], "Include") {
				continue
			}
			for _, v := range w[1:] {
				if v = strings.Trim(v, `"`); strings.HasPrefix(v, "~/") {
					v = filepath.Join(home, v[2:])
				} else if !filepath.IsAbs(v) {
					v = filepath.Join(from, v)
				}
				files, _ := filepath.Glob(v)
				for _, f := range files {
					read(f, from, true)
				}
			}
		}
	}
	read("/etc/ssh/ssh_config", "/etc/ssh", false) // ssh does not look at whose this one is
	read("/usr/etc/ssh/ssh_config", "/etc/ssh", false)
	read(filepath.Join(home, ".ssh", "config"), filepath.Join(home, ".ssh"), true)
	return all
}

// move gives the place that p, which is inside from, would have inside to.
func move(p, from, to string) string {
	return filepath.Join(to, strings.TrimPrefix(p, strings.TrimSuffix(from, "/")))
}

// setns is missing from the syscall package for some processors.
var setns = map[string]uintptr{"386": 346, "amd64": 308, "arm": 375, "arm64": 268, "loong64": 268, "riscv64": 268}[runtime.GOARCH]

// cover hides a path in a sandbox that is already running, given the namespaces it lives in. Only a
// process with a single thread can enter them and a Go program always has several, so a copy of this
// one does it: it has just one, and until it ends it can only call the system, nothing else of Go.
//
//go:noinline
//go:norace
func cover(owner, mounts uintptr, path string, dir bool) error {
	target, err := syscall.BytePtrFromString(path)
	if err != nil {
		return err
	}
	source, kind, options, flags := "/dev/null\x00", "\x00", "\x00", uintptr(syscall.MS_BIND)
	if dir {
		source, kind, options, flags = "tmpfs\x00", "tmpfs\x00", "mode=0\x00", syscall.MS_RDONLY|syscall.MS_NOSUID|syscall.MS_NODEV
	}
	const setMask = 2
	every, before := ^uint64(0), uint64(0)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// A signal received by the copy would be handled by Go.
	_, _, _ = syscall.RawSyscall6(syscall.SYS_RT_SIGPROCMASK, setMask, uintptr(unsafe.Pointer(&every)), uintptr(unsafe.Pointer(&before)), 8, 0, 0)
	pid, _, e := syscall.RawSyscall6(syscall.SYS_CLONE, uintptr(syscall.SIGCHLD), 0, 0, 0, 0, 0)
	if e == 0 && pid == 0 {
		_, _, _ = syscall.RawSyscall(setns, owner, syscall.CLONE_NEWUSER, 0) // refused to root, who is already there
		_, _, e = syscall.RawSyscall(setns, mounts, syscall.CLONE_NEWNS, 0)
		if e == 0 {
			_, _, e = syscall.RawSyscall6(syscall.SYS_MOUNT, uintptr(unsafe.Pointer(unsafe.StringData(source))), uintptr(unsafe.Pointer(target)),
				uintptr(unsafe.Pointer(unsafe.StringData(kind))), flags, uintptr(unsafe.Pointer(unsafe.StringData(options))), 0)
		}
		for {
			_, _, _ = syscall.RawSyscall(syscall.SYS_EXIT, uintptr(e), 0, 0)
		}
	}
	_, _, _ = syscall.RawSyscall6(syscall.SYS_RT_SIGPROCMASK, setMask, uintptr(unsafe.Pointer(&before)), 0, 8, 0, 0)
	if e != 0 {
		return e
	}
	var status syscall.WaitStatus
	for {
		if _, err := syscall.Wait4(int(pid), &status, 0, nil); err != syscall.EINTR {
			break
		}
	}
	if n := status.ExitStatus(); n != 0 {
		return syscall.Errno(n)
	}
	return nil
}
