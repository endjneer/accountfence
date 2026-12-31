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
	token  string // nell'indirizzo passato al browser: vale una volta sola
	codice string // dato alla pagina in cambio del token: accompagna ogni richiesta
	usato  bool
	host   string
	mu     sync.Mutex
	aperte int
	fine   chan struct{}
	chiudi sync.Once
	timer  *time.Timer
	apri   func(...string) error
}

type vista struct {
	Profilo
	Collegata string `json:"collegata"`
}

func uguali(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// ServeHTTP risponde solo alla propria pagina: indirizzo esatto (contro il DNS rebinding) e codice
// casuale, che gli altri siti e gli altri utenti del computer non conoscono.
//
// L'indirizzo con cui si apre il browser compare nell'elenco dei processi, che gli altri utenti del
// computer possono leggere. Per questo il token che contiene vale una volta sola: la pagina lo
// scambia subito con il codice vero, che resta nella sua memoria. La pagina in sé non contiene
// segreti e si può servire a chiunque.
func (s *server) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	negato := func() {
		rispondi(w, http.StatusForbidden, map[string]string{"errore": tr("Accesso negato. Riapri AccountFence.")})
	}
	if q.Host != s.host {
		negato()
		return
	}
	switch via := q.Method + " " + q.URL.Path; via {
	case "GET /":
	case "POST /api/entra":
		var d struct {
			T string `json:"t"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, q.Body, 1<<10)).Decode(&d)
		s.mu.Lock()
		ok := !s.usato && uguali(d.T, s.token)
		s.usato = s.usato || ok
		s.mu.Unlock()
		if !ok {
			negato()
			return
		}
		rispondi(w, http.StatusOK, map[string]string{"codice": s.codice})
		return
	default:
		c := q.Header.Get("X-Codice")
		if via == "GET /vivo" { // EventSource non può aggiungere intestazioni
			c = q.URL.Query().Get("c")
		}
		if !uguali(c, s.codice) {
			negato()
			return
		}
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
		_, _ = strings.NewReplacer("{{font}}", base64.StdEncoding.EncodeToString(font), "{{aspetto}}", tema, "{{lingua}}", attuale, "{{scelta}}", scelta).WriteString(w, pagina)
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
		if _, err := s.a.imposta(p); err != nil {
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
		i, err := s.a.impostaTutti(nuovi)
		if err != nil {
			rispondi(w, http.StatusBadRequest, map[string]any{"errore": err.Error(), "indice": i})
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
		if err == nil && (!valida(d.Aspetto, "chiaro", "scuro") || !valida(d.Lingua, "it", "en")) {
			err = errf("scelta non valida")
		}
		if err == nil {
			err = s.a.modifica(func(r *Registro) error {
				if d.Aspetto != nil {
					r.Aspetto = *d.Aspetto
				}
				if d.Lingua != nil {
					r.Lingua = *d.Lingua
				}
				return nil
			})
		}
		if err != nil {
			errore(w, err)
			return
		}
		rispondi(w, http.StatusOK, struct{}{})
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
		var p Profilo
		if err == nil {
			var i int
			if i, err = r.trova(d.ID); err == nil {
				p = r.Profili[i]
			}
		}
		// Al terminale va sempre l'ID, fatto solo di lettere, cifre e trattini: trova accetta anche
		// il nome, che può contenere caratteri speciali per la shell.
		if err == nil {
			switch q.URL.Path {
			case "/api/togli":
				err = s.a.togli(p.ID)
			case "/api/login":
				err = s.apri("login", p.ID)
			case "/api/apri":
				if d.Indice < 0 || d.Indice >= len(p.Cartelle) {
					err = errf("cartella inesistente")
				} else {
					err = s.apri("apri", "--indice", fmt.Sprint(d.Indice), p.ID)
				}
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
	rispondi(w, http.StatusBadRequest, map[string]string{"errore": err.Error()})
}

// rispondi scrive la risposta JSON. Se la pagina ha già chiuso la connessione non c'è nessuno a cui
// segnalare l'errore di scrittura.
func rispondi(w http.ResponseWriter, stato int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(stato)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *server) elenco(w http.ResponseWriter) {
	r, err := s.a.carica()
	if err != nil {
		errore(w, err)
		return
	}
	viste := make([]vista, len(r.Profili))
	usato := false
	var attesa sync.WaitGroup
	for i, p := range r.Profili {
		viste[i] = vista{p, s.a.emailCollegata(p)}
		usato = usato || p.Predefinito
		// Appena fatto il login l'email non è ancora nel file: la si chiede a Claude, che è più lento.
		// Su Mac il login sta nel Portachiavi, quindi non c'è un file da controllare.
		// Un profilo alla volta la pagina resterebbe ferma per secondi: si chiede a tutti insieme.
		if viste[i].Collegata == "" && (runtime.GOOS == "darwin" || esiste(filepath.Join(s.a.configDir(p), ".credentials.json"))) {
			attesa.Add(1)
			go func() {
				defer attesa.Done()
				viste[i].Collegata = s.a.emailVera(r, p)
			}()
		}
	}
	attesa.Wait()
	d := map[string]any{"profili": viste, "sistema": runtime.GOOS, "avviso": "", "presente": "", "vscode": s.a.statoVSCode()}
	if _, err := trovaClaude(s.a.Home); err != nil {
		d["avviso"] = err.Error()
	} else if err := provaSandbox(); err != nil {
		d["avviso"] = err.Error()
	}
	if !usato {
		d["presente"] = s.a.emailCollegata(Profilo{Predefinito: true})
	}
	rispondi(w, http.StatusOK, d)
}

// vivo resta aperto finché la pagina è aperta: chiusa l'ultima, il programma termina.
func (s *server) vivo(w http.ResponseWriter, q *http.Request) {
	s.mu.Lock()
	s.aperte++
	s.timer.Stop()
	s.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	_, _ = fmt.Fprint(w, ": ok\n\n")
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
	b := make([]byte, 48)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	s := &server{a: a, token: hex.EncodeToString(b[:24]), codice: hex.EncodeToString(b[24:]), host: host, fine: make(chan struct{}), apri: apriTerminale}
	s.timer = time.AfterFunc(2*time.Minute, func() { s.chiudi.Do(func() { close(s.fine) }) })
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
	// Niente limite sulla durata delle risposte: /vivo resta aperto finché c'è la pagina.
	h := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	guasto := make(chan error, 1)
	go func() { guasto <- h.Serve(l) }()
	select {
	case <-s.fine:
		return nil
	case err := <-guasto:
		return err
	}
}
