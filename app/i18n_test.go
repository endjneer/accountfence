package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Every text shown must have a translation, with the same variable parts.
func TestTranslations(t *testing.T) {
	verbs := regexp.MustCompile(`%[a-z]|\{0\}`)
	equal := func(a, b string) bool {
		return strings.Join(verbs.FindAllString(a, -1), "") == strings.Join(verbs.FindAllString(b, -1), "")
	}
	usedKeys := map[string]bool{}
	file, _ := filepath.Glob("*.go")
	for _, f := range file {
		b, _ := os.ReadFile(f)
		for _, m := range regexp.MustCompile(`\b(?:tr|errf)\(("(?:[^"\\]|\\.)*")`).FindAllSubmatch(b, -1) {
			k, err := strconv.Unquote(string(m[1]))
			if err != nil {
				t.Fatal(err)
			}
			usedKeys[k] = true
			if italian[k] == "" {
				t.Errorf("%s: missing translation of %q", f, k)
			}
		}
	}
	for k, v := range italian {
		if !usedKeys[k] || !equal(k, v) {
			t.Errorf("translation unused or with different parts: %q", k)
		}
	}
	entries := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^  ("(?:[^"\\]|\\.)*"): (".*"),?$`).FindAllStringSubmatch(page, -1) {
		k, _ := strconv.Unquote(m[1])
		v, _ := strconv.Unquote(m[2])
		entries[k] = v
		if v == "" || !equal(k, v) {
			t.Errorf("page: %q", k)
		}
	}
	for _, m := range regexp.MustCompile(`\bT\(("(?:[^"\\]|\\.)*")`).FindAllStringSubmatch(page, -1) {
		if k, _ := strconv.Unquote(m[1]); entries[k] == "" {
			t.Errorf("page: missing translation of %q", k)
		}
	}
	if len(entries) < 60 {
		t.Error("page translations not read")
	}
}

func TestLanguage(t *testing.T) {
	defer language.Store("en")
	a := fakeEnv(t)
	for _, v := range []string{"ACCOUNTFENCE_LANG", "LC_ALL", "LC_MESSAGES"} {
		t.Setenv(v, "")
	}
	for _, c := range [][3]string{{"it_IT.UTF-8", "", "it"}, {"C.UTF-8", "", "en"}, {"it_IT.UTF-8", "en", "en"}, {"de_DE", "it", "it"}} {
		t.Setenv("LANG", c[0])
		if err := a.save(Registry{Language: c[1]}); err != nil {
			t.Fatal(err)
		}
		if a.chooseLanguage(); language.Load() != c[2] {
			t.Error(c, language.Load())
		}
	}
	language.Store("en")
	if s := errf("there is no profile %q", "x").Error(); s != `there is no profile "x"` {
		t.Error(s)
	}
}
