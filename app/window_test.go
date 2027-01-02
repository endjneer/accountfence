package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// Another user of the computer can read the address given to the browser, but not use it first.
func TestOtherUser(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	client, server := c.LocalAddr().String(), l.Addr().String()
	if otherUser(client, server, os.Getuid()) {
		t.Error("our own browser refused")
	}
	// Root is accepted, because nothing stops it anyway: the check needs another user.
	if runtime.GOOS == "linux" && os.Getuid() != 0 && !otherUser(client, server, os.Getuid()+1) {
		t.Error("another user accepted")
	}
	for _, unknown := range []string{"192.0.2.1:1", "[::1]:1", "", "x"} {
		if otherUser(unknown, server, 1) {
			t.Errorf("%q refused", unknown)
		}
	}
	// The same from the outside: the token is right, its user is not.
	s := newServer(fakeEnv(t), server)
	s.uid++
	go http.Serve(l, s)
	r, err := http.Post("http://"+server+"/api/enter", "", strings.NewReader(`{"t":"`+s.token+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if runtime.GOOS == "linux" && os.Getuid() != 0 && r.StatusCode != 403 {
		t.Error("the code was given to another user:", r.StatusCode)
	}
}

// A project moved by hand is no longer hidden from the other accounts: somebody must say so.
func TestMovedFolder(t *testing.T) {
	a := realEnv(t)
	p := create(t, a, "uno", "~/x")
	signedIn(t, a, p)
	missing := func() []string {
		s := newServer(a, "127.0.0.1:1")
		q := httptest.NewRequest("GET", "http://127.0.0.1:1/api/profiles", nil)
		q.Header.Set("X-Code", s.code)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, q)
		var d struct{ Profiles []view }
		if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil || len(d.Profiles) != 1 || d.Profiles[0].Missing == nil {
			t.Fatal(w.Body.String(), err)
		}
		return d.Profiles[0].Missing
	}
	check := func() error {
		if runtime.GOOS != "windows" && checkSandbox() != nil {
			return nil
		}
		_, err := a.check()
		return err
	}
	if v, err := missing(), check(); len(v) != 0 || err != nil {
		t.Error(v, err)
	}
	if err := os.Rename(p.Folders[0], p.Folders[0]+"2"); err != nil {
		t.Fatal(err)
	}
	if v := missing(); len(v) != 1 || v[0] != p.Folders[0] {
		t.Error(v)
	}
	if (runtime.GOOS == "windows" || checkSandbox() == nil) && check() == nil {
		t.Error("the check does not notice")
	}
}

// What a form shows can have changed elsewhere since it was opened. Saved as it was, it would put a folder
// back in view of the other accounts.
func TestSave(t *testing.T) {
	a := fakeEnv(t)
	s := newServer(a, "127.0.0.1:1")
	ask := func(route string, v any) (answer struct {
		Profiles []view
		Created  []string
		Existing string
		Error    string
	}) {
		t.Helper()
		b, _ := json.Marshal(v)
		q := httptest.NewRequest("POST", "http://127.0.0.1:1"+route, strings.NewReader(string(b)))
		q.Header.Set("X-Code", s.code)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, q)
		if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil || (w.Code == 200) != (answer.Error == "") {
			t.Fatal(w.Code, w.Body.String())
		}
		return answer
	}
	write(t, a.accountFile(Profile{Default: true}), `{"oauthAccount":{"emailAddress":"Vecchio@b.it"}}`)
	os.Mkdir(filepath.Join(a.Home, "there"), 0o755)
	d := ask("/api/save", map[string]any{"name": "uno", "email": "uno@b.it", "folders": []string{"~/there", "~/new"}})
	if len(d.Profiles) != 1 || !slices.Equal(d.Created, []string{"~/new"}) || d.Existing != "Vecchio@b.it" {
		t.Fatal(d)
	}
	shown := d.Profiles[0].Profile
	edited := map[string]any{"id": shown.ID, "name": "Uno", "email": shown.Email, "folders": shown.Folders, "before": shown}
	p := shown
	p.Folders = append(slices.Clone(p.Folders), "~/third")
	if _, err := a.setProfile(p); err != nil {
		t.Fatal(err)
	}
	r, _ := a.load()
	if d := ask("/api/save", edited); d.Error == "" {
		t.Error("the folder added meanwhile is lost")
	}
	if now, _ := a.load(); !reflect.DeepEqual(now, r) {
		t.Error(now)
	}
	edited["before"], edited["folders"] = r.Profiles[0], r.Profiles[0].Folders
	if d := ask("/api/save", edited); d.Error != "" || d.Profiles[0].Name != "Uno" || len(d.Profiles[0].Folders) != 3 || len(d.Created) != 0 {
		t.Error(d)
	}
	// A session writes the organization by itself: it is not a change made elsewhere.
	r, _ = a.load()
	edited["before"] = r.Profiles[0]
	if err := a.update(func(r *Registry) error { r.Profiles[0].Org = "org"; return nil }); err != nil {
		t.Fatal(err)
	}
	if d := ask("/api/save", edited); d.Error != "" || d.Profiles[0].Org != "org" {
		t.Error(d)
	}
	// What a refused change created goes away with it, or at the next try nobody would say that it was not there.
	for range 2 {
		v := []map[string]any{{"name": "tre", "email": "tre@b.it", "folders": []string{"~/typo"}}, {"name": "quattro", "email": "quattro@b.it", "folders": []string{"~"}}}
		if d := ask("/api/setup", v); d.Error == "" || exists(filepath.Join(a.Home, "typo")) {
			t.Error(d)
		}
		edited["folders"] = append(slices.Clone(r.Profiles[0].Folders), "~/typo", "relative")
		if d := ask("/api/save", edited); d.Error == "" || exists(filepath.Join(a.Home, "typo")) {
			t.Error(d)
		}
	}
	// Once the account that was there before has a profile, it is not offered again.
	if d := ask("/api/setup", []map[string]any{{"name": "due", "email": "vecchio@b.it", "folders": []string{"~/due"}}}); d.Existing != "" || len(d.Profiles) != 2 {
		t.Error(d)
	}
}

// Only the script of the page can run: not one that ends up in it with a name or a path.
func TestPagePolicy(t *testing.T) {
	s := newServer(fakeEnv(t), "127.0.0.1:1")
	seen := map[string]bool{}
	for range 2 {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:1/", nil))
		m := regexp.MustCompile(`script-src 'nonce-([0-9a-f]{48})';`).FindStringSubmatch(w.Header().Get("Content-Security-Policy"))
		if m == nil || seen[m[1]] || strings.Count(w.Body.String(), "<script") != 1 || !strings.Contains(w.Body.String(), `<script nonce="`+m[1]+`">`) || strings.Contains(w.Body.String(), "{{") {
			t.Fatal("wrong policy", w.Header())
		}
		seen[m[1]] = true
	}
}
