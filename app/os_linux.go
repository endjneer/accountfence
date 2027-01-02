//go:build linux

package main

import (
	"cmp"
	"context"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const sys32 = "/mnt/c/Windows/System32/"

func hideWindow(*exec.Cmd) {}

func attachConsole() {}

func linkFolder(actual, link string) error { return os.Symlink(actual, link) }

func wslDistro() string {
	d := os.Getenv("WSL_DISTRO_NAME")
	if d == "" || !exists(sys32+"cmd.exe") {
		return ""
	}
	return d
}

func spawn(argv ...string) error {
	c := exec.Command(argv[0], argv[1:]...)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if strings.HasPrefix(argv[0], sys32) {
		c.Dir = "/mnt/c/"
	}
	if err := c.Start(); err != nil {
		return err
	}
	// What cannot open ends at once, with an error.
	ended := make(chan error, 1)
	go func() { ended <- c.Wait() }()
	select {
	case err := <-ended:
		return err
	case <-time.After(time.Second):
		return nil
	}
}

// useShellPath takes the PATH of the user's shell. The terminals opened from the window run this program
// directly, without what ~/.bashrc adds: Claude would not find the Node of nvm and what comes with it.
func useShellPath() {
	const mark = "accountfence:"
	options := "-ic"
	if wslDistro() != "" {
		options = "-lic" // there the first shell of a terminal is the one that reads ~/.profile too
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, cmp.Or(os.Getenv("SHELL"), "/bin/bash"), options, `echo; echo "`+mark+`$PATH"`)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // it must not take the terminal from us
	c.WaitDelay = time.Second
	out, _ := c.Output() // without an answer PATH stays as it is
	for _, line := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(line, mark); ok && v != "" {
			before := os.Getenv("PATH")
			_ = os.Setenv("PATH", v)
			// Shells with a language of their own, such as nushell, do not answer with a list of folders.
			if _, err := exec.LookPath("sh"); err != nil {
				_ = os.Setenv("PATH", before)
			}
		}
	}
}

// openTerminal opens a terminal window that runs this program with the given arguments.
func openTerminal(args ...string) error {
	exe, err := executable()
	if err != nil {
		return err
	}
	cmd := append([]string{exe, "--pause"}, args...)
	if d := wslDistro(); d != "" {
		return spawn(append([]string{sys32 + "cmd.exe", "/c", "start", "", "wsl.exe", "-d", d, "--exec"}, cmd...)...)
	}
	for _, t := range [][]string{
		{"ptyxis", "--new-window", "--"}, {"gnome-terminal", "--"}, {"kgx", "--"}, {"konsole", "-e"},
		{"xfce4-terminal", "--disable-server", "-x"}, {"mate-terminal", "-x"}, {"kitty"}, {"alacritty", "-e"},
		{"foot"}, {"x-terminal-emulator", "-e"}, {"xterm", "-e"},
	} {
		if b, err := exec.LookPath(t[0]); err == nil && spawn(append(append([]string{b}, t[1:]...), cmd...)...) == nil {
			return nil
		}
	}
	return errf("no terminal found. Open yours and type: accountfence %s", strings.Join(args, " "))
}

func openPage(url string) error {
	if wslDistro() != "" {
		// Windows looks once a second for the ports opened here: before that the page would not be found.
		time.Sleep(1500 * time.Millisecond)
		return spawn(sys32+"rundll32.exe", "url.dll,FileProtocolHandler", url)
	}
	for _, b := range []string{"google-chrome", "chromium", "microsoft-edge", "brave-browser"} {
		if p, err := exec.LookPath(b); err == nil && spawn(p, "--app="+url) == nil {
			return nil
		}
	}
	return spawn("xdg-open", url)
}

func systemLanguage() string { return languageFromEnv() }
