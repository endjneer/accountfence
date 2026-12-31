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

func fakeEnv(t *testing.T) Environment {
	h, _ := filepath.EvalSymlinks(t.TempDir())
	return Environment{h, filepath.Join(h, ".config", "accountfence"), filepath.Join(h, ".local", "share", "accountfence", "profili")}
}

func create(t *testing.T, a Environment, name, folder string) Profile {
	t.Helper()
	p, err := a.setProfile(Profile{Name: name, Email: strings.ReplaceAll(name, " ", "") + "@esempio.it", Folders: []string{folder}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func write(t *testing.T, f, text string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(f), 0o755)
	if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFoldersRefused(t *testing.T) {
	a := fakeEnv(t)
	create(t, a, "uno", "~/lavoro")
	os.Symlink(filepath.Join(a.Home, "lavoro"), filepath.Join(a.Home, "link"))
	for _, c := range []string{"~", "/", "relativa", "~/lavoro", "~/lavoro/sub", "~/link", "~/.claude", "~/.config", "~/.local/x"} {
		if _, err := a.setProfile(Profile{Name: "due", Email: "due@esempio.it", Folders: []string{c}}); err == nil {
			t.Errorf("%s should have been refused", c)
		}
	}
	create(t, a, "due", "~/lavoro2") // same prefix, different folder
}

func TestIDNotReused(t *testing.T) {
	a := fakeEnv(t)
	p := create(t, a, "Uno Due", "~/x")
	if err := a.remove(p.ID); err != nil {
		t.Fatal(err)
	}
	if q := create(t, a, "Uno Due", "~/x"); q.ID == p.ID {
		t.Error("a new profile would inherit the login and history of the removed one")
	}
}

func TestEnviron(t *testing.T) {
	a := fakeEnv(t)
	p := create(t, a, "uno", "~/x")
	e := strings.Join(a.environ(p, []string{"PATH=/bin", "ANTHROPIC_API_KEY=k", "CLAUDE_CONFIG_DIR=/altro"}), "\n")
	if strings.Contains(e, "API_KEY") || strings.Contains(e, "/altro") || !strings.Contains(e, "PATH=/bin") || !strings.Contains(e, "CLAUDE_CONFIG_DIR="+a.configDir(p)) {
		t.Error(e)
	}
}

func TestSandbox(t *testing.T) {
	if runtime.GOOS == "windows" || checkSandbox() != nil {
		t.Skip("sandbox not available")
	}
	a := fakeEnv(t)
	write(t, filepath.Join(a.Home, ".claude", "segreto"), "S")
	write(t, filepath.Join(a.Home, ".claude.json"), "S")
	one, two := create(t, a, "uno", "~/a"), create(t, a, "due", "~/b")
	write(t, filepath.Join(two.Folders[0], "f"), "S")
	write(t, filepath.Join(a.configDir(two), "f"), "S")
	r, _ := a.load()
	sh := func(s string) string {
		c, err := a.command(r, one, []string{"sh", "-c", s})
		if err != nil {
			t.Fatal(err)
		}
		out, _ := c.Output()
		return string(out)
	}
	for _, f := range []string{two.Folders[0] + "/f", a.configDir(two) + "/f", a.Home + "/.claude/segreto", a.Home + "/.claude.json"} {
		if sh("cat '"+f+"'") != "" {
			t.Errorf("reads %s", f)
		}
	}
	sh("echo x > " + two.Folders[0] + "/nuovo; echo x > " + a.registryPath() + "; echo x > " + one.Folders[0] + "/mio; echo x > " + a.configDir(one) + "/mio")
	if exists(two.Folders[0]+"/nuovo") || !exists(one.Folders[0]+"/mio") || !exists(a.configDir(one)+"/mio") {
		t.Error("wrong writes")
	}
	if _, err := a.load(); err != nil {
		t.Error("Claude changed the registry")
	}
}

func TestGuard(t *testing.T) {
	a := fakeEnv(t)
	one, two := create(t, a, "uno", "~/a"), create(t, a, "due", "~/b")
	t.Setenv(profileVar, one.ID)
	write(t, a.accountFile(one), `{"oauthAccount":{"emailAddress":"UNO@esempio.it"}}`)
	if err := a.guard(true); err != nil {
		t.Error(err)
	}
	write(t, two.Folders[0]+"/f", "S")
	if a.guard(true) == nil {
		t.Error("session without isolation accepted")
	}
	write(t, a.accountFile(one), `{"oauthAccount":{"emailAddress":"altro@esempio.it"}}`)
	if a.guard(false) == nil {
		t.Error("wrong account accepted")
	}
	t.Setenv(profileVar, "")
	if a.guard(false) == nil {
		t.Error("session without a profile accepted")
	}
}

func TestMentions(t *testing.T) {
	const home, v = `C:\Users\Mario`, `C:\Users\Mario\Lavoro`
	for s, expected := range map[string]bool{
		`type C:\Users\mario\lavoro\a.txt`: true, `cat /c/Users/Mario/Lavoro/a`: true, `cat "/mnt/c/users/mario/lavoro"`: true,
		`cat ~/Lavoro/a`: true, `gc $env:USERPROFILE\Lavoro\a`: true, `dir "%USERPROFILE%\Lavoro"`: true, `ls $HOME/lavoro`: true,
		`node -e "read('C:\\Users\\Mario\\Lavoro\\a')"`: true,
		`cat ~/Lavoro2/a`: false, `git push origin lavoro`: false, `ls /c/Users/Mario`: false,
	} {
		if mentions(s, v, home) != expected {
			t.Errorf("%s: expected %v", s, expected)
		}
	}
}

func TestFilter(t *testing.T) {
	a := fakeEnv(t)
	one, two := create(t, a, "uno", "~/a"), create(t, a, "due", "~/b")
	t.Setenv(profileVar, one.ID)
	trial := func(s string) error { return a.filter(strings.NewReader(strings.ReplaceAll(s, `\`, `\\`))) }
	if trial(`{"cwd":"`+one.Folders[0]+`","tool_input":{"file_path":"../b/f"}}`) == nil || trial(`{"tool_input":{"command":"cat `+two.Folders[0]+`/f"}}`) == nil {
		t.Error("access not stopped")
	}
	if err := trial(`{"cwd":"` + one.Folders[0] + `","tool_input":{"file_path":"f","content":"` + two.Folders[0] + `"}}`); err != nil {
		t.Error(err)
	}
}

func TestServer(t *testing.T) {
	s := newServer(fakeEnv(t), "127.0.0.1:1")
	ask := func(host, code, method, route, body string) int {
		q := httptest.NewRequest(method, "http://"+host+route, strings.NewReader(body))
		q.Header.Set("X-Code", code)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, q)
		return w.Code
	}
	if ask("127.0.0.1:1", "", "GET", "/api/profiles", "") != 403 || ask("cattivo.it", s.code, "GET", "/api/profiles", "") != 403 ||
		ask("127.0.0.1:1", "", "POST", "/api/save?t="+s.token, "{}") != 403 || ask("127.0.0.1:1", "", "GET", "/alive?c="+s.token, "") != 403 ||
		// The token in the address, which other users can read, opens nothing on its own.
		ask("127.0.0.1:1", s.token, "GET", "/api/profiles", "") != 403 {
		t.Error("unauthorized access accepted")
	}
	// The exchange works only once: whoever comes second stays out.
	enter := func(host, t string) (int, string) {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("POST", "http://"+host+"/api/enter", strings.NewReader(`{"t":"`+t+`"}`)))
		return w.Code, w.Body.String()
	}
	if c, _ := enter("127.0.0.1:1", "sbagliato"); c != 403 {
		t.Error("wrong token accepted")
	}
	if c, _ := enter("cattivo.it", s.token); c != 403 {
		t.Error("exchange from another address accepted")
	}
	if c, b := enter("127.0.0.1:1", s.token); c != 200 || !strings.Contains(b, s.code) {
		t.Error("exchange refused", c, b)
	}
	if c, b := enter("127.0.0.1:1", s.token); c != 403 || strings.Contains(b, s.code) {
		t.Error("token accepted twice")
	}
	if c := ask("127.0.0.1:1", s.code, "POST", "/api/save", `{"name":"uno","email":"a@b.it","folders":["~/x"]}`); c != http.StatusOK {
		t.Error(c)
	}
	var seen []string
	s.open = func(a ...string) error { seen = a; return nil }
	ask("127.0.0.1:1", s.code, "POST", "/api/open", `{"id":"uno","index":0}`)
	if strings.Join(seen, " ") != "open --index 0 uno" {
		t.Error(seen)
	}
	if ask("127.0.0.1:1", s.code, "POST", "/api/open", `{"id":"; rm","index":0}`) != 400 {
		t.Error("nonexistent profile accepted")
	}
	// The profile can also be given by name, but the terminal always gets the ID.
	ask("127.0.0.1:1", s.code, "POST", "/api/save", `{"name":"Due & tre","email":"c@d.it","folders":["~/y"]}`)
	ask("127.0.0.1:1", s.code, "POST", "/api/login", `{"id":"Due & tre"}`)
	if strings.Join(seen, " ") != "login due-tre" {
		t.Error(seen)
	}
	seen = nil
	if ask("127.0.0.1:1", s.code, "POST", "/api/open", `{"id":"uno","index":5}`) != 400 || seen != nil {
		t.Error("nonexistent folder accepted")
	}
	order := func() (ids string) {
		r, _ := s.a.load()
		for _, p := range r.Profiles {
			ids += p.ID + " "
		}
		return ids
	}
	if ask("127.0.0.1:1", s.code, "POST", "/api/order", `{"ids":["due-tre","uno"]}`) != 200 || order() != "due-tre uno " {
		t.Error(order())
	}
	for _, bad := range []string{`["uno"]`, `["uno","uno"]`, `["uno","due-tre","x"]`} {
		if ask("127.0.0.1:1", s.code, "POST", "/api/order", `{"ids":`+bad+`}`) != 400 || order() != "due-tre uno " {
			t.Errorf("order accepted: %s", bad)
		}
	}
	edited := ""
	s.edit = func(dir string) error { edited = dir; return nil }
	ask("127.0.0.1:1", s.code, "POST", "/api/edit", `{"id":"uno","index":0}`)
	if filepath.Base(edited) != "x" {
		t.Error(edited)
	}
	if c := ask("127.0.0.1:1", s.code, "POST", "/api/prefs", `{"theme":"dark"}`); c != http.StatusOK {
		t.Error(c)
	}
	if ask("127.0.0.1:1", s.code, "POST", "/api/prefs", `{"theme":"\"><script>"}`) != 400 {
		t.Error("invalid theme accepted")
	}
	w := httptest.NewRecorder()
	defer language.Store("en")
	t.Setenv("ACCOUNTFENCE_LANG", "")
	q := httptest.NewRequest("GET", "http://127.0.0.1:1/", nil)
	q.Header.Set("Accept-Language", "en-US,en;q=0.9")
	s.ServeHTTP(w, q)
	if r, _ := s.a.load(); len(r.Profiles) != 2 || !strings.Contains(w.Body.String(), `<html lang="en" data-theme="dark" data-choice="">`) {
		t.Error("theme not remembered")
	}
	ask("127.0.0.1:1", s.code, "POST", "/api/prefs", `{"language":"it"}`)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, q)
	if !strings.Contains(w.Body.String(), `<html lang="it" data-theme="dark" data-choice="it">`) {
		t.Error("language not remembered")
	}
}

func TestMacProfile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("macOS paths")
	}
	a := Environment{"/Users/x", "/Users/x/.config/pc", "/Users/x/.local/share/pc/profili"}
	one := Profile{ID: "uno", Folders: []string{"/Users/x/a"}}
	s := a.macProfile(Registry{Profiles: []Profile{one, {ID: "due", Folders: []string{`/Users/x/b "c"`}}}}, one)
	denyAt, allowAt := strings.Index(s, `(subpath "`+a.Data+`")`), strings.Index(s, `(subpath "`+a.Data+`/uno")`)
	if !strings.Contains(s, `(subpath "/Users/x/b \"c\"")`) || strings.Contains(s, `"/Users/x/a"`) || denyAt < 0 || allowAt < denyAt {
		t.Error(s)
	}
}

func TestRealName(t *testing.T) {
	a := fakeEnv(t)
	os.Mkdir(filepath.Join(a.Home, "Università"), 0o755)
	right := filepath.Join(a.Home, "Università")
	for _, n := range []string{"Università", "UNIVERSITÀ", "università"} {
		p := filepath.Join(a.Home, n)
		if exists(p) && realName(p) != realName(right) {
			t.Errorf("%s -> %s", n, realName(p))
		}
	}
}

func TestSetProfiles(t *testing.T) {
	a := fakeEnv(t)
	create(t, a, "vecchio", "~/v")
	n := func(name, email, c string) Profile { return Profile{Name: name, Email: email, Folders: []string{c}} }
	for _, c := range []struct {
		newProfiles []Profile
		index       int
	}{
		{nil, 0},
		{[]Profile{n("a", "a@b.it", "~/a"), n("b", "sbagliata", "~/b")}, 1},
		{[]Profile{n("a", "a@b.it", "~/a"), n("A", "c@b.it", "~/b")}, 1},
		{[]Profile{n("a", "a@b.it", "~/a"), n("b", "A@B.it", "~/b")}, 1},
		{[]Profile{n("a", "a@b.it", "~/a"), n("b", "c@b.it", "~/a/b")}, 1},
		// The email of a profile that already existed.
		{[]Profile{n("a", "Vecchio@esempio.it", "~/a")}, 0},
	} {
		i, err := a.setProfiles(c.newProfiles)
		if r, _ := a.load(); err == nil || i != c.index || len(r.Profiles) != 1 {
			t.Error(c.newProfiles, i, err, len(r.Profiles))
		}
	}
	if _, err := a.setProfiles([]Profile{n("a", "a@b.it", "~/a"), n("b", "c@b.it", "~/b"), n("c", "d@b.it", "~/c")}); err != nil {
		t.Error(err)
	}
	r, _ := a.load()
	if len(r.Profiles) != 4 || r.Profiles[1].ID != "a" {
		t.Error(r)
	}
	// Editing a profile without changing its email is still possible.
	if _, err := a.setProfile(r.Profiles[1]); err != nil {
		t.Error(err)
	}
}

// Whoever keeps ~/.claude among their dotfiles has a link: the other account must not read it
// through either path.
func TestSandboxWithLink(t *testing.T) {
	if runtime.GOOS == "windows" || checkSandbox() != nil {
		t.Skip("sandbox not available")
	}
	a := fakeEnv(t)
	actual := filepath.Join(a.Home, "dotfiles", "claude")
	write(t, filepath.Join(actual, "segreto"), "S")
	write(t, filepath.Join(a.Home, "dotfiles", "claude.json"), "S")
	if os.Symlink(actual, filepath.Join(a.Home, ".claude")) != nil || os.Symlink(filepath.Join(a.Home, "dotfiles", "claude.json"), filepath.Join(a.Home, ".claude.json")) != nil {
		t.Skip("links not available")
	}
	one := create(t, a, "uno", "~/a")
	r, _ := a.load()
	for _, f := range []string{"/.claude/segreto", "/dotfiles/claude/segreto", "/.claude.json", "/dotfiles/claude.json"} {
		c, err := a.command(r, one, []string{"cat", a.Home + f})
		if err != nil {
			t.Fatal(err)
		}
		if out, _ := c.Output(); len(out) > 0 {
			t.Errorf("reads %s", f)
		}
	}
	c, _ := a.command(r, one, []string{"sh", "-c", "echo ok > " + one.Folders[0] + "/mio"})
	if out, err := c.CombinedOutput(); err != nil || !exists(one.Folders[0]+"/mio") {
		t.Errorf("the sandbox does not start: %s", out)
	}
}

func TestNameAndEmail(t *testing.T) {
	a := fakeEnv(t)
	// 40 accented characters are more than 40 bytes: characters are counted, as in the page.
	if _, err := a.setProfile(Profile{Name: strings.Repeat("à", 40), Email: "a@b.it", Folders: []string{"~/a"}}); err != nil {
		t.Error(err)
	}
	for _, p := range []Profile{
		{Name: strings.Repeat("a", 41), Email: "a@b.it"},
		{Name: "con\acampanello", Email: "a@b.it"},
		{Name: "csi\u009b31m", Email: "a@b.it"},
		{Name: "ok", Email: "a\x1b[31m@b.it"},
	} {
		p.Folders = []string{"~/b"}
		if _, err := a.setProfile(p); err == nil {
			t.Errorf("accepted %q %q", p.Name, p.Email)
		}
	}
}

func TestWriteAtomic(t *testing.T) {
	f := filepath.Join(t.TempDir(), "settings.json")
	write(t, f, "vecchio")
	if runtime.GOOS != "windows" {
		if err := os.Chmod(f, 0o640); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeAtomic(f, []byte("nuovo"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f)
	i, _ := os.Stat(f)
	if string(b) != "nuovo" || runtime.GOOS != "windows" && i.Mode().Perm() != 0o640 {
		t.Errorf("%q %v", b, i.Mode())
	}
	if entries, _ := os.ReadDir(filepath.Dir(f)); len(entries) != 1 {
		t.Error("temporary file left behind")
	}
}

// The window and the command line can change the registry at the same time: no change may be lost.
func TestConcurrentUpdates(t *testing.T) {
	a := fakeEnv(t)
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n := fmt.Sprintf("p%d", i)
			if _, err := a.setProfile(Profile{Name: n, Email: n + "@b.it", Folders: []string{"~/" + n}}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if r, err := a.load(); err != nil || len(r.Profiles) != 12 {
		t.Errorf("%d profiles instead of 12: %v", len(r.Profiles), err)
	}
	// Whoever finds the registry busy for too long gives up, without writing.
	lock, err := os.OpenFile(filepath.Join(a.Conf, "profili.lock"), os.O_RDWR, 0)
	if err != nil || !lockFile(lock) {
		t.Fatal("lock not taken", err)
	}
	defer func(d time.Duration) { lockTimeout = d }(lockTimeout)
	lockTimeout = 100 * time.Millisecond
	if a.remove("p0") == nil {
		t.Error("change succeeded while the registry was busy")
	}
	lock.Close()
	if err := a.remove("p0"); err != nil {
		t.Error(err)
	}
}

// The registry written up to version 0.6 had Italian names: it is still read, and saved in the
// current form at the next change.
func TestOldRegistry(t *testing.T) {
	a := fakeEnv(t)
	write(t, a.registryPath(), `{"profili":[{"id":"lavoro","nome":"Lavoro","email":"l@b.it","colore":"#ea580c","cartelle":["/x/lavoro"],"predefinito":true,"github":true}],"lingua":"it","aspetto":"scuro"}`)
	r, err := a.load()
	if err != nil || len(r.Profiles) != 1 || r.Language != "it" || r.Theme != "dark" {
		t.Fatal(r, err)
	}
	if p := r.Profiles[0]; p.ID != "lavoro" || p.Name != "Lavoro" || p.Email != "l@b.it" || p.Color != "#ea580c" || len(p.Folders) != 1 || !p.Default || !p.GitHub {
		t.Error(p)
	}
	if err := a.update(func(r *Registry) error { r.Theme = "light"; return nil }); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(a.registryPath())
	if r, _ := a.load(); len(r.Profiles) != 1 || r.Theme != "light" || strings.Contains(string(b), "profili") || !strings.Contains(string(b), `"folders"`) {
		t.Error(string(b))
	}
}

func TestTemporaryPlace(t *testing.T) {
	for exe, want := range map[string]bool{
		"/Volumes/AccountFence 1.2.3/AccountFence.app/Contents/MacOS/accountfence":                     true,
		"/private/var/folders/x/T/AppTranslocation/ABC/d/AccountFence.app/Contents/MacOS/accountfence": true,
		"/Applications/AccountFence.app/Contents/MacOS/accountfence":                                   false,
		"/Volumes/Work/Applications/AccountFence.app/Contents/MacOS/accountfence":                      false,
	} {
		if temporaryPlace(exe) != want {
			t.Errorf("%s: %v", exe, !want)
		}
	}
}
