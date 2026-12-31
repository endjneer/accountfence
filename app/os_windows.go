package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	newConsole = 0x00000010
	noWindow   = 0x08000000
)

func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: noWindow}
}

// linkFolder creates a junction: symbolic links on Windows require special rights.
func linkFolder(actual, link string) error {
	c := exec.Command("cmd.exe", "/c", "mklink", "/J", link, actual)
	hideWindow(c)
	return c.Run()
}

// openTerminal always uses the console version, which sits next to the one with the window.
func openTerminal(args ...string) error {
	exe, err := executable()
	if err != nil {
		return err
	}
	c := exec.Command(filepath.Join(filepath.Dir(exe), "accountfence.exe"), append([]string{"--pause"}, args...)...)
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: newConsole}
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}

func openPage(url string) error {
	for _, v := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		edge := filepath.Join(os.Getenv(v), `Microsoft\Edge\Application\msedge.exe`)
		if exists(edge) {
			return exec.Command(edge, "--app="+url).Start()
		}
	}
	return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
}

// lockFile tries to take the exclusive lock, without waiting.
func lockFile(f *os.File) bool {
	const exclusive, failImmediately = 0x2, 0x1
	var o syscall.Overlapped
	ok, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx").Call(f.Fd(), exclusive|failImmediately, 0, 1, 0, uintptr(unsafe.Pointer(&o)))
	return ok != 0
}

func systemLanguage() string {
	if l := languageFromEnv(); l != "" {
		return l
	}
	id, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	if id&0x3ff == 0x10 { // LANG_ITALIAN
		return "it"
	}
	return "en"
}
