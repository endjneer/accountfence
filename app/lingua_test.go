package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Ogni testo mostrato deve avere la traduzione, con le stesse parti variabili.
func TestTraduzioni(t *testing.T) {
	verbi := regexp.MustCompile(`%[a-z]|\{0\}`)
	uguali := func(a, b string) bool {
		return strings.Join(verbi.FindAllString(a, -1), "") == strings.Join(verbi.FindAllString(b, -1), "")
	}
	usati := map[string]bool{}
	file, _ := filepath.Glob("*.go")
	for _, f := range file {
		b, _ := os.ReadFile(f)
		for _, m := range regexp.MustCompile(`\b(?:tr|errf)\(("(?:[^"\\]|\\.)*")`).FindAllSubmatch(b, -1) {
			k, err := strconv.Unquote(string(m[1]))
			if err != nil {
				t.Fatal(err)
			}
			usati[k] = true
			if inglese[k] == "" {
				t.Errorf("%s: manca la traduzione di %q", f, k)
			}
		}
	}
	for k, v := range inglese {
		if !usati[k] || !uguali(k, v) {
			t.Errorf("traduzione inutile o con parti diverse: %q", k)
		}
	}
	voci := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^  ("(?:[^"\\]|\\.)*"): (".*"),?$`).FindAllStringSubmatch(pagina, -1) {
		k, _ := strconv.Unquote(m[1])
		v, _ := strconv.Unquote(m[2])
		voci[k] = v
		if v == "" || !uguali(k, v) {
			t.Errorf("pagina: %q", k)
		}
	}
	for _, m := range regexp.MustCompile(`\bT\(("(?:[^"\\]|\\.)*")`).FindAllStringSubmatch(pagina, -1) {
		if k, _ := strconv.Unquote(m[1]); voci[k] == "" {
			t.Errorf("pagina: manca la traduzione di %q", k)
		}
	}
	if len(voci) < 60 {
		t.Error("traduzioni della pagina non lette")
	}
}

func TestLingua(t *testing.T) {
	defer lingua.Store("it")
	a := finto(t)
	for _, v := range []string{"ACCOUNTFENCE_LANG", "LC_ALL", "LC_MESSAGES"} {
		t.Setenv(v, "")
	}
	for _, c := range [][3]string{{"it_IT.UTF-8", "", "it"}, {"C.UTF-8", "", "en"}, {"it_IT.UTF-8", "en", "en"}, {"de_DE", "it", "it"}} {
		t.Setenv("LANG", c[0])
		if err := a.salva(Registro{Lingua: c[1]}); err != nil {
			t.Fatal(err)
		}
		if a.scegliLingua(); lingua.Load() != c[2] {
			t.Error(c, lingua.Load())
		}
	}
	lingua.Store("en")
	if s := errf("profilo %q inesistente", "x").Error(); s != `there is no profile "x"` {
		t.Error(s)
	}
}
