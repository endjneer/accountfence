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
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed font/figtree.woff2
var font []byte

//go:embed pagina.html
var pagina string

type server struct {
	a      Ambiente
	token  string
	host   string
	mu     sync.Mutex
	aperte int
	fine   chan struct{}
	timer  *time.Timer
	apri   func(...string) error
}

type vista struct {
	Profilo
	Collegata string `json:"collegata"`
}

// ServeHTTP risponde solo alla propria pagina: indirizzo esatto (contro il DNS rebinding) e codice
// casuale, che gli altri siti e gli altri utenti del computer non conoscono.
func (s *server) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	t := q.Header.Get("X-Codice")
	if q.Method == http.MethodGet && (q.URL.Path == "/" || q.URL.Path == "/vivo") {
		t = q.URL.Query().Get("t")
	}
	if q.Host != s.host || subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) != 1 {
		http.Error(w, tr("Accesso negato. Riapri AccountFence."), http.StatusForbidden)
		return
	}
	switch q.Method + " " + q.URL.Path {
	case "GET /":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; font-src data:; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'")
		r, _ := s.a.carica() // un registro illeggibile lo segnala la pagina
		tema := r.Aspetto
		if tema != "chiaro" && tema != "scuro" {
			tema = ""
		}
		l := r.Lingua
		if l == "" {
			l = q.Header.Get("Accept-Language")
		}
		if os.Getenv("ACCOUNTFENCE_LANG") == "" {
			lingua.Store(daCodice(l))
		}
		attuale := "it"
		if inInglese() {
			attuale = "en"
		}
		scelta := ""
		if r.Lingua != "" {
			scelta = daCodice(r.Lingua)
		}
		fmt.Fprint(w, strings.NewReplacer("{{font}}", base64.StdEncoding.EncodeToString(font), "{{aspetto}}", tema, "{{lingua}}", attuale, "{{scelta}}", scelta).Replace(pagina))
	case "GET /vivo":
		s.vivo(w, q)
	case "GET /api/profili":
		s.elenco(w)
	case "POST /api/salva":
		var p Profilo
		if err := json.NewDecoder(http.MaxBytesReader(w, q.Body, 1<<16)).Decode(&p); err != nil {
			errore(w, err)
			return
		}
		s.mu.Lock()
		_, err := s.a.imposta(p)
		s.mu.Unlock()
		if err != nil {
			errore(w, err)
			return
		}
		s.elenco(w)
	case "POST /api/guida":
		var nuovi []Profilo
		if err := json.NewDecoder(http.MaxBytesReader(w, q.Body, 1<<18)).Decode(&nuovi); err != nil {
			errore(w, err)
			return
		}
		s.mu.Lock()
		i, err := s.a.impostaTutti(nuovi)
		s.mu.Unlock()
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]any{"errore": err.Error(), "indice": i})
			return
		}
		s.elenco(w)
	case "POST /api/aspetto":
		var d struct {
			Aspetto *string `json:"aspetto"`
			Lingua  *string `json:"lingua"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, q.Body, 1<<10)).Decode(&d)
		valida := func(v *string, x, y string) bool { return v == nil || *v == "" || *v == x || *v == y }
		if err == nil && !(valida(d.Aspetto, "chiaro", "scuro") && valida(d.Lingua, "it", "en")) {
			err = errf("scelta non valida")
		}
		if err == nil {
			s.mu.Lock()
			var r Registro
			if r, err = s.a.carica(); err == nil {
				if d.Aspetto != nil {
					r.Aspetto = *d.Aspetto
				}
				if d.Lingua != nil {
					r.Lingua = *d.Lingua
				}
				err = s.a.salva(r)
			}
			s.mu.Unlock()
		}
		if err != nil {
			errore(w, err)
			return
		}
		w.Write([]byte("{}"))
	case "POST /api/vscode":
		var d struct {
			Collega bool `json:"collega"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, q.Body, 1<<16)).Decode(&d)
		if err == nil {
			_, err = s.a.vscode(d.Collega)
		}
		if err != nil {
			errore(w, err)
			return
		}
		s.elenco(w)
	case "POST /api/togli", "POST /api/login", "POST /api/apri":
		var d struct {
			ID     string `json:"id"`
			Indice int    `json:"indice"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, q.Body, 1<<16)).Decode(&d)
		var r Registro
		if err == nil {
			r, err = s.a.carica()
		}
		if err == nil {
			_, err = r.trova(d.ID)
		}
		if err == nil {
			switch q.URL.Path {
			case "/api/togli":
				s.mu.Lock()
				err = s.a.togli(d.ID)
				s.mu.Unlock()
			case "/api/login":
				err = s.apri("login", d.ID)
			case "/api/apri":
				err = s.apri("apri", "--indice", fmt.Sprint(d.Indice), d.ID)
			}
		}
		if err != nil {
			errore(w, err)
			return
		}
		s.elenco(w)
	default:
		http.NotFound(w, q)
	}
}

func errore(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(w).Encode(map[string]string{"errore": err.Error()})
}

func (s *server) elenco(w http.ResponseWriter) {
	r, err := s.a.carica()
	if err != nil {
		errore(w, err)
		return
	}
	viste := []vista{}
	usato := false
	for _, p := range r.Profili {
		e := s.a.emailCollegata(p)
		// Appena fatto il login l'email non è ancora nel file: la si chiede a Claude, che è più lento.
		// Su Mac il login sta nel Portachiavi, quindi non c'è un file da controllare.
		if e == "" && (runtime.GOOS == "darwin" || esiste(filepath.Join(s.a.configDir(p), ".credentials.json"))) {
			e = s.a.emailVera(r, p)
		}
		viste = append(viste, vista{p, e})
		usato = usato || p.Predefinito
	}
	d := map[string]any{"profili": viste, "sistema": runtime.GOOS, "avviso": "", "presente": "", "vscode": s.a.statoVSCode()}
	if _, err := trovaClaude(s.a.Home); err != nil {
		d["avviso"] = err.Error()
	} else if err := provaSandbox(); err != nil {
		d["avviso"] = err.Error()
	}
	if !usato {
		d["presente"] = s.a.emailCollegata(Profilo{Predefinito: true})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(d)
}

// vivo resta aperto finché la pagina è aperta: chiusa l'ultima, il programma termina.
func (s *server) vivo(w http.ResponseWriter, q *http.Request) {
	s.mu.Lock()
	s.aperte++
	s.timer.Stop()
	s.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprint(w, ": ok\n\n")
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	<-q.Context().Done()
	s.mu.Lock()
	if s.aperte--; s.aperte == 0 {
		s.timer.Reset(10 * time.Second)
	}
	s.mu.Unlock()
}

func nuovoServer(a Ambiente, host string) *server {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	s := &server{a: a, token: hex.EncodeToString(b), host: host, fine: make(chan struct{}), apri: apriTerminale}
	s.timer = time.AfterFunc(2*time.Minute, func() { close(s.fine) })
	return s
}

func finestra(a Ambiente, apri bool) error {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s := nuovoServer(a, l.Addr().String())
	url := "http://" + s.host + "/?t=" + s.token
	if apri {
		err = apriPagina(url)
	}
	if !apri || err != nil {
		s.timer.Stop()
		fmt.Println(tr("Apri questo indirizzo nel browser: %s", url))
	}
	go http.Serve(l, s)
	<-s.fine
	return nil
}
