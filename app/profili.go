package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Profilo è un account Claude con la sua configurazione e le sue cartelle di lavoro.
type Profilo struct {
	ID       string   `json:"id"`
	Nome     string   `json:"nome"`
	Email    string   `json:"email"`
	Colore   string   `json:"colore"`
	Cartelle []string `json:"cartelle"`
	// Predefinito: usa ~/.claude, cioè l'account che c'era già prima dell'app.
	Predefinito bool `json:"predefinito,omitempty"`
	// GitHub: login di gh separato da quello degli altri profili.
	GitHub bool `json:"github,omitempty"`
}

type Registro struct {
	Profili []Profilo `json:"profili"`
	Lingua  string    `json:"lingua,omitempty"`  // "" segue il sistema, "it", "en"
	Aspetto string    `json:"aspetto,omitempty"` // tema della finestra: "" segue il sistema, "chiaro", "scuro"
}

// Ambiente raccoglie i percorsi di base, così i test possono usarne di finti.
type Ambiente struct {
	Home string // home dell'utente
	Conf string // registro e impostazioni generate: in sola lettura per Claude
	Dati string // una cartella di configurazione di Claude per profilo
}

func nuovoAmbiente() (Ambiente, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Ambiente{}, err
	}
	if h, err := filepath.EvalSymlinks(home); err == nil {
		home = nomeVero(h)
	}
	if runtime.GOOS == "windows" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			base = filepath.Join(home, "AppData", "Local")
		}
		base = filepath.Join(base, "AccountFence")
		return Ambiente{home, filepath.Join(base, "conf"), filepath.Join(base, "profili")}, nil
	}
	return Ambiente{home,
		filepath.Join(home, ".config", "accountfence"),
		filepath.Join(home, ".local", "share", "accountfence", "profili")}, nil
}

func (a Ambiente) registro() string { return filepath.Join(a.Conf, "profili.json") }

func (a Ambiente) carica() (Registro, error) {
	var r Registro
	b, err := os.ReadFile(a.registro())
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, errf("%s non è leggibile: %w", a.registro(), err)
	}
	return r, nil
}

func (a Ambiente) salva(r Registro) error { return scriviJSON(a.registro(), r) }

// modifica legge il registro, lo fa cambiare a f e lo salva, senza che nel frattempo lo cambi un
// altro AccountFence: finestra e riga di comando possono essere aperte insieme. Se f dà errore non
// si salva niente. Chi legge soltanto non aspetta: il file viene sempre sostituito intero.
func (a Ambiente) modifica(f func(*Registro) error) error {
	if err := os.MkdirAll(a.Conf, 0o700); err != nil {
		return err
	}
	// Il blocco sta su un file a parte, perché quello del registro viene sostituito a ogni modifica.
	// Lo toglie il sistema quando il file si chiude, anche se il programma viene interrotto.
	blocco, err := os.OpenFile(filepath.Join(a.Conf, "profili.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = blocco.Close() }()
	for inizio := time.Now(); !bloccaFile(blocco); time.Sleep(20 * time.Millisecond) {
		if time.Since(inizio) > attesaBlocco {
			return errf("un altro AccountFence sta modificando i profili: riprova fra poco")
		}
	}
	r, err := a.carica()
	if err != nil {
		return err
	}
	if err := f(&r); err != nil {
		return err
	}
	return a.salva(r)
}

// attesaBlocco: una modifica dura pochi millisecondi, anche quando crea delle cartelle.
var attesaBlocco = 10 * time.Second

func scriviJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return scriviFile(path, append(b, '\n'), 0o600)
}

// scriviFile sostituisce il file in un colpo solo: un'interruzione non lo lascia a metà. Un file
// che esiste già tiene i suoi permessi.
func scriviFile(path string, b []byte, permessi os.FileMode) error {
	if info, err := os.Stat(path); err == nil {
		permessi = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // dopo il Rename non c'è più: l'errore è atteso
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Chmod(permessi)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (r Registro) trova(id string) (int, error) {
	for i, p := range r.Profili {
		if p.ID == id || strings.EqualFold(p.Nome, id) {
			return i, nil
		}
	}
	return -1, errf("profilo %q inesistente", id)
}

func (a Ambiente) configDir(p Profilo) string {
	if p.Predefinito {
		return filepath.Join(a.Home, ".claude")
	}
	return filepath.Join(a.Dati, p.ID)
}

// fileAccount è il file in cui Claude scrive l'email dell'account collegato.
func (a Ambiente) fileAccount(p Profilo) string {
	if p.Predefinito {
		return filepath.Join(a.Home, ".claude.json")
	}
	return filepath.Join(a.Dati, p.ID, ".claude.json")
}

func (a Ambiente) emailCollegata(p Profilo) string {
	var d struct {
		OauthAccount struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"oauthAccount"`
	}
	b, err := os.ReadFile(a.fileAccount(p))
	if err != nil || json.Unmarshal(b, &d) != nil {
		return ""
	}
	return d.OauthAccount.EmailAddress
}

var (
	reEmail   = regexp.MustCompile(`^[^\s@"'<>]+@[^\s@"'<>]+\.[^\s@"'<>]+$`)
	reColore  = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	reNonSlug = regexp.MustCompile(`[^a-z0-9]+`)
)

func (a Ambiente) nuovoID(r Registro, nome string) string {
	base := strings.Trim(reNonSlug.ReplaceAllString(strings.ToLower(nome), "-"), "-")
	if base == "" {
		base = "profilo"
	}
	id := base
	for n := 2; ; n++ {
		_, err := r.trova(id)
		// La cartella di un profilo tolto resta sul disco: non va riusata per un altro account.
		_, errDir := os.Stat(filepath.Join(a.Dati, id))
		if err != nil && errDir != nil {
			return id
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
}

// normalizza rende confrontabili due percorsi: su Windows e Mac le maiuscole non contano.
func normalizza(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS != "linux" {
		p = strings.ToLower(filepath.ToSlash(p))
	}
	return p
}

// dentro dice se figlio è uguale a padre o sta al suo interno.
func dentro(figlio, padre string) bool {
	f, p := normalizza(figlio), normalizza(padre)
	return f == p || strings.HasPrefix(f, strings.TrimSuffix(p, "/")+"/")
}

func sovrapposte(a, b string) bool { return dentro(a, b) || dentro(b, a) }

func (a Ambiente) espandi(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		p = filepath.Join(a.Home, p[1:])
	}
	if !filepath.IsAbs(p) {
		return "", errf("%q: serve un percorso completo", p)
	}
	return filepath.Clean(p), nil
}

// controllaCartella risolve la cartella (creandola se manca) e rifiuta quelle che renderebbero
// ambigua la separazione.
func (a Ambiente) controllaCartella(r Registro, id, cartella string) (string, error) {
	c, err := a.espandi(cartella)
	if err != nil {
		return "", err
	}
	if err := a.cartellaLibera(r, id, c); err != nil {
		return "", err
	}
	if err := os.MkdirAll(c, 0o755); err != nil {
		return "", err
	}
	vera, err := filepath.EvalSymlinks(c)
	if err != nil {
		return "", err
	}
	vera = nomeVero(vera)
	return vera, a.cartellaLibera(r, id, vera)
}

func (a Ambiente) cartellaLibera(r Registro, id, c string) error {
	if dentro(a.Home, c) {
		return errf("%s è troppo ampia: scegli una cartella di progetti", c)
	}
	for _, x := range []string{a.Conf, filepath.Dir(a.Dati), filepath.Join(a.Home, ".claude"), filepath.Join(a.Home, ".local"), filepath.Join(a.Home, "Library")} {
		if sovrapposte(c, x) {
			return errf("%s è riservata", c)
		}
	}
	for _, p := range r.Profili {
		if p.ID == id {
			continue
		}
		for _, x := range p.Cartelle {
			if sovrapposte(c, x) {
				return errf("%s si sovrappone a %s, del profilo %s", c, x, p.Nome)
			}
		}
	}
	return nil
}

// imposta crea (id vuoto) o modifica un profilo e lo restituisce.
func (a Ambiente) imposta(p Profilo) (Profilo, error) {
	err := a.modifica(func(r *Registro) (err error) {
		p, err = a.applica(r, p)
		return err
	})
	return p, err
}

// applica fa a r la modifica di imposta, senza salvare.
func (a Ambiente) applica(r *Registro, p Profilo) (Profilo, error) {
	var err error
	p.Nome, p.Email = strings.TrimSpace(p.Nome), strings.TrimSpace(p.Email)
	// Nome ed email finiscono nel terminale (status line, messaggi): niente caratteri di controllo.
	if p.Nome == "" || utf8.RuneCountInString(p.Nome) > 40 || strings.ContainsFunc(p.Nome, unicode.IsControl) {
		return p, errf("serve un nome, di 40 caratteri al massimo")
	}
	if !reEmail.MatchString(p.Email) || strings.ContainsFunc(p.Email, unicode.IsControl) {
		return p, errf("l'email dell'account non è valida")
	}
	if !reColore.MatchString(p.Colore) {
		p.Colore = "#3b82f6"
	}
	pos := -1
	if p.ID != "" {
		if pos, err = r.trova(p.ID); err != nil {
			return p, err
		}
		// Cambiare la cartella di configurazione scollegherebbe la cronologia.
		p.ID, p.Predefinito = r.Profili[pos].ID, r.Profili[pos].Predefinito
	} else {
		p.ID = a.nuovoID(*r, p.Nome)
	}
	for i, x := range r.Profili {
		if i == pos {
			continue
		}
		if strings.EqualFold(x.Nome, p.Nome) || strings.EqualFold(x.ID, p.Nome) {
			return p, errf("esiste già un profilo %q", x.Nome)
		}
		if p.Predefinito && x.Predefinito {
			return p, errf("l'account già presente in ~/.claude è del profilo %q", x.Nome)
		}
	}
	var cartelle []string
	for _, c := range p.Cartelle {
		if strings.TrimSpace(c) == "" {
			continue
		}
		v, err := a.controllaCartella(*r, p.ID, c)
		if err != nil {
			return p, err
		}
		doppia := false
		for _, x := range cartelle {
			doppia = doppia || normalizza(x) == normalizza(v)
		}
		if !doppia {
			cartelle = append(cartelle, v)
		}
	}
	if len(cartelle) == 0 {
		return p, errf("serve almeno una cartella di lavoro")
	}
	p.Cartelle = cartelle
	if err := os.MkdirAll(a.configDir(p), 0o700); err != nil {
		return p, err
	}
	if pos >= 0 {
		r.Profili[pos] = p
	} else {
		r.Profili = append(r.Profili, p)
	}
	return p, nil
}

// impostaTutti crea i profili della procedura guidata: tutti o nessuno. In caso di errore dice quale
// profilo va corretto.
func (a Ambiente) impostaTutti(nuovi []Profilo) (int, error) {
	if len(nuovi) == 0 {
		return 0, errf("serve almeno un account")
	}
	indice := 0
	err := a.modifica(func(r *Registro) error {
		var creati []Profilo
		for i, p := range nuovi {
			var err error
			p.ID = ""
			for _, x := range creati {
				// Un'email uguale è quasi sempre una svista: due profili, stesso account.
				if err == nil && strings.EqualFold(strings.TrimSpace(p.Email), x.Email) {
					err = errf("%s è già l'email di %s", x.Email, x.Nome)
				}
			}
			if err == nil {
				p, err = a.applica(r, p)
			}
			if err != nil {
				for _, x := range creati {
					if !x.Predefinito {
						_ = os.Remove(a.configDir(x)) // riesce solo se è ancora vuota
					}
				}
				indice = i
				return err // il registro non viene salvato
			}
			creati = append(creati, p)
		}
		return nil
	})
	return indice, err
}

// togli cancella il profilo dall'elenco. Cronologia, login e progetti restano sul disco.
func (a Ambiente) togli(id string) error {
	return a.modifica(func(r *Registro) error {
		i, err := r.trova(id)
		if err != nil {
			return err
		}
		r.Profili = append(r.Profili[:i], r.Profili[i+1:]...)
		return nil
	})
}

// vietati elenca ciò che il profilo non deve vedere: cartelle e configurazione degli altri account.
// La cartella Dati è trattata a parte (vedi argomentiBwrap), perché contiene anche la sua.
func (a Ambiente) vietati(r Registro, p Profilo) []string {
	var v []string
	for _, x := range r.Profili {
		if x.ID != p.ID {
			v = append(v, x.Cartelle...)
		}
	}
	if !p.Predefinito {
		// Anche se nessun profilo lo usa, ~/.claude appartiene comunque a un altro account.
		for _, x := range []string{filepath.Join(a.Home, ".claude"), filepath.Join(a.Home, ".claude.json")} {
			v = append(v, x)
			// Chi tiene la configurazione fra i dotfile ha qui un link: va nascosto anche il file vero,
			// che altrimenti resterebbe leggibile dal suo percorso.
			if vero, err := filepath.EvalSymlinks(x); err == nil && normalizza(vero) != normalizza(x) {
				v = append(v, vero)
			}
		}
	}
	return v
}

// configAltrui elenca le configurazioni degli altri profili, compresi quelli tolti dall'elenco.
func (a Ambiente) configAltrui(p Profilo) []string {
	var v []string
	voci, _ := os.ReadDir(a.Dati)
	for _, e := range voci {
		if p.Predefinito || e.Name() != p.ID {
			v = append(v, filepath.Join(a.Dati, e.Name()))
		}
	}
	return v
}

// proprietario restituisce il profilo a cui appartiene una cartella, se c'è.
func (r Registro) proprietario(dir string) *Profilo {
	for i, p := range r.Profili {
		for _, c := range p.Cartelle {
			if dentro(dir, c) {
				return &r.Profili[i]
			}
		}
	}
	return nil
}
