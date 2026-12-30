package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func nascondi(*exec.Cmd) {}

func collegaCartella(vera, link string) error { return os.Symlink(vera, link) }

// apriTerminale passa da un file .command: si apre nel terminale scelto dall'utente, senza chiedere
// il permesso di controllare altre app.
func apriTerminale(args ...string) error {
	exe, err := eseguibile()
	if err != nil {
		return err
	}
	a, err := nuovoAmbiente()
	if err != nil {
		return err
	}
	riga := "exec"
	for _, x := range append([]string{exe, "--pausa"}, args...) {
		riga += " '" + strings.ReplaceAll(x, "'", `'\''`) + "'"
	}
	f := filepath.Join(a.Conf, "avvio", reNonSlug.ReplaceAllString(strings.Join(args, "-"), "-")+".command")
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(f, []byte("#!/bin/bash\nclear\n"+riga+"\n"), 0o700); err != nil {
		return err
	}
	if out, err := exec.Command("/usr/bin/open", f).CombinedOutput(); err != nil {
		return errf("non riesco ad aprire il terminale: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func apriPagina(url string) error {
	for _, b := range []string{"Google Chrome", "Microsoft Edge", "Brave Browser"} {
		if esiste("/Applications/" + b + ".app") {
			return exec.Command("/usr/bin/open", "-na", b, "--args", "--app="+url).Run()
		}
	}
	return exec.Command("/usr/bin/open", url).Run()
}

// linguaSistema: un'app aperta dal Finder non ha le variabili del terminale.
func linguaSistema() string {
	if l := linguaDaEnv(); l != "" {
		return l
	}
	out, _ := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLocale").Output()
	return string(out)
}
