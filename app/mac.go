package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const sandboxExec = "/usr/bin/sandbox-exec"

// profiloMac scrive le regole della sandbox di macOS: tutto permesso, tranne ciò che è degli altri
// account. L'ultima regola che corrisponde vince.
func (a Ambiente) profiloMac(r Registro, p Profilo) string {
	lit := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}
	regola := func(azione, cosa string, percorsi ...string) string {
		s := "(" + azione + " " + cosa
		for _, x := range percorsi {
			// Lo stesso file si raggiunge anche dal volume dei dati.
			s += " (subpath " + lit(x) + ") (subpath " + lit("/System/Volumes/Data"+x) + ")"
		}
		return s + ")\n"
	}
	const tutto = "file-read* file-write*"
	s := "(version 1)\n(allow default)\n" + regola("deny", tutto, append(a.vietati(r, p), a.Dati)...)
	if !p.Predefinito {
		s += regola("allow", tutto, a.configDir(p))
	}
	return s + regola("deny", "file-write*", a.Conf)
}

// nomeVero restituisce il percorso con maiuscole e accenti come sono sul disco. Su Mac e Windows
// "~/progetti" apre anche "~/Progetti", ma le regole della sandbox confrontano il nome vero.
func nomeVero(p string) string {
	// Su Linux il nome è già quello vero, e si evita di leggere una cartella per ogni livello a ogni
	// avvio: guardia e status line passano di qui a ogni messaggio.
	if runtime.GOOS == "linux" {
		return p
	}
	padre := filepath.Dir(p)
	if padre == p {
		return p
	}
	padre = nomeVero(padre)
	p = filepath.Join(padre, filepath.Base(p))
	info, err := os.Lstat(p)
	if err != nil {
		return p
	}
	voci, _ := os.ReadDir(padre)
	for _, v := range voci {
		if v.Name() == filepath.Base(p) {
			return p
		}
	}
	for _, v := range voci {
		if i, err := v.Info(); err == nil && os.SameFile(i, info) {
			return filepath.Join(padre, v.Name())
		}
	}
	return p
}

// eseguibile restituisce il percorso del programma da terminale, anche quando a girare è
// l'intermediario di VS Code o la versione con la finestra. Su Linux e Mac l'intermediario è un
// link, che va risolto; su Windows è una copia che sta accanto, e usata come hook non bloccherebbe.
func eseguibile() (string, error) {
	e, err := os.Executable()
	if err != nil {
		return "", err
	}
	if e, err = filepath.EvalSymlinks(e); err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		if x := filepath.Join(filepath.Dir(e), "accountfence.exe"); esiste(x) {
			return x, nil
		}
	}
	return e, nil
}
