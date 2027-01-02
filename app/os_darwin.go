package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func hideWindow(*exec.Cmd) {}

func attachConsole() {}

func linkFolder(actual, link string) error { return os.Symlink(actual, link) }

// useShellPath: the terminal of macOS runs everything through the user's shell already.
func useShellPath() {}

// openTerminal goes through a .command file: it opens in the terminal chosen by the user, without
// asking for permission to control other apps.
func openTerminal(args ...string) error {
	exe, err := executable()
	if err != nil {
		return err
	}
	a, err := newEnvironment()
	if err != nil {
		return err
	}
	line := "exec"
	for _, x := range append([]string{exe, "--pause"}, args...) {
		line += " " + quote(x)
	}
	f := filepath.Join(a.Conf, "launch", reNonSlug.ReplaceAllString(strings.Join(args, "-"), "-")+".command")
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(f, []byte("#!/bin/bash\nclear\n"+line+"\n"), 0o700); err != nil {
		return err
	}
	if out, err := exec.Command("/usr/bin/open", f).CombinedOutput(); err != nil {
		return errf("cannot open the terminal: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func openPage(url string) error {
	for _, b := range []string{"Google Chrome", "Microsoft Edge", "Brave Browser"} {
		if exists("/Applications/" + b + ".app") {
			return exec.Command("/usr/bin/open", "-na", b, "--args", "--app="+url).Run()
		}
	}
	return exec.Command("/usr/bin/open", url).Run()
}

// systemLanguage: an app opened from the Finder does not have the terminal's variables.
func systemLanguage() string {
	if l := languageFromEnv(); l != "" {
		return l
	}
	out, _ := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLocale").Output()
	return string(out)
}
