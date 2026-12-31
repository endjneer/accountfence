//go:build linux

package main

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
)

const sys32 = "/mnt/c/Windows/System32/"

func hideWindow(*exec.Cmd) {}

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
	go func() { _ = c.Wait() }() // only to avoid leaving a zombie process
	return nil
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
		if b, err := exec.LookPath(t[0]); err == nil {
			return spawn(append(append([]string{b}, t[1:]...), cmd...)...)
		}
	}
	return errf("no terminal found. Open yours and type: accountfence %s", strings.Join(args, " "))
}

func openPage(url string) error {
	if wslDistro() != "" {
		return spawn(sys32+"rundll32.exe", "url.dll,FileProtocolHandler", url)
	}
	for _, b := range []string{"google-chrome", "chromium", "microsoft-edge", "brave-browser"} {
		if p, err := exec.LookPath(b); err == nil {
			return spawn(p, "--app="+url)
		}
	}
	return spawn("xdg-open", url)
}

func systemLanguage() string { return languageFromEnv() }
