package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func (a Ambiente) profiloCorrente() (Registro, Profilo, error) {
	r, err := a.carica()
	if err != nil {
		return r, Profilo{}, err
	}
	i, err := r.trova(os.Getenv(varProfilo))
	if err != nil {
		return r, Profilo{}, errors.New("questa sessione non appartiene a nessun profilo: riaprila da AccountFence")
	}
	return r, r.Profili[i], nil
}

// guardia è l'hook a ogni messaggio. Un errore blocca il messaggio.
func (a Ambiente) guardia(sandbox bool) error {
	r, p, err := a.profiloCorrente()
	if err != nil {
		return err
	}
	if e := a.emailVera(r, p); !strings.EqualFold(e, p.Email) {
		return errors.New(messaggioAccount(p, e))
	}
	if !sandbox {
		return nil
	}
	// La sandbox si decide all'avvio: una cartella assegnata dopo resterebbe visibile.
	for _, v := range a.vietati(r, p) {
		if voci, err := os.ReadDir(v); err == nil && len(voci) > 0 {
			return fmt.Errorf("questa sessione può leggere %s, che è di un altro account. Chiudila e riaprila da AccountFence", v)
		}
	}
	return nil
}

func (a Ambiente) stato() string {
	_, p, err := a.profiloCorrente()
	if err != nil {
		return "\x1b[1;31m⛔ " + err.Error() + "\x1b[0m"
	}
	if e := a.emailCollegata(p); e != "" && !strings.EqualFold(e, p.Email) {
		return fmt.Sprintf("\x1b[1;31m⛔ ACCOUNT SBAGLIATO: %s (atteso %s)\x1b[0m", e, p.Email)
	}
	var r, g, b int
	fmt.Sscanf(p.Colore, "#%02x%02x%02x", &r, &g, &b)
	return fmt.Sprintf("\x1b[1;38;2;%d;%d;%dm● %s\x1b[0m · %s", r, g, b, p.Nome, p.Email)
}

var reDisco = regexp.MustCompile(`(^|[^a-z0-9/])/(?:mnt/|cygdrive/)?([a-z])/`)

// cita dice se un comando nomina un percorso, nelle forme usate da cmd, PowerShell e Git Bash.
func cita(testo, percorso, home string) bool {
	n := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, `\`, "/")) }
	t, h, v := n(testo), n(home), strings.TrimSuffix(n(percorso), "/")
	for _, x := range []string{"$env:userprofile", "${env:userprofile}", "%userprofile%", "${home}", "$home"} {
		t = strings.ReplaceAll(t, x, h)
	}
	t = strings.ReplaceAll(t, "~/", h+"/")
	for strings.Contains(t, "//") {
		t = strings.ReplaceAll(t, "//", "/")
	}
	t = reDisco.ReplaceAllString(t, "$1$2:/")
	for i := 0; ; {
		j := strings.Index(t[i:], v)
		if j < 0 {
			return false
		}
		i += j + len(v)
		// "c:/lavoro" non deve bloccare "c:/lavoro2".
		if i == len(t) || !strings.ContainsRune("abcdefghijklmnopqrstuvwxyz0123456789_-.", rune(t[i])) {
			return true
		}
	}
}

// filtro è l'hook PreToolUse usato su Windows, dove non c'è una sandbox: ferma gli strumenti che
// puntano ai file di un altro account.
func (a Ambiente) filtro(in io.Reader) error {
	r, p, err := a.profiloCorrente()
	if err != nil {
		return err
	}
	var d struct {
		Cwd   string         `json:"cwd"`
		Input map[string]any `json:"tool_input"`
	}
	if err := json.NewDecoder(in).Decode(&d); err != nil {
		return fmt.Errorf("richiesta non leggibile: %w", err)
	}
	vietati := append(a.vietati(r, p), a.configAltrui(p)...)
	for _, campo := range []string{"command", "file_path", "path", "notebook_path", "pattern"} {
		s, _ := d.Input[campo].(string)
		if s == "" {
			continue
		}
		forme := []string{s}
		if campo != "command" && !filepath.IsAbs(s) {
			forme = append(forme, filepath.Join(d.Cwd, s))
		}
		for _, v := range vietati {
			for _, f := range forme {
				if cita(f, v, a.Home) {
					return fmt.Errorf("%s appartiene a un altro account Claude e da qui non è accessibile, per scelta dell'utente: non cercare altre strade", v)
				}
			}
		}
	}
	return nil
}
