package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

const (
	nuovaConsole  = 0x00000010
	senzaFinestra = 0x08000000
)

func nascondi(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: senzaFinestra}
}

// collegaCartella crea una giunzione: i link simbolici su Windows richiedono diritti particolari.
func collegaCartella(vera, link string) error {
	c := exec.Command("cmd.exe", "/c", "mklink", "/J", link, vera)
	nascondi(c)
	return c.Run()
}

// apriTerminale usa sempre la versione da console, che sta accanto a quella con la finestra.
func apriTerminale(args ...string) error {
	exe, err := eseguibile()
	if err != nil {
		return err
	}
	c := exec.Command(filepath.Join(filepath.Dir(exe), "accountfence.exe"), append([]string{"--pausa"}, args...)...)
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: nuovaConsole}
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}

func apriPagina(url string) error {
	for _, v := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		edge := filepath.Join(os.Getenv(v), `Microsoft\Edge\Application\msedge.exe`)
		if esiste(edge) {
			return exec.Command(edge, "--app="+url).Start()
		}
	}
	return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
}

// bloccaFile prova a prendere il blocco esclusivo, senza aspettare.
func bloccaFile(f *os.File) bool {
	const esclusivo, subito = 0x2, 0x1
	var o syscall.Overlapped
	ok, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx").Call(f.Fd(), esclusivo|subito, 0, 1, 0, uintptr(unsafe.Pointer(&o)))
	return ok != 0
}

func linguaSistema() string {
	if l := linguaDaEnv(); l != "" {
		return l
	}
	id, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	if id&0x3ff == 0x10 { // LANG_ITALIAN
		return "it"
	}
	return "en"
}
