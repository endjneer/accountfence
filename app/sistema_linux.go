//go:build linux

package main

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
)

const sys32 = "/mnt/c/Windows/System32/"

func nascondi(*exec.Cmd) {}

func collegaCartella(vera, link string) error { return os.Symlink(vera, link) }

func distroWSL() string {
	d := os.Getenv("WSL_DISTRO_NAME")
	if d == "" || !esiste(sys32+"cmd.exe") {
		return ""
	}
	return d
}

func lancia(argv ...string) error {
	c := exec.Command(argv[0], argv[1:]...)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if strings.HasPrefix(argv[0], sys32) {
		c.Dir = "/mnt/c/"
	}
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }() // solo per non lasciare un processo zombie
	return nil
}

// apriTerminale apre una finestra di terminale che esegue questo programma con gli argomenti dati.
func apriTerminale(args ...string) error {
	exe, err := eseguibile()
	if err != nil {
		return err
	}
	cmd := append([]string{exe, "--pausa"}, args...)
	if d := distroWSL(); d != "" {
		return lancia(append([]string{sys32 + "cmd.exe", "/c", "start", "", "wsl.exe", "-d", d, "--exec"}, cmd...)...)
	}
	for _, t := range [][]string{
		{"ptyxis", "--new-window", "--"}, {"gnome-terminal", "--"}, {"kgx", "--"}, {"konsole", "-e"},
		{"xfce4-terminal", "--disable-server", "-x"}, {"mate-terminal", "-x"}, {"kitty"}, {"alacritty", "-e"},
		{"foot"}, {"x-terminal-emulator", "-e"}, {"xterm", "-e"},
	} {
		if b, err := exec.LookPath(t[0]); err == nil {
			return lancia(append(append([]string{b}, t[1:]...), cmd...)...)
		}
	}
	return errf("non trovo un terminale. Apri il tuo e scrivi: accountfence %s", strings.Join(args, " "))
}

func apriPagina(url string) error {
	if distroWSL() != "" {
		return lancia(sys32+"rundll32.exe", "url.dll,FileProtocolHandler", url)
	}
	for _, b := range []string{"google-chrome", "chromium", "microsoft-edge", "brave-browser"} {
		if p, err := exec.LookPath(b); err == nil {
			return lancia(p, "--app="+url)
		}
	}
	return lancia("xdg-open", url)
}

func linguaSistema() string { return linguaDaEnv() }
