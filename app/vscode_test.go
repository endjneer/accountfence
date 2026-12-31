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

func TestSetKey(t *testing.T) {
	for _, c := range []struct{ before, put, remove string }{
		{"", "{\n    \"k\": \"v\"\n}\n", ""},
		{"{}", "{\n    \"k\": \"v\"\n}", "{}"},
		{"{\n  \"a\": 1\n}", "{\n    \"k\": \"v\",\n  \"a\": 1\n}", "{\n  \"a\": 1\n}"},
		{"// {x}\n{ \"a\": { \"k\": 1 }, /* } */ \"b\": [1, \"]\"], }", "// {x}\n{\n    \"k\": \"v\", \"a\": { \"k\": 1 }, /* } */ \"b\": [1, \"]\"], }", "// {x}\n{ \"a\": { \"k\": 1 }, /* } */ \"b\": [1, \"]\"], }"},
		{"{\"a\": true, \"k\": \"vecchio\" }", "{\"a\": true, \"k\": \"v\" }", "{\"a\": true  }"},
		{"{\"k\": null, \"z\": 2}", "{\"k\": \"v\", \"z\": 2}", "{\"z\": 2}"},
	} {
		if x, err := setKey(c.before, "k", "v"); err != nil || x != c.put {
			t.Errorf("put %q:\n%q\n%q %v", c.before, x, c.put, err)
		} else if y, _ := setKey(x, "k", "v"); y != x {
			t.Errorf("not repeatable: %q", y)
		}
		if x, err := setKey(c.before, "k", ""); err != nil || x != c.remove {
			t.Errorf("remove %q:\n%q\n%q %v", c.before, x, c.remove, err)
		}
	}
	// After an unclosed comment the added object would end up commented out.
	for _, s := range []string{"[1]", "{", "{\"a\" 1}", "{\"a\": \"b}", "{\"a\": 1 \"b\": 2}", "{\"a\":}", "/* aperto", "// senza a capo", `{"a":1,"k":"v",`, `{"k":"v"} x`} {
		if x, err := setKey(s, "k", "v"); err == nil {
			t.Errorf("accepted %q -> %q", s, x)
		}
	}
}

func TestSettingsMerged(t *testing.T) {
	a := fakeEnv(t)
	p := create(t, a, "uno", "~/x")
	r, _ := a.load()
	rest, v := extractSettings([]string{"--model", "m", "--settings", `{"model":"z","hooks":{"UserPromptSubmit":[{"hooks":[]}]}}`, "--", "--settings"})
	if strings.Join(rest, " ") != "--model m -- --settings" {
		t.Error(rest)
	}
	f, err := a.settings(r, p, v)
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
	if _, err := a.settings(r, p, "{rotto"); err == nil {
		t.Error("broken settings accepted")
	}
	// The files of a single launch do not stay forever; the registry and the fixed files are left alone.
	stale, fixed := filepath.Join(a.Conf, "claude-uno-0123456789ab.json"), filepath.Join(a.Conf, "claude-uno.json")
	write(t, stale, "{}")
	write(t, fixed, "{}")
	old := time.Now().Add(-40 * 24 * time.Hour)
	for _, x := range []string{stale, fixed, a.registryPath()} {
		if err := os.Chtimes(x, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.settings(r, p, v); err != nil {
		t.Fatal(err)
	}
	if exists(stale) || !exists(fixed) || !exists(a.registryPath()) || !exists(f) {
		t.Error("wrong cleanup")
	}
}

func TestVSCodeWithoutProfile(t *testing.T) {
	a := fakeEnv(t)
	create(t, a, "uno", "~/x")
	other := filepath.Join(a.Home, "altra")
	os.Mkdir(other, 0o755)
	here, _ := os.Getwd()
	defer os.Chdir(here)
	os.Chdir(other)
	if _, err := a.fromVSCode([]string{"/bin/true"}); err == nil {
		t.Error("folder without a profile accepted")
	}
}

func TestHistoryLinked(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	a := fakeEnv(t)
	p := create(t, a, "uno", "~/x")
	dir := p.Folders[0]
	link := filepath.Join(a.Home, ".claude", "projects", reSlug.ReplaceAllString(dir, "-"))
	a.linkHistory(p, dir)
	write(t, filepath.Join(a.configDir(p), "projects", filepath.Base(link), "s.jsonl"), "S")
	if !exists(filepath.Join(link, "s.jsonl")) {
		t.Error("history not visible")
	}
	a.remove(p.ID)
	q := create(t, a, "due", "~/x")
	a.linkHistory(q, dir)
	if v, _ := os.Readlink(link); !inside(v, a.configDir(q)) {
		t.Error("link to the old profile: " + v)
	}
	other := filepath.Join(filepath.Dir(link), reSlug.ReplaceAllString(dir+"/y", "-"))
	os.MkdirAll(other, 0o755)
	a.linkHistory(q, dir+"/y")
	if _, err := os.Readlink(other); err == nil {
		t.Error("replaced an existing history")
	}
}

func TestService(t *testing.T) {
	if !isService([]string{"--setting-sources", "user", "workspace-trust"}) || !isService([]string{"auth", "status"}) ||
		isService([]string{"--model", "workspace-trust"}) || isService(nil) {
		t.Error()
	}
}
