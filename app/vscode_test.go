package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestImpostaChiave(t *testing.T) {
	for _, c := range []struct{ prima, metti, togli string }{
		{"", "{\n    \"k\": \"v\"\n}\n", ""},
		{"{}", "{\n    \"k\": \"v\"\n}", "{}"},
		{"{\n  \"a\": 1\n}", "{\n    \"k\": \"v\",\n  \"a\": 1\n}", "{\n  \"a\": 1\n}"},
		{"// {x}\n{ \"a\": { \"k\": 1 }, /* } */ \"b\": [1, \"]\"], }", "// {x}\n{\n    \"k\": \"v\", \"a\": { \"k\": 1 }, /* } */ \"b\": [1, \"]\"], }", "// {x}\n{ \"a\": { \"k\": 1 }, /* } */ \"b\": [1, \"]\"], }"},
		{"{\"a\": true, \"k\": \"vecchio\" }", "{\"a\": true, \"k\": \"v\" }", "{\"a\": true  }"},
		{"{\"k\": null, \"z\": 2}", "{\"k\": \"v\", \"z\": 2}", "{\"z\": 2}"},
	} {
		if x, err := impostaChiave(c.prima, "k", "v"); err != nil || x != c.metti {
			t.Errorf("metti %q:\n%q\n%q %v", c.prima, x, c.metti, err)
		} else if y, _ := impostaChiave(x, "k", "v"); y != x {
			t.Errorf("non ripetibile: %q", y)
		}
		if x, err := impostaChiave(c.prima, "k", ""); err != nil || x != c.togli {
			t.Errorf("togli %q:\n%q\n%q %v", c.prima, x, c.togli, err)
		}
	}
	// Dopo un commento non chiuso l'oggetto aggiunto finirebbe commentato.
	for _, s := range []string{"[1]", "{", "{\"a\" 1}", "{\"a\": \"b}", "{\"a\": 1 \"b\": 2}", "{\"a\":}", "/* aperto", "// senza a capo"} {
		if x, err := impostaChiave(s, "k", "v"); err == nil {
			t.Errorf("accettato %q -> %q", s, x)
		}
	}
}

func TestSettingsUniti(t *testing.T) {
	a := finto(t)
	p := crea(t, a, "uno", "~/x")
	r, _ := a.carica()
	resto, v := estraiSettings([]string{"--model", "m", "--settings", `{"model":"z","hooks":{"UserPromptSubmit":[{"hooks":[]}]}}`, "--", "--settings"})
	if strings.Join(resto, " ") != "--model m -- --settings" {
		t.Error(resto)
	}
	f, err := a.impostazioni(r, p, v)
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Model string
		Hooks map[string][]any
	}
	b, _ := os.ReadFile(f)
	json.Unmarshal(b, &s)
	if s.Model != "z" || len(s.Hooks["UserPromptSubmit"]) != 2 || len(s.Hooks["SessionStart"]) != 1 {
		t.Error(string(b))
	}
	if _, err := a.impostazioni(r, p, "{rotto"); err == nil {
		t.Error("impostazioni rotte accettate")
	}
	// I file di un singolo avvio non restano per sempre; registro e file fissi non si toccano.
	vecchio, fisso := filepath.Join(a.Conf, "claude-uno-0123456789ab.json"), filepath.Join(a.Conf, "claude-uno.json")
	scrivi(t, vecchio, "{}")
	scrivi(t, fisso, "{}")
	un := time.Now().Add(-40 * 24 * time.Hour)
	for _, x := range []string{vecchio, fisso, a.registro()} {
		if err := os.Chtimes(x, un, un); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.impostazioni(r, p, v); err != nil {
		t.Fatal(err)
	}
	if esiste(vecchio) || !esiste(fisso) || !esiste(a.registro()) || !esiste(f) {
		t.Error("pulizia sbagliata")
	}
}

func TestVSCodeSenzaProfilo(t *testing.T) {
	a := finto(t)
	crea(t, a, "uno", "~/x")
	altra := filepath.Join(a.Home, "altra")
	os.Mkdir(altra, 0o755)
	qui, _ := os.Getwd()
	defer os.Chdir(qui)
	os.Chdir(altra)
	if _, err := a.daVSCode([]string{"/bin/true"}); err == nil {
		t.Error("cartella senza profilo accettata")
	}
}

func TestCronologiaCollegata(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	a := finto(t)
	p := crea(t, a, "uno", "~/x")
	dir := p.Cartelle[0]
	link := filepath.Join(a.Home, ".claude", "projects", reSlug.ReplaceAllString(dir, "-"))
	a.collegaCronologia(p, dir)
	scrivi(t, filepath.Join(a.configDir(p), "projects", filepath.Base(link), "s.jsonl"), "S")
	if !esiste(filepath.Join(link, "s.jsonl")) {
		t.Error("cronologia non visibile")
	}
	a.togli(p.ID)
	q := crea(t, a, "due", "~/x")
	a.collegaCronologia(q, dir)
	if v, _ := os.Readlink(link); !dentro(v, a.configDir(q)) {
		t.Error("collegamento al profilo vecchio: " + v)
	}
	altra := filepath.Join(filepath.Dir(link), reSlug.ReplaceAllString(dir+"/y", "-"))
	os.MkdirAll(altra, 0o755)
	a.collegaCronologia(q, dir+"/y")
	if _, err := os.Readlink(altra); err == nil {
		t.Error("ha sostituito una cronologia esistente")
	}
}

func TestServizio(t *testing.T) {
	if !diServizio([]string{"--setting-sources", "user", "workspace-trust"}) || !diServizio([]string{"auth", "status"}) ||
		diServizio([]string{"--model", "workspace-trust"}) || diServizio(nil) {
		t.Error()
	}
}
