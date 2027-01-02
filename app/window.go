package main

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed font/figtree.woff2
var font []byte

//go:embed page.html
var page string

type server struct {
	a         Environment
	token     string // in the address passed to the browser: valid only once
	code      string // given to the page in exchange for the token: sent with every request
	used      bool
	host      string
	uid       int // the user who opened the window
	mu        sync.Mutex
	openPages int
	done      chan struct{}
	closeOnce sync.Once
	timer     *time.Timer
	open      func(...string) error
	edit      func(string) error
}

type view struct {
	Profile
	SignedInAs string   `json:"signedInAs"`
	Missing    []string `json:"missing"`
}

func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func random() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// otherUser tells whether the client is a program of another user of this computer. Linux lists who
// each connection belongs to; where that is not known the answer is no, as in WSL, where the browser
// is outside.
func otherUser(client, server string, uid int) bool {
	if runtime.GOOS != "linux" {
		return false // on Windows anybody could make a file with that name
	}
	var ends []string
	for _, v := range []string{client, server} {
		x, err := netip.ParseAddrPort(v)
		if err != nil || !x.Addr().Is4() {
			return false
		}
		ip := x.Addr().As4()
		slices.Reverse(ip[:])
		ends = append(ends, fmt.Sprintf("%X:%04X", ip, x.Port()))
	}
	for _, name := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		b, _ := os.ReadFile(name)
		for _, line := range strings.Split(string(b), "\n") {
			if f := strings.Fields(line); len(f) > 7 && strings.HasSuffix(f[1], ends[0]) && strings.HasSuffix(f[2], ends[1]) {
				return f[7] != fmt.Sprint(uid) && f[7] != "0"
			}
		}
	}
	return false
}

// ServeHTTP answers only its own page: exact address (against DNS rebinding) and a random code,
// which other sites and other users of the computer do not know.
//
// The address used to open the browser shows up in the process list, which other users of the
// computer can read. This is why the token it holds is valid only once and only for this user: the
// page exchanges it right away for the real code, which stays in its memory. The page itself holds
// no secrets and can be served to anyone.
func (s *server) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	denied := func() {
		reply(w, http.StatusForbidden, map[string]string{"error": tr("Access denied. Reopen AccountFence.")})
	}
	if q.Host != s.host {
		denied()
		return
	}
	switch route := q.Method + " " + q.URL.Path; route {
	case "GET /":
	case "POST /api/enter":
		var d struct {
			T string `json:"t"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, q.Body, 1<<10)).Decode(&d)
		stranger := otherUser(q.RemoteAddr, s.host, s.uid)
		s.mu.Lock()
		ok := !stranger && !s.used && equal(d.T, s.token)
		s.used = s.used || ok
		s.mu.Unlock()
		if !ok {
			denied()
			return
		}
		reply(w, http.StatusOK, map[string]string{"code": s.code})
		return
	default:
		c := q.Header.Get("X-Code")
		if route == "GET /alive" { // EventSource cannot add headers
			c = q.URL.Query().Get("c")
		}
		if !equal(c, s.code) {
			denied()
			return
		}
	}
	switch q.Method + " " + q.URL.Path {
	case "GET /":
		nonce := random()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; font-src data:; style-src 'unsafe-inline'; script-src 'nonce-"+nonce+"'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		r, _ := s.a.load() // an unreadable registry is reported by the page
		theme := r.Theme
		if theme != "light" && theme != "dark" {
			theme = ""
		}
		l := r.Language
		if l == "" {
			l = q.Header.Get("Accept-Language")
		}
		if os.Getenv("ACCOUNTFENCE_LANG") == "" {
			language.Store(fromCode(l))
		}
		current := "en"
		if inItalian() {
			current = "it"
		}
		choice := ""
		if r.Language != "" {
			choice = fromCode(r.Language)
		}
		_, _ = strings.NewReplacer("{{font}}", base64.StdEncoding.EncodeToString(font), "{{nonce}}", nonce, "{{theme}}", theme, "{{language}}", current, "{{choice}}", choice).WriteString(w, page)
	case "GET /alive":
		s.alive(w, q)
	case "GET /api/profiles":
		s.list(w)
	case "POST /api/save":
		var d struct {
			Profile
			Before *Profile `json:"before"` // as it was when the form was opened
		}
		err := json.NewDecoder(http.MaxBytesReader(w, q.Body, 1<<17)).Decode(&d)
		if err == nil {
			err = s.a.update(func(r *Registry) (err error) {
				// A folder added meanwhile from elsewhere would go back into view of the other accounts.
				i, err := r.find(d.ID)
				if err == nil && d.Before != nil {
					d.Before.Org = r.Profiles[i].Org // a session writes it by itself, and the form does not show it
				}
				if err == nil && d.Before != nil && !reflect.DeepEqual(r.Profiles[i], *d.Before) {
					return errf("this account was changed from elsewhere in the meantime: press Cancel, then Edit again")
				}
				d.Profile, err = s.a.apply(r, d.Profile)
				return err
			})
		}
		if err != nil {
			writeError(w, err)
			return
		}
		s.list(w, d.Profile)
	case "POST /api/setup":
		var newProfiles []Profile
		if err := json.NewDecoder(http.MaxBytesReader(w, q.Body, 1<<18)).Decode(&newProfiles); err != nil {
			writeError(w, err)
			return
		}
		i, err := s.a.setProfiles(newProfiles)
		if err != nil {
			reply(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "index": i})
			return
		}
		s.list(w, newProfiles...)
	case "POST /api/order":
		var d struct {
			IDs []string `json:"ids"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, q.Body, 1<<16)).Decode(&d)
		if err == nil {
			err = s.a.reorder(d.IDs)
		}
		if err != nil {
			writeError(w, err)
			return
		}
		s.list(w)
	case "POST /api/prefs":
		var d struct {
			Theme    *string `json:"theme"`
			Language *string `json:"language"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, q.Body, 1<<10)).Decode(&d)
		valid := func(v *string, x, y string) bool { return v == nil || *v == "" || *v == x || *v == y }
		if err == nil && (!valid(d.Theme, "light", "dark") || !valid(d.Language, "it", "en")) {
			err = errf("invalid choice")
		}
		if err == nil {
			err = s.a.update(func(r *Registry) error {
				if d.Theme != nil {
					r.Theme = *d.Theme
				}
				if d.Language != nil {
					r.Language = *d.Language
				}
				return nil
			})
		}
		if err != nil {
			writeError(w, err)
			return
		}
		reply(w, http.StatusOK, struct{}{})
	case "POST /api/vscode":
		var d struct {
			Connect bool `json:"connect"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, q.Body, 1<<16)).Decode(&d)
		if err == nil {
			_, err = s.a.vscode(d.Connect)
		}
		if err != nil {
			writeError(w, err)
			return
		}
		s.list(w)
	case "POST /api/remove", "POST /api/login", "POST /api/open", "POST /api/edit":
		var d struct {
			ID    string `json:"id"`
			Index int    `json:"index"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, q.Body, 1<<16)).Decode(&d)
		var r Registry
		if err == nil {
			r, err = s.a.load()
		}
		var p Profile
		if err == nil {
			var i int
			if i, err = r.find(d.ID); err == nil {
				p = r.Profiles[i]
			}
		}
		// The terminal always gets the ID, made only of letters, digits and dashes: find also
		// accepts the name, which can contain characters that are special to the shell.
		if err == nil {
			switch q.URL.Path {
			case "/api/remove":
				err = s.a.remove(p.ID)
			case "/api/login":
				err = s.open("login", p.ID)
			case "/api/open", "/api/edit":
				if d.Index < 0 || d.Index >= len(p.Folders) {
					err = errf("the folder does not exist")
				} else if q.URL.Path == "/api/edit" {
					err = s.edit(p.Folders[d.Index])
				} else {
					err = s.open("open", "--index", fmt.Sprint(d.Index), p.ID)
				}
			}
		}
		if err != nil {
			writeError(w, err)
			return
		}
		s.list(w)
	default:
		http.NotFound(w, q)
	}
}

func writeError(w http.ResponseWriter, err error) {
	reply(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
}

// reply writes the JSON response. If the page has already closed the connection there is nobody
// to report the write error to.
func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// list sends the accounts, after changing some of them or none.
func (s *server) list(w http.ResponseWriter, changed ...Profile) {
	r, err := s.a.load()
	if err != nil {
		writeError(w, err)
		return
	}
	views := make([]view, len(r.Profiles))
	used := false
	var wg sync.WaitGroup
	for i, p := range r.Profiles {
		views[i] = view{p, s.a.signedInAs(p), p.missing()}
		used = used || p.Default
		// Right after the login the email is not in the file yet: Claude is asked for it, which is
		// slower. On Mac the login is in the Keychain, so there is no file to check.
		// One profile at a time the page would stay stuck for seconds: all are asked together.
		if views[i].SignedInAs == "" && (runtime.GOOS == "darwin" || exists(filepath.Join(s.a.configDir(p), ".credentials.json"))) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				views[i].SignedInAs = s.a.actualEmail(r, p)
			}()
		}
	}
	wg.Wait()
	d := map[string]any{"profiles": views, "version": version, "os": runtime.GOOS, "home": s.a.Home, "warning": "", "existing": "", "vscode": s.a.vscodeStatus()}
	if _, err := findClaude(s.a.Home); err != nil {
		d["warning"] = err.Error()
	} else if err := checkSandbox(); err != nil {
		d["warning"] = err.Error()
	}
	// Once it has a profile, adding it again would be refused.
	if e := s.a.signedInEmail(Profile{Default: true}); !used && !slices.ContainsFunc(r.Profiles, func(p Profile) bool { return strings.EqualFold(p.Email, e) }) {
		d["existing"] = e
	}
	created := []string{}
	for _, p := range changed {
		created = append(created, p.created...)
	}
	d["created"] = created
	reply(w, http.StatusOK, d)
}

// alive stays open as long as the page is open: once the last one is closed, the program ends.
func (s *server) alive(w http.ResponseWriter, q *http.Request) {
	s.mu.Lock()
	s.openPages++
	s.timer.Stop()
	s.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = fmt.Fprint(w, ": ok\n\n")
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	<-q.Context().Done()
	s.mu.Lock()
	if s.openPages--; s.openPages == 0 {
		s.timer.Reset(10 * time.Second)
	}
	s.mu.Unlock()
}

func newServer(a Environment, host string) *server {
	s := &server{a: a, token: random(), code: random(), host: host, uid: os.Getuid(), done: make(chan struct{}), open: openTerminal, edit: a.openVSCode}
	s.timer = time.AfterFunc(2*time.Minute, func() { s.closeOnce.Do(func() { close(s.done) }) })
	return s
}

func window(a Environment, open bool) error {
	if err := checkPlace(); err != nil {
		return err
	}
	if open && openApp() {
		return nil
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s := newServer(a, l.Addr().String())
	url := "http://" + s.host + "/?t=" + s.token
	// No limit on how long responses last: /alive stays open as long as the page is there.
	h := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- h.Serve(l) }()
	if open {
		err = openPage(url)
	} else {
		s.timer.Stop()
	}
	if err != nil {
		// Nobody reads the address if we were opened from an icon: we must not stay here for ever.
		s.mu.Lock()
		if s.openPages == 0 {
			s.timer.Reset(time.Hour)
		}
		s.mu.Unlock()
	}
	if !open || err != nil {
		fmt.Println(tr("Open this address in your browser: %s", url))
	}
	select {
	case <-s.done:
		return nil
	case err := <-failed:
		return err
	}
}
