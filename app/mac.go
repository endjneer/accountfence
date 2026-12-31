package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const sandboxExec = "/usr/bin/sandbox-exec"

// macProfile writes the macOS sandbox rules: everything is allowed, except what belongs to the
// other accounts. The last matching rule wins.
func (a Environment) macProfile(r Registry, p Profile) string {
	lit := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}
	rule := func(action, what string, paths ...string) string {
		s := "(" + action + " " + what
		for _, x := range paths {
			// The same file can also be reached through the data volume.
			s += " (subpath " + lit(x) + ") (subpath " + lit("/System/Volumes/Data"+x) + ")"
		}
		return s + ")\n"
	}
	const all = "file-read* file-write*"
	s := "(version 1)\n(allow default)\n" + rule("deny", all, append(a.forbidden(r, p), a.Data)...)
	if !p.Default {
		s += rule("allow", all, a.configDir(p))
	}
	return s + rule("deny", "file-write*", a.Conf)
}

// realName returns the path with capitals and accents as they are on disk. On Mac and Windows
// "~/progetti" also opens "~/Progetti", but the sandbox rules compare the real name.
func realName(p string) string {
	// On Linux the name is already the real one, and this avoids reading a folder for each level at
	// every launch: the guard and the status line go through here at every message.
	if runtime.GOOS == "linux" {
		return p
	}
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
