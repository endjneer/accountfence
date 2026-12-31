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
)

const chiaveVSCode = "claudeCode.claudeProcessWrapper"

// L'impostazione di VS Code accetta solo un percorso, senza argomenti: a questo nome il programma
// si comporta da intermediario per l'estensione.
const nomeVSCode = "accountfence-vscode"

func avviatoDaVSCode(arg0 string) bool {
	return strings.TrimSuffix(strings.ToLower(filepath.Base(arg0)), ".exe") == nomeVSCode
}

// daVSCode avvia Claude per l'estensione, con il profilo a cui appartiene la cartella aperta.
func (a Ambiente) daVSCode(args []string) (int, error) {
	r, err := a.carica()
	if err != nil {
		return 1, err
	}
	dir, err := os.Getwd()
	if err != nil {
		return 1, err
	}
	if v, err := filepath.EvalSymlinks(dir); err == nil {
		dir = v
	}
	p := r.proprietario(dir)
	if p == nil {
		return 1, errf("%s non appartiene a nessun profilo: aggiungila a un profilo in AccountFence", dir)
	}
	// Il primo argomento è il Claude incluso nell'estensione, quando c'è.
	var argv []string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") && filepath.IsAbs(args[0]) {
		argv, args = args[:1:1], args[1:]
	} else {
		bin, err := trovaClaude(a.Home)
		if err != nil {
			return 1, err
		}
		argv = []string{bin}
	}
	a.collegaCronologia(*p, dir)
	return a.sessione(r, *p, argv, args)
}

var reSlug = regexp.MustCompile(`[^a-zA-Z0-9]`)

// collegaCronologia fa trovare all'estensione le conversazioni del profilo. L'elenco lo legge da
// sola in ~/.claude/projects/CARTELLA, qualunque sia il profilo: lì va un collegamento a quelle
// vere. Se c'è già una cartella, è la cronologia di un altro account e non si tocca.
func (a Ambiente) collegaCronologia(p Profilo, dir string) {
	nome := reSlug.ReplaceAllString(dir, "-")
	if len(nome) > 143 { // oltre, Claude Code accorcia il nome a modo suo
		return
	}
	link := filepath.Join(a.Home, ".claude", "projects", nome)
	vera := filepath.Join(a.configDir(p), "projects", nome)
	if t, err := os.Readlink(link); err == nil {
		if t == vera || !dentro(t, a.Dati) {
			return
		}
		_ = os.Remove(link) // la cartella è passata a un altro profilo
	} else if _, err := os.Lstat(link); err == nil {
		return
	}
	if p.Predefinito {
		return
	}
	// Un errore qui toglie solo l'elenco delle conversazioni passate: Claude parte lo stesso.
	if os.MkdirAll(vera, 0o700) == nil && os.MkdirAll(filepath.Dir(link), 0o700) == nil {
		_ = collegaCartella(vera, link)
	}
}

// estraiSettings toglie --settings dagli argomenti: va unito al nostro, perché ne vale uno solo.
func estraiSettings(args []string) (resto []string, valore string) {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--":
			return append(resto, args[i:]...), valore
		case args[i] == "--settings" && i+1 < len(args):
			i++
			valore = args[i]
		case strings.HasPrefix(args[i], "--settings="):
			valore = strings.TrimPrefix(args[i], "--settings=")
		default:
			resto = append(resto, args[i])
		}
	}
	return resto, valore
}

// unisci aggiunge a base le nostre impostazioni: gli elenchi si sommano, il resto lo decidiamo noi.
func unisci(base, nostre map[string]any) {
	for k, v := range nostre {
		switch n := v.(type) {
		case map[string]any:
			if b, ok := base[k].(map[string]any); ok {
				unisci(b, n)
				continue
			}
		case []any:
			if b, ok := base[k].([]any); ok {
				base[k] = append(b, n...)
				continue
			}
		}
		base[k] = v
	}
}

func leggiSettings(valore string) (map[string]any, error) {
	m := map[string]any{}
	if valore == "" {
		return m, nil
	}
	b := []byte(valore)
	if !strings.HasPrefix(strings.TrimSpace(valore), "{") {
		var err error
		if b, err = os.ReadFile(valore); err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, errf("--settings non è valido: %w", err)
	}
	return m, nil
}

// fileVSCode elenca i settings.json degli editor presenti. In WSL contano quelli del server remoto,
// perché l'estensione gira lì.
func (a Ambiente) fileVSCode() []string {
	var basi []string
	switch runtime.GOOS {
	case "windows":
		for _, n := range []string{"Code", "Code - Insiders", "VSCodium", "Cursor"} {
			basi = append(basi, filepath.Join(os.Getenv("APPDATA"), n, "User"))
		}
	default:
		conf := ".config"
		if runtime.GOOS == "darwin" {
			conf = "Library/Application Support"
		}
		for _, n := range []string{"Code", "Code - Insiders", "VSCodium", "Cursor"} {
			basi = append(basi, filepath.Join(a.Home, conf, n, "User"))
		}
		for _, n := range []string{".vscode-server", ".vscode-server-insiders", ".cursor-server"} {
			if esiste(filepath.Join(a.Home, n)) {
				basi = append(basi, filepath.Join(a.Home, n, "data", "Machine"))
			}
		}
	}
	var f []string
	for _, b := range basi {
		if esiste(b) || filepath.Base(b) == "Machine" {
			f = append(f, filepath.Join(b, "settings.json"))
		}
	}
	return f
}

func intermediario() (string, error) {
	exe, err := eseguibile()
	if err != nil {
		return "", err
	}
	n := filepath.Join(filepath.Dir(exe), nomeVSCode)
	if runtime.GOOS == "windows" {
		n += ".exe"
	}
	if !esiste(n) {
		return "", errf("manca %s: reinstalla AccountFence", n)
	}
	return n, nil
}

// vscode collega o scollega gli editor e restituisce i file cambiati.
func (a Ambiente) vscode(collega bool) ([]string, error) {
	valore := ""
	if collega {
		n, err := intermediario()
		if err != nil {
			return nil, err
		}
		valore = n
	}
	file := a.fileVSCode()
	if len(file) == 0 {
		return nil, errf("non trovo VS Code: aprilo almeno una volta (in WSL, con una cartella di WSL)")
	}
	var fatti []string
	for _, f := range file {
		// Un settings.json può essere un link (dotfiles): si modifica il file vero.
		if v, err := filepath.EvalSymlinks(f); err == nil {
			f = v
		}
		b, err := os.ReadFile(f)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fatti, err
		}
		nuovo, err := impostaChiave(string(b), chiaveVSCode, valore)
		if err != nil {
			return fatti, fmt.Errorf("%s: %w", f, err)
		}
		if nuovo == string(b) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			return fatti, err
		}
		if bak := f + ".bak-accountfence"; len(b) > 0 && !esiste(bak) {
			if err := os.WriteFile(bak, b, 0o600); err != nil {
				return fatti, err
			}
		}
		// Se la sostituzione non riesce (su Windows, file aperto da un altro programma) si riscrive
		// il file sul posto: la copia di riserva c'è già.
		if scriviFile(f, []byte(nuovo), 0o644) != nil {
			if err := os.WriteFile(f, []byte(nuovo), 0o644); err != nil {
				return fatti, err
			}
		}
		fatti = append(fatti, f)
	}
	return fatti, nil
}

// statoVSCode: "" se non c'è nessun editor, "si" se tutti passano dall'app, altrimenti "no".
func (a Ambiente) statoVSCode() string {
	file := a.fileVSCode()
	if len(file) == 0 {
		return ""
	}
	n, err := intermediario()
	if err != nil {
		return "no"
	}
	for _, f := range file {
		b, _ := os.ReadFile(f)
		if x, err := impostaChiave(string(b), chiaveVSCode, n); err != nil || x != string(b) {
			return "no"
		}
	}
	return "si"
}

// impostaChiave cambia una sola chiave di un settings.json, lasciando commenti e formattazione come
// sono. Valore vuoto = toglie la chiave.
func impostaChiave(t, chiave, valore string) (string, error) {
	vj, _ := json.Marshal(valore)
	riga := fmt.Sprintf("%q: %s", chiave, vj)
	rotto := errf("il file delle impostazioni non è valido: correggilo in VS Code e riprova")
	bom := len(t) - len(strings.TrimPrefix(t, "\ufeff"))
	i := saltaVuoti(t, bom)
	if i == len(t) {
		if valore == "" {
			return t, nil
		}
		// Dopo un commento lasciato aperto l'oggetto aggiunto finirebbe dentro il commento.
		if saltaVuoti(t+"{", bom) != len(t) {
			return t, rotto
		}
		return t + "{\n    " + riga + "\n}\n", nil
	}
	if t[i] != '{' {
		return t, rotto
	}
	inizio := i + 1
	virgola := -1 // virgola prima della voce corrente
	for i = saltaVuoti(t, inizio); i < len(t) && t[i] != '}'; i = saltaVuoti(t, i) {
		k := i
		f := fineValore(t, i)
		if t[i] != '"' || f < 0 {
			return t, rotto
		}
		var nome string
		if json.Unmarshal([]byte(t[i:f]), &nome) != nil {
			return t, rotto
		}
		if i = saltaVuoti(t, f); i >= len(t) || t[i] != ':' {
			return t, rotto
		}
		v := saltaVuoti(t, i+1)
		if f = fineValore(t, v); f < 0 {
			return t, rotto
		}
		i = saltaVuoti(t, f)
		if i >= len(t) || t[i] != ',' && t[i] != '}' {
			return t, rotto
		}
		if nome == chiave {
			switch {
			case valore != "":
				return t[:v] + string(vj) + t[f:], nil
			case t[i] == ',':
				return t[:k] + strings.TrimLeft(t[i+1:], " \t\r\n"), nil
			case virgola >= 0:
				return t[:virgola] + t[virgola+1:k] + t[f:], nil
			default:
				return t[:k] + t[f:], nil
			}
		}
		if t[i] == ',' {
			virgola = i
			i++
		}
	}
	if i >= len(t) {
		return t, rotto
	}
	if valore == "" {
		return t, nil
	}
	if saltaVuoti(t, inizio) == i { // oggetto vuoto
		return t[:inizio] + "\n    " + riga + "\n" + strings.TrimLeft(t[inizio:], " \t\r\n"), nil
	}
	return t[:inizio] + "\n    " + riga + "," + t[inizio:], nil
}

// saltaVuoti salta spazi e commenti.
func saltaVuoti(t string, i int) int {
	for i < len(t) {
		switch {
		case strings.ContainsRune(" \t\r\n", rune(t[i])):
			i++
		case strings.HasPrefix(t[i:], "//"):
			n := strings.IndexByte(t[i:], '\n')
			if n < 0 {
				return len(t)
			}
			i += n
		case strings.HasPrefix(t[i:], "/*"):
			n := strings.Index(t[i+2:], "*/")
			if n < 0 {
				return len(t)
			}
			i += n + 4
		default:
			return i
		}
	}
	return i
}

// fineValore restituisce la posizione dopo il valore JSON che inizia in i, o -1.
func fineValore(t string, i int) int {
	inizio, livello := i, 0
	for i < len(t) {
		switch c := t[i]; {
		case c == '"':
			for i++; i < len(t) && t[i] != '"'; i++ {
				if t[i] == '\\' {
					i++
				}
			}
			if i >= len(t) {
				return -1
			}
			i++
		case c == '{' || c == '[':
			livello++
			i++
		case c == '}' || c == ']':
			if livello == 0 {
				if i == inizio {
					return -1
				}
				return i
			}
			livello--
			i++
		case livello > 0 || c == '/':
			if j := saltaVuoti(t, i); j > i {
				i = j
				continue
			}
			i++
			continue
		case strings.ContainsRune(" \t\r\n,:", rune(c)):
			if i == inizio {
				return -1
			}
			return i
		default:
			i++
			continue
		}
		if livello == 0 {
			return i
		}
	}
	return -1
}
