package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func finto(t *testing.T) Ambiente {
	h, _ := filepath.EvalSymlinks(t.TempDir())
	return Ambiente{h, filepath.Join(h, ".config", "accountfence"), filepath.Join(h, ".local", "share", "accountfence", "profili")}
}

func crea(t *testing.T, a Ambiente, nome, cartella string) Profilo {
	t.Helper()
	p, err := a.imposta(Profilo{Nome: nome, Email: strings.ReplaceAll(nome, " ", "") + "@esempio.it", Cartelle: []string{cartella}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func scrivi(t *testing.T, f, testo string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(f), 0o755)
	if err := os.WriteFile(f, []byte(testo), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCartelleRifiutate(t *testing.T) {
	a := finto(t)
	crea(t, a, "uno", "~/lavoro")
	os.Symlink(filepath.Join(a.Home, "lavoro"), filepath.Join(a.Home, "link"))
	for _, c := range []string{"~", "/", "relativa", "~/lavoro", "~/lavoro/sub", "~/link", "~/.claude", "~/.config", "~/.local/x"} {
		if _, err := a.imposta(Profilo{Nome: "due", Email: "due@esempio.it", Cartelle: []string{c}}); err == nil {
			t.Errorf("%s doveva essere rifiutata", c)
		}
	}
	crea(t, a, "due", "~/lavoro2") // prefisso uguale, cartella diversa
}

func TestIDNonRiusato(t *testing.T) {
	a := finto(t)
	p := crea(t, a, "Uno Due", "~/x")
	if err := a.togli(p.ID); err != nil {
		t.Fatal(err)
	}
	if q := crea(t, a, "Uno Due", "~/x"); q.ID == p.ID {
		t.Error("un profilo nuovo erediterebbe login e cronologia di quello tolto")
	}
}

func TestVariabili(t *testing.T) {
	a := finto(t)
	p := crea(t, a, "uno", "~/x")
	e := strings.Join(a.variabili(p, []string{"PATH=/bin", "ANTHROPIC_API_KEY=k", "CLAUDE_CONFIG_DIR=/altro"}), "\n")
	if strings.Contains(e, "API_KEY") || strings.Contains(e, "/altro") || !strings.Contains(e, "PATH=/bin") || !strings.Contains(e, "CLAUDE_CONFIG_DIR="+a.configDir(p)) {
		t.Error(e)
	}
}

func TestSandbox(t *testing.T) {
	if runtime.GOOS == "windows" || provaSandbox() != nil {
		t.Skip("sandbox non disponibile")
	}
	a := finto(t)
	scrivi(t, filepath.Join(a.Home, ".claude", "segreto"), "S")
	scrivi(t, filepath.Join(a.Home, ".claude.json"), "S")
	uno, due := crea(t, a, "uno", "~/a"), crea(t, a, "due", "~/b")
	scrivi(t, filepath.Join(due.Cartelle[0], "f"), "S")
	scrivi(t, filepath.Join(a.configDir(due), "f"), "S")
	r, _ := a.carica()
	sh := func(s string) string {
		c, err := a.comando(r, uno, []string{"sh", "-c", s})
		if err != nil {
			t.Fatal(err)
		}
		out, _ := c.Output()
		return string(out)
	}
	for _, f := range []string{due.Cartelle[0] + "/f", a.configDir(due) + "/f", a.Home + "/.claude/segreto", a.Home + "/.claude.json"} {
		if sh("cat '"+f+"'") != "" {
			t.Errorf("legge %s", f)
		}
	}
	sh("echo x > " + due.Cartelle[0] + "/nuovo; echo x > " + a.registro() + "; echo x > " + uno.Cartelle[0] + "/mio; echo x > " + a.configDir(uno) + "/mio")
	if esiste(due.Cartelle[0]+"/nuovo") || !esiste(uno.Cartelle[0]+"/mio") || !esiste(a.configDir(uno)+"/mio") {
		t.Error("scritture sbagliate")
	}
	if _, err := a.carica(); err != nil {
		t.Error("Claude ha modificato il registro")
	}
}

func TestGuardia(t *testing.T) {
	a := finto(t)
	uno, due := crea(t, a, "uno", "~/a"), crea(t, a, "due", "~/b")
	t.Setenv(varProfilo, uno.ID)
	scrivi(t, a.fileAccount(uno), `{"oauthAccount":{"emailAddress":"UNO@esempio.it"}}`)
	if err := a.guardia(true); err != nil {
		t.Error(err)
	}
	scrivi(t, due.Cartelle[0]+"/f", "S")
	if a.guardia(true) == nil {
		t.Error("sessione non isolata accettata")
	}
	scrivi(t, a.fileAccount(uno), `{"oauthAccount":{"emailAddress":"altro@esempio.it"}}`)
	if a.guardia(false) == nil {
		t.Error("account sbagliato accettato")
	}
	t.Setenv(varProfilo, "")
	if a.guardia(false) == nil {
		t.Error("sessione senza profilo accettata")
	}
}

func TestCita(t *testing.T) {
	const home, v = `C:\Users\Mario`, `C:\Users\Mario\Lavoro`
	for s, atteso := range map[string]bool{
		`type C:\Users\mario\lavoro\a.txt`: true, `cat /c/Users/Mario/Lavoro/a`: true, `cat "/mnt/c/users/mario/lavoro"`: true,
		`cat ~/Lavoro/a`: true, `gc $env:USERPROFILE\Lavoro\a`: true, `dir "%USERPROFILE%\Lavoro"`: true, `ls $HOME/lavoro`: true,
		`node -e "read('C:\\Users\\Mario\\Lavoro\\a')"`: true,
		`cat ~/Lavoro2/a`: false, `git push origin lavoro`: false, `ls /c/Users/Mario`: false,
	} {
		if cita(s, v, home) != atteso {
			t.Errorf("%s: atteso %v", s, atteso)
		}
	}
}

func TestFiltro(t *testing.T) {
	a := finto(t)
	uno, due := crea(t, a, "uno", "~/a"), crea(t, a, "due", "~/b")
	t.Setenv(varProfilo, uno.ID)
	prova := func(s string) error { return a.filtro(strings.NewReader(strings.ReplaceAll(s, `\`, `\\`))) }
	if prova(`{"cwd":"`+uno.Cartelle[0]+`","tool_input":{"file_path":"../b/f"}}`) == nil || prova(`{"tool_input":{"command":"cat `+due.Cartelle[0]+`/f"}}`) == nil {
		t.Error("accesso non fermato")
	}
	if err := prova(`{"cwd":"` + uno.Cartelle[0] + `","tool_input":{"file_path":"f","content":"` + due.Cartelle[0] + `"}}`); err != nil {
		t.Error(err)
	}
}

func TestServer(t *testing.T) {
	s := nuovoServer(finto(t), "127.0.0.1:1")
	chiedi := func(host, codice, metodo, via, corpo string) int {
		q := httptest.NewRequest(metodo, "http://"+host+via, strings.NewReader(corpo))
		q.Header.Set("X-Codice", codice)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, q)
		return w.Code
	}
	if chiedi("127.0.0.1:1", "", "GET", "/api/profili", "") != 403 || chiedi("cattivo.it", s.codice, "GET", "/api/profili", "") != 403 ||
		chiedi("127.0.0.1:1", "", "POST", "/api/salva?t="+s.token, "{}") != 403 || chiedi("127.0.0.1:1", "", "GET", "/vivo?c="+s.token, "") != 403 ||
		// Il token dell'indirizzo, che gli altri utenti possono leggere, da solo non apre niente.
		chiedi("127.0.0.1:1", s.token, "GET", "/api/profili", "") != 403 {
		t.Error("accesso non autorizzato accettato")
	}
	// Lo scambio riesce una volta sola: chi arriva secondo resta fuori.
	entra := func(host, t string) (int, string) {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("POST", "http://"+host+"/api/entra", strings.NewReader(`{"t":"`+t+`"}`)))
		return w.Code, w.Body.String()
	}
	if c, _ := entra("127.0.0.1:1", "sbagliato"); c != 403 {
		t.Error("token sbagliato accettato")
	}
	if c, _ := entra("cattivo.it", s.token); c != 403 {
		t.Error("scambio da un altro indirizzo accettato")
	}
	if c, b := entra("127.0.0.1:1", s.token); c != 200 || !strings.Contains(b, s.codice) {
		t.Error("scambio rifiutato", c, b)
	}
	if c, b := entra("127.0.0.1:1", s.token); c != 403 || strings.Contains(b, s.codice) {
		t.Error("token accettato due volte")
	}
	if c := chiedi("127.0.0.1:1", s.codice, "POST", "/api/salva", `{"nome":"uno","email":"a@b.it","cartelle":["~/x"]}`); c != http.StatusOK {
		t.Error(c)
	}
	var visto []string
	s.apri = func(a ...string) error { visto = a; return nil }
	chiedi("127.0.0.1:1", s.codice, "POST", "/api/apri", `{"id":"uno","indice":0}`)
	if strings.Join(visto, " ") != "apri --indice 0 uno" {
		t.Error(visto)
	}
	if chiedi("127.0.0.1:1", s.codice, "POST", "/api/apri", `{"id":"; rm","indice":0}`) != 400 {
		t.Error("profilo inesistente accettato")
	}
	// Il profilo si può indicare anche con il nome, ma al terminale arriva sempre l'ID.
	chiedi("127.0.0.1:1", s.codice, "POST", "/api/salva", `{"nome":"Due & tre","email":"c@d.it","cartelle":["~/y"]}`)
	chiedi("127.0.0.1:1", s.codice, "POST", "/api/login", `{"id":"Due & tre"}`)
	if strings.Join(visto, " ") != "login due-tre" {
		t.Error(visto)
	}
	visto = nil
	if chiedi("127.0.0.1:1", s.codice, "POST", "/api/apri", `{"id":"uno","indice":5}`) != 400 || visto != nil {
		t.Error("cartella inesistente accettata")
	}
	if c := chiedi("127.0.0.1:1", s.codice, "POST", "/api/aspetto", `{"aspetto":"scuro"}`); c != http.StatusOK {
		t.Error(c)
	}
	if chiedi("127.0.0.1:1", s.codice, "POST", "/api/aspetto", `{"aspetto":"\"><script>"}`) != 400 {
		t.Error("aspetto non valido accettato")
	}
	w := httptest.NewRecorder()
	defer lingua.Store("it")
	t.Setenv("ACCOUNTFENCE_LANG", "")
	q := httptest.NewRequest("GET", "http://127.0.0.1:1/", nil)
	q.Header.Set("Accept-Language", "it-IT,it;q=0.9")
	s.ServeHTTP(w, q)
	if r, _ := s.a.carica(); len(r.Profili) != 2 || !strings.Contains(w.Body.String(), `<html lang="it" data-aspetto="scuro" data-scelta="">`) {
		t.Error("aspetto non ricordato")
	}
	chiedi("127.0.0.1:1", s.codice, "POST", "/api/aspetto", `{"lingua":"en"}`)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, q)
	if !strings.Contains(w.Body.String(), `<html lang="en" data-aspetto="scuro" data-scelta="en">`) {
		t.Error("lingua non ricordata")
	}
}

func TestProfiloMac(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("percorsi di macOS")
	}
	a := Ambiente{"/Users/x", "/Users/x/.config/pc", "/Users/x/.local/share/pc/profili"}
	uno := Profilo{ID: "uno", Cartelle: []string{"/Users/x/a"}}
	s := a.profiloMac(Registro{Profili: []Profilo{uno, {ID: "due", Cartelle: []string{`/Users/x/b "c"`}}}}, uno)
	nega, permette := strings.Index(s, `(subpath "`+a.Dati+`")`), strings.Index(s, `(subpath "`+a.Dati+`/uno")`)
	if !strings.Contains(s, `(subpath "/Users/x/b \"c\"")`) || strings.Contains(s, `"/Users/x/a"`) || nega < 0 || permette < nega {
		t.Error(s)
	}
}

func TestNomeVero(t *testing.T) {
	a := finto(t)
	os.Mkdir(filepath.Join(a.Home, "Università"), 0o755)
	giusto := filepath.Join(a.Home, "Università")
	for _, n := range []string{"Università", "UNIVERSITÀ", "università"} {
		p := filepath.Join(a.Home, n)
		if esiste(p) && nomeVero(p) != nomeVero(giusto) {
			t.Errorf("%s -> %s", n, nomeVero(p))
		}
	}
}

func TestImpostaTutti(t *testing.T) {
	a := finto(t)
	crea(t, a, "vecchio", "~/v")
	n := func(nome, email, c string) Profilo { return Profilo{Nome: nome, Email: email, Cartelle: []string{c}} }
	for _, c := range []struct {
		nuovi  []Profilo
		indice int
	}{
		{nil, 0},
		{[]Profilo{n("a", "a@b.it", "~/a"), n("b", "sbagliata", "~/b")}, 1},
		{[]Profilo{n("a", "a@b.it", "~/a"), n("A", "c@b.it", "~/b")}, 1},
		{[]Profilo{n("a", "a@b.it", "~/a"), n("b", "A@B.it", "~/b")}, 1},
		{[]Profilo{n("a", "a@b.it", "~/a"), n("b", "c@b.it", "~/a/b")}, 1},
		// L'email di un profilo che c'era già.
		{[]Profilo{n("a", "Vecchio@esempio.it", "~/a")}, 0},
	} {
		i, err := a.impostaTutti(c.nuovi)
		if r, _ := a.carica(); err == nil || i != c.indice || len(r.Profili) != 1 {
			t.Error(c.nuovi, i, err, len(r.Profili))
		}
	}
	if _, err := a.impostaTutti([]Profilo{n("a", "a@b.it", "~/a"), n("b", "c@b.it", "~/b"), n("c", "d@b.it", "~/c")}); err != nil {
		t.Error(err)
	}
	r, _ := a.carica()
	if len(r.Profili) != 4 || r.Profili[1].ID != "a" {
		t.Error(r)
	}
	// Modificare un profilo senza cambiargli l'email resta possibile.
	if _, err := a.imposta(r.Profili[1]); err != nil {
		t.Error(err)
	}
}

// Chi tiene ~/.claude fra i dotfile ha un link: l'altro account non deve leggerlo da nessuno dei
// due percorsi.
func TestSandboxConLink(t *testing.T) {
	if runtime.GOOS == "windows" || provaSandbox() != nil {
		t.Skip("sandbox non disponibile")
	}
	a := finto(t)
	vera := filepath.Join(a.Home, "dotfiles", "claude")
	scrivi(t, filepath.Join(vera, "segreto"), "S")
	scrivi(t, filepath.Join(a.Home, "dotfiles", "claude.json"), "S")
	if os.Symlink(vera, filepath.Join(a.Home, ".claude")) != nil || os.Symlink(filepath.Join(a.Home, "dotfiles", "claude.json"), filepath.Join(a.Home, ".claude.json")) != nil {
		t.Skip("link non disponibili")
	}
	uno := crea(t, a, "uno", "~/a")
	r, _ := a.carica()
	for _, f := range []string{"/.claude/segreto", "/dotfiles/claude/segreto", "/.claude.json", "/dotfiles/claude.json"} {
		c, err := a.comando(r, uno, []string{"cat", a.Home + f})
		if err != nil {
			t.Fatal(err)
		}
		if out, _ := c.Output(); len(out) > 0 {
			t.Errorf("legge %s", f)
		}
	}
	c, _ := a.comando(r, uno, []string{"sh", "-c", "echo ok > " + uno.Cartelle[0] + "/mio"})
	if out, err := c.CombinedOutput(); err != nil || !esiste(uno.Cartelle[0]+"/mio") {
		t.Errorf("la sandbox non parte: %s", out)
	}
}

func TestNomeEdEmail(t *testing.T) {
	a := finto(t)
	// 40 caratteri accentati sono più di 40 byte: contano i caratteri, come nella pagina.
	if _, err := a.imposta(Profilo{Nome: strings.Repeat("à", 40), Email: "a@b.it", Cartelle: []string{"~/a"}}); err != nil {
		t.Error(err)
	}
	for _, p := range []Profilo{
		{Nome: strings.Repeat("a", 41), Email: "a@b.it"},
		{Nome: "con\acampanello", Email: "a@b.it"},
		{Nome: "csi\u009b31m", Email: "a@b.it"},
		{Nome: "ok", Email: "a\x1b[31m@b.it"},
	} {
		p.Cartelle = []string{"~/b"}
		if _, err := a.imposta(p); err == nil {
			t.Errorf("accettato %q %q", p.Nome, p.Email)
		}
	}
}

func TestScriviFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "settings.json")
	scrivi(t, f, "vecchio")
	if runtime.GOOS != "windows" {
		if err := os.Chmod(f, 0o640); err != nil {
			t.Fatal(err)
		}
	}
	if err := scriviFile(f, []byte("nuovo"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f)
	i, _ := os.Stat(f)
	if string(b) != "nuovo" || runtime.GOOS != "windows" && i.Mode().Perm() != 0o640 {
		t.Errorf("%q %v", b, i.Mode())
	}
	if voci, _ := os.ReadDir(filepath.Dir(f)); len(voci) != 1 {
		t.Error("file temporaneo rimasto")
	}
}

// Finestra e riga di comando possono cambiare il registro insieme: nessuna modifica va persa.
func TestModificheInsieme(t *testing.T) {
	a := finto(t)
	var attesa sync.WaitGroup
	for i := range 12 {
		attesa.Add(1)
		go func() {
			defer attesa.Done()
			n := fmt.Sprintf("p%d", i)
			if _, err := a.imposta(Profilo{Nome: n, Email: n + "@b.it", Cartelle: []string{"~/" + n}}); err != nil {
				t.Error(err)
			}
		}()
	}
	attesa.Wait()
	if r, err := a.carica(); err != nil || len(r.Profili) != 12 {
		t.Errorf("%d profili invece di 12: %v", len(r.Profili), err)
	}
	// Chi trova il registro occupato troppo a lungo rinuncia, senza scrivere.
	blocco, err := os.OpenFile(filepath.Join(a.Conf, "profili.lock"), os.O_RDWR, 0)
	if err != nil || !bloccaFile(blocco) {
		t.Fatal("blocco non preso", err)
	}
	defer func(d time.Duration) { attesaBlocco = d }(attesaBlocco)
	attesaBlocco = 100 * time.Millisecond
	if a.togli("p0") == nil {
		t.Error("modifica riuscita con il registro occupato")
	}
	blocco.Close()
	if err := a.togli("p0"); err != nil {
		t.Error(err)
	}
}
