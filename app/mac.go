package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

const sandboxExec = "/usr/bin/sandbox-exec"

// macProfile writes the macOS sandbox rules: everything is allowed, except what belongs to the
// other accounts. The last matching rule wins.
func (a Environment) macProfile(r Registry, p Profile) string {
	lit := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}
	rule := func(action, what, match string, paths ...string) string {
		s := "(" + action + " " + what
		for _, x := range paths {
			// The same file can also be reached through the data volume.
			s += " (" + match + " " + lit(x) + ") (" + match + " " + lit("/System/Volumes/Data"+x) + ")"
		}
		return s + ")\n"
	}
	const all = "file-read* file-write*"
	data, conf := withReal(a.Data), withReal(a.Conf)
	hidden := append(a.hidden(r, p), data...)
	s := "(version 1)\n(allow default)\n"
	// macOS does not start this one in a sandbox, and Claude needs it to stop what it has started.
	s += `(allow process-exec* (literal "/bin/ps") (with no-sandbox))` + "\n"
	s += rule("deny", all, "subpath", hidden...)
	if !p.Default {
		// git and Node look at every folder above the file they open: they may know that this one exists.
		s += rule("allow", "file-read-metadata", "literal", data...)
		s += rule("allow", all, "subpath", withReal(a.configDir(p))...)
	}
	s += rule("deny", "file-write*", "subpath", conf...)
	// The rules follow the names: with a new name for a folder above these, everything would be in view.
	var above []string
	for _, x := range append(hidden, conf...) {
		for x = filepath.Dir(x); x != filepath.Dir(x) && !slices.Contains(above, x); x = filepath.Dir(x) {
			above = append(above, x)
		}
	}
	return s + rule("deny", "file-write-unlink", "literal", above...)
}

// realName returns the path with capitals and accents as they are on disk. On Mac and Windows
// "~/progetti" also opens "~/Progetti", but the sandbox rules compare the real name.
func realName(p string) string {
	parent := filepath.Dir(p)
	if parent == p {
		return p
	}
	parent = realName(parent)
	p = filepath.Join(parent, filepath.Base(p))
	info, err := os.Lstat(p)
	if err != nil {
		return p
	}
	// On Linux only the disks of Windows ignore capitals, such as C: in WSL: there the name is found also
	// with the opposite ones. Elsewhere it is already the real one, and this avoids reading a folder for
	// each level: the guard and the status line go through here at every message.
	if runtime.GOOS == "linux" {
		twin := filepath.Join(parent, strings.Map(func(r rune) rune {
			if unicode.IsUpper(r) {
				return unicode.ToLower(r)
			}
			return unicode.ToUpper(r)
		}, filepath.Base(p)))
		if i, err := os.Lstat(twin); twin == p || err != nil || !os.SameFile(i, info) {
			return p
		}
	}
	entries, _ := os.ReadDir(parent)
	for _, v := range entries {
		if v.Name() == filepath.Base(p) {
			return p
		}
	}
	for _, v := range entries {
		if i, err := v.Info(); err == nil && os.SameFile(i, info) {
			return filepath.Join(parent, v.Name())
		}
	}
	return p
}

// followLinks follows the links, also when the last parts of the path do not exist yet.
func followLinks(p string) string {
	if !responds(p) {
		return p
	}
	if v, err := filepath.EvalSymlinks(p); err == nil {
		return v
	}
	parent := filepath.Dir(p)
	if parent == p {
		return p
	}
	return filepath.Join(followLinks(parent), filepath.Base(p))
}

// realPath is where a path really leads to, written as it is on disk.
func realPath(p string) string {
	if p = followLinks(p); responds(p) {
		p = realName(p)
	}
	return p
}

type question struct {
	since    time.Time
	answered chan struct{}
}

// questions are those about paths whose disk has not answered yet.
var questions sync.Map

// patience is how long a disk is given to answer. One that has gone to sleep takes longer: the folders
// on it are hidden when it wakes up.
const patience = 2 * time.Second

// responds tells whether something can be asked about a path. A network disk that has gone away keeps
// whoever asks waiting, even forever: it must not stop the other accounts. Until the answer comes the
// same question is not asked again.
func responds(path string) bool {
	v, asked := questions.LoadOrStore(path, &question{time.Now(), make(chan struct{})})
	q := v.(*question)
	if !asked {
		go func() {
			_, _ = os.Stat(path)
			questions.Delete(path)
			close(q.answered)
		}()
	}
	select {
	case <-q.answered:
		return true
	case <-time.After(time.Until(q.since.Add(patience))):
		return false
	}
}

// withReal adds the place each path really leads to, when there are links along the way.
func withReal(paths ...string) []string {
	all := slices.Clone(paths)
	for _, x := range paths {
		if v := realPath(x); v != x {
			all = append(all, v)
		}
	}
	return all
}

// executable returns the path of the terminal program, even when the one running is the VS Code
// wrapper or the version with the window. On Linux and Mac the wrapper is a link, which must be
// resolved; on Windows it is a copy sitting next to it, and used as a hook it would not block.
func executable() (string, error) {
	e, err := os.Executable()
	if err != nil {
		return "", err
	}
	if e, err = filepath.EvalSymlinks(e); err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		if x := filepath.Join(filepath.Dir(e), "accountfence.exe"); exists(x) {
			return x, nil
		}
	}
	return e, nil
}

// temporaryPlace tells whether the app runs from the disk image it came in, or from the copy macOS
// makes of a downloaded app that was never moved. Neither path lasts, and it would end up in
// Claude's hooks and in VS Code's settings.
func temporaryPlace(exe string) bool {
	return strings.HasPrefix(exe, "/Volumes/AccountFence") || strings.Contains(exe, "/AppTranslocation/")
}

// checkPlace refuses to open the window from a place that does not last.
func checkPlace() error {
	exe, err := executable()
	if err != nil || runtime.GOOS != "darwin" || !temporaryPlace(exe) {
		return err
	}
	return errf("drag AccountFence into the Applications folder first, then open it from there")
}

// openApp opens the Mac app the program is part of, if there is one.
func openApp() bool {
	exe, err := executable()
	if err != nil || runtime.GOOS != "darwin" || !exists(filepath.Join(filepath.Dir(exe), "AccountFenceApp")) {
		return false
	}
	return exec.Command("/usr/bin/open", filepath.Dir(filepath.Dir(filepath.Dir(exe)))).Run() == nil
}
