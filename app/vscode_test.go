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

// Connecting and disconnecting gives back the same file, and the copy is the file as it was before.
func TestSettingsKept(t *testing.T) {
	a := fakeEnv(t)
	t.Setenv("APPDATA", filepath.Join(a.Home, "AppData"))
	f := map[string]string{"windows": "AppData/Code/User", "darwin": "Library/Application Support/Code/User"}[runtime.GOOS]
	if f == "" {
		f = ".config/Code/User"
	}
	f = filepath.Join(a.Home, filepath.FromSlash(f), "settings.json")
	for _, before := range []string{"{\n  \"a\": 1\n}\n", "{\r\n\t// mine\r\n\t\"b\": 2\r\n}\r\n", `{"c":3}`} {
		write(t, f, before)
		for _, program := range []string{"/x/", "/moved/"} {
			if changed, err := connectEditor(f, program+vscodeName); err != nil || !changed {
				t.Fatal(changed, err)
			}
		}
		if _, err := a.vscode(false); err != nil {
			t.Fatal(err)
		}
		now, _ := os.ReadFile(f)
		if b, _ := os.ReadFile(f + ".bak-accountfence"); string(b) != before || string(now) != before {
			t.Errorf("before %q\nafter %q\ncopy %q", before, now, b)
		}
	}
	// Connected by a version that kept no copy: the one made now is better than none.
	os.Remove(f + ".bak-accountfence")
	before := `{"` + vscodeKey + `": "/x/` + vscodeName + `", "a": 1}`
	write(t, f, before)
	if _, err := a.vscode(false); err != nil {
		t.Fatal(err)
	}
	now, _ := os.ReadFile(f)
	if b, _ := os.ReadFile(f + ".bak-accountfence"); string(b) != before || strings.Contains(string(now), vscodeKey) || !strings.Contains(string(now), `"a": 1`) {
		t.Errorf("%s\n%s", now, b)
	}
}

// One settings.json with errors must not leave the other editors tied to a program that is about to be
// deleted, and the wrapper of someone else is not ours to remove. The profiles of VS Code count too.
func TestDisconnect(t *testing.T) {
	a := fakeEnv(t)
	t.Setenv("APPDATA", filepath.Join(a.Home, "AppData"))
	if _, err := a.vscode(false); err != nil {
		t.Error("no editor, nothing to disconnect:", err)
	}
	if _, err := a.vscode(true); err == nil {
		t.Error("connected to nothing")
	}
	base := filepath.Join(a.Home, map[string]string{"windows": "AppData", "darwin": "Library/Application Support", "linux": ".config"}[runtime.GOOS])
	ours, others := `{"`+vscodeKey+`": "/x/`+vscodeName+`"}`, `{"`+vscodeKey+`": "/corp/wrapper"}`
	left := map[string]bool{"Code/User": true, "Cursor/User": false, "Cursor/User/profiles/5a1f": false, "Code - Insiders/User": true}
	for d, text := range map[string]string{"Code/User": ours + ",,", "Cursor/User": ours, "Cursor/User/profiles/5a1f": ours, "Code - Insiders/User": others} {
		write(t, filepath.Join(base, d, "settings.json"), text)
	}
	if _, err := a.vscode(false); err == nil {
		t.Error("the file with errors goes unnoticed")
	}
	for d, expected := range left {
		if b, _ := os.ReadFile(filepath.Join(base, d, "settings.json")); strings.Contains(string(b), vscodeKey) != expected {
			t.Errorf("%s: %s", d, b)
		}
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
	// With the account goes the link, or the conversations of ~/.claude would end up in there.
	a.remove(p.ID)
	if _, err := os.Lstat(link); err == nil || !exists(filepath.Join(a.configDir(p), "projects", filepath.Base(link), "s.jsonl")) {
		t.Error("the link stays, or the conversations do not")
	}
	os.Symlink(filepath.Join(a.configDir(p), "projects", filepath.Base(link)), link) // left by an older version
	q := create(t, a, "due", "~/x")
	a.linkHistory(q, dir)
	if v, _ := os.Readlink(link); !inside(v, a.configDir(q)) {
		t.Error("link to the old profile: " + v)
	}
	// Disconnected, VS Code opens this folder with ~/.claude.
	if a.vscode(false); exists(link) {
		t.Error("the link stays, and the conversations of ~/.claude would end up in there")
	}
	a.linkHistory(q, dir)
	if a.linkHistory(Profile{Default: true}, dir); exists(link) {
		t.Error("the account of ~/.claude would write its conversations in another one")
	}
	other := filepath.Join(filepath.Dir(link), reSlug.ReplaceAllString(dir+"/y", "-"))
	os.MkdirAll(other, 0o755)
	a.linkHistory(q, dir+"/y")
	if _, err := os.Readlink(other); err == nil {
		t.Error("replaced an existing history")
	}
}

func TestService(t *testing.T) {
	for args, expected := range map[string]bool{"--setting-sources user workspace-trust": true, "auth status": true, "daemon stop": true, "plugin list": true, "mcp": true,
		"--model workspace-trust": false, "": false, "-p mcp": false, "plugin eval x": false, "remote-control": false} {
		if isService(strings.Fields(args)) != expected {
			t.Error(args)
		}
	}
}
