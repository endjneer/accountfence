package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const varProfilo = "ACCOUNTFENCE_ID"

// Queste variabili farebbero usare a Claude un account diverso da quello del profilo.
var varAccount = []string{
	"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "ANTHROPIC_CUSTOM_HEADERS",
	"ANTHROPIC_PROFILE", "ANTHROPIC_FEDERATION_RULE_ID", "ANTHROPIC_ORGANIZATION_ID",
	"CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CODE_OAUTH_REFRESH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR",
	"CLAUDE_CODE_API_KEY_FILE_DESCRIPTOR",
	"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
	"CLAUDE_CONFIG_DIR", "CLAUDECODE", varProfilo,
}

func (a Ambiente) variabili(p Profilo, base []string) []string {
	var env []string
	for _, kv := range base {
		nome, _, _ := strings.Cut(kv, "=")
		tolta := p.GitHub && (strings.EqualFold(nome, "GH_TOKEN") || strings.EqualFold(nome, "GITHUB_TOKEN") || strings.EqualFold(nome, "GH_CONFIG_DIR"))
		for _, v := range varAccount {
			tolta = tolta || strings.EqualFold(nome, v)
		}
		if !tolta {
			env = append(env, kv)
		}
	}
	env = append(env, varProfilo+"="+p.ID)
	if !p.Predefinito {
		env = append(env, "CLAUDE_CONFIG_DIR="+a.configDir(p))
	}
	if p.GitHub {
		env = append(env, "GH_CONFIG_DIR="+filepath.Join(a.configDir(p), "gh"))
	}
	return env
}

func trovaClaude(home string) (string, error) {
	nome := "claude"
	if runtime.GOOS == "windows" {
		nome = "claude.exe"
	}
	b := filepath.Join(home, ".local", "bin", nome)
	if _, err := os.Stat(b); err == nil {
		return b, nil
	}
	if b, err := exec.LookPath("claude"); err == nil {
		return b, nil
	}
	// Le app aperte dal Finder non vedono il PATH del terminale.
	for _, b := range []string{"/opt/homebrew/bin/claude", "/usr/local/bin/claude"} {
		if runtime.GOOS == "darwin" && esiste(b) {
			return b, nil
		}
	}
	return "", errf("Claude Code non è installato: vedi https://code.claude.com/docs/en/setup")
}

func trovaGitBash() string {
	if p := os.Getenv("CLAUDE_CODE_GIT_BASH_PATH"); p != "" {
		return p
	}
	for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
		for _, sub := range []string{`Git\bin\bash.exe`, `Programs\Git\bin\bash.exe`} {
			p := filepath.Join(os.Getenv(v), sub)
			if _, err := os.Stat(p); err == nil && os.Getenv(v) != "" {
				return p
			}
		}
	}
	return ""
}

// impostazioni genera il file per "claude --settings": guardia, status line e, su Windows, divieti.
// Si somma alle impostazioni del profilo, che non vengono modificate.
func (a Ambiente) impostazioni(r Registro, p Profilo, altre string) (string, error) {
	base, err := leggiSettings(altre)
	if err != nil {
		return "", err
	}
	exe, err := eseguibile()
	if err != nil {
		return "", err
	}
	exe = filepath.ToSlash(exe)
	hook := func(cmd string) []any {
		return []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": exe, "args": []any{cmd}, "timeout": 30}}}}
	}
	hooks := map[string]any{"SessionStart": hook("guardia"), "UserPromptSubmit": hook("guardia")}
	stato := `"` + exe + `" stato`
	s := map[string]any{"hooks": hooks}
	if runtime.GOOS == "windows" {
		hooks["PreToolUse"] = hook("filtro")
		if trovaGitBash() == "" {
			stato = "& " + stato
		}
		var deny []any
		for _, v := range append(a.vietati(r, p), a.configAltrui(p)...) {
			// C:\Users\x -> //c/Users/x, la forma richiesta dalle regole di Claude Code.
			u := filepath.ToSlash(v)
			if len(u) < 3 || u[1] != ':' {
				continue
			}
			u = "//" + strings.ToLower(u[:1]) + u[2:]
			for _, t := range []string{"Read", "Edit"} {
				deny = append(deny, t+"("+u+")", t+"("+u+"/**)")
			}
		}
		// Senza sandbox, registro e hook vanno almeno protetti dalle modifiche di Claude.
		if u := filepath.ToSlash(a.Conf); len(u) >= 3 && u[1] == ':' {
			u = "//" + strings.ToLower(u[:1]) + u[2:]
			deny = append(deny, "Edit("+u+")", "Edit("+u+"/**)")
		}
		s["permissions"] = map[string]any{"deny": deny}
	}
	s["statusLine"] = map[string]any{"type": "command", "command": stato}
	unisci(base, s)
	// Con impostazioni in più il file è diverso per ogni avvio: il nome dipende dal contenuto.
	nome := "claude-" + p.ID
	if altre != "" {
		b, err := json.Marshal(base)
		if err != nil {
			return "", err
		}
		nome += fmt.Sprintf("-%x", sha256.Sum256(b))[:13]
	}
	f := filepath.Join(a.Conf, nome+".json")
	a.pulisciImpostazioni()
	return f, scriviJSON(f, base)
}

var reImpostazioniVecchie = regexp.MustCompile(`^claude-.+-[0-9a-f]{12}\.json$`)

// pulisciImpostazioni toglie i file generati per un singolo avvio e non più usati da un mese.
// Vengono riscritti a ogni avvio, quindi una sessione aperta dopo ha comunque il suo.
func (a Ambiente) pulisciImpostazioni() {
	voci, _ := os.ReadDir(a.Conf)
	for _, v := range voci {
		if i, err := v.Info(); err == nil && reImpostazioniVecchie.MatchString(v.Name()) && time.Since(i.ModTime()) > 30*24*time.Hour {
			_ = os.Remove(filepath.Join(a.Conf, v.Name())) // al prossimo avvio si riprova
		}
	}
}

func esiste(p string) bool { _, err := os.Stat(p); return err == nil }

// argomentiBwrap costruisce la sandbox Linux: tutto resta com'è, tranne ciò che è degli altri account.
func (a Ambiente) argomentiBwrap(r Registro, p Profilo) []string {
	args := []string{"--die-with-parent", "--dev-bind", "/", "/"}
	fatti := map[string]bool{}
	for _, v := range a.vietati(r, p) {
		// bubblewrap non monta sopra un link: si nasconde ciò a cui punta.
		if vero, err := filepath.EvalSymlinks(v); err == nil {
			v = vero
		}
		if fatti[v] {
			continue
		}
		fatti[v] = true
		info, err := os.Stat(v)
		switch {
		case err != nil:
		case info.IsDir():
			args = append(args, "--perms", "0000", "--tmpfs", v, "--remount-ro", v)
		default:
			args = append(args, "--ro-bind", "/dev/null", v)
		}
	}
	// Si maschera la cartella intera, così restano fuori anche i profili creati in seguito.
	if esiste(a.Dati) {
		args = append(args, "--perms", "0700", "--tmpfs", a.Dati)
		if !p.Predefinito {
			args = append(args, "--bind", a.configDir(p), a.configDir(p))
		}
		args = append(args, "--remount-ro", a.Dati)
	}
	return append(args, "--ro-bind", a.Conf, a.Conf)
}

// comando prepara l'esecuzione di un programma dentro il profilo.
func (a Ambiente) comando(r Registro, p Profilo, argv []string) (*exec.Cmd, error) {
	switch runtime.GOOS {
	case "linux":
		bwrap, err := exec.LookPath("bwrap")
		if err != nil {
			return nil, errf("manca bubblewrap, che tiene separati gli account: sudo apt install bubblewrap (o il pacchetto della tua distribuzione)")
		}
		argv = append(append(append([]string{bwrap}, a.argomentiBwrap(r, p)...), "--"), argv...)
	case "darwin":
		argv = append([]string{sandboxExec, "-p", a.profiloMac(r, p)}, argv...)
	case "windows":
	default:
		return nil, errf("sistema non supportato")
	}
	c := exec.Command(argv[0], argv[1:]...)
	c.Env = a.variabili(p, os.Environ())
	return c, nil
}

func esegui(c *exec.Cmd) int {
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	// Ctrl+C arriva già a Claude dal terminale: qui va solo ignorato. La richiesta di chiusura di
	// VS Code invece arriva solo a noi e va passata a Claude, che così salva la sessione.
	segnali := make(chan os.Signal, 4)
	signal.Notify(segnali, os.Interrupt, syscall.SIGTERM)
	err := c.Start()
	if err == nil {
		go func() {
			for s := range segnali {
				if s == syscall.SIGTERM {
					_ = c.Process.Signal(s) // se è già finito non c'è niente da fare
				}
			}
		}()
		err = c.Wait()
	}
	var e *exec.ExitError
	if errors.As(err, &e) {
		if e.ExitCode() < 0 {
			return 1
		}
		return e.ExitCode()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Errore:", err)
		return 1
	}
	return 0
}

// provaSandbox controlla che bubblewrap funzioni davvero su questo sistema.
func provaSandbox() error {
	switch runtime.GOOS {
	case "darwin":
		if out, err := exec.Command(sandboxExec, "-p", "(version 1)(allow default)", "/usr/bin/true").CombinedOutput(); err != nil {
			return errf("la sandbox di macOS non parte: %s", strings.TrimSpace(string(out)))
		}
		return nil
	case "windows":
		return nil
	}
	b, err := exec.LookPath("bwrap")
	if err != nil {
		return errf("manca bubblewrap: sudo apt install bubblewrap")
	}
	out, err := exec.Command(b, "--dev-bind", "/", "/", "true").CombinedOutput()
	if err != nil {
		return errf("bubblewrap non può isolare i programmi su questo sistema (%s). Vedi il README, alla voce sulla sandbox", strings.TrimSpace(string(out)))
	}
	return nil
}

// emailVera legge l'account dal file di Claude o, subito dopo il login, lo chiede a Claude.
func (a Ambiente) emailVera(r Registro, p Profilo) string {
	if e := a.emailCollegata(p); e != "" {
		return e
	}
	bin, err := trovaClaude(a.Home)
	if err != nil {
		return ""
	}
	ctx, annulla := context.WithTimeout(context.Background(), 15*time.Second)
	defer annulla()
	c := exec.CommandContext(ctx, bin, "auth", "status")
	c.Env = a.variabili(p, os.Environ())
	nascondi(c)
	var d struct {
		Email string `json:"email"`
	}
	// Senza una risposta leggibile l'email resta vuota, cioè "non collegato".
	if out, err := c.Output(); err == nil {
		_ = json.Unmarshal(out, &d)
	}
	return d.Email
}

// Sottocomandi che non aprono una sessione: non accettano --settings e servono anche senza login.
var servizio = map[string]bool{"auth": true, "update": true, "doctor": true, "install": true, "mcp": true, "plugin": true,
	"-v": true, "--version": true, "-h": true, "--help": true}

func diServizio(args []string) bool {
	// L'estensione di VS Code antepone delle opzioni: --setting-sources user workspace-trust.
	for i := range args {
		if args[i] == "workspace-trust" && i > 0 && args[0] == "--setting-sources" {
			return true
		}
	}
	return len(args) > 0 && (servizio[args[0]] || args[0] == "workspace-trust")
}

func (a Ambiente) avvia(id string, indice int, args []string) (int, error) {
	r, err := a.carica()
	if err != nil {
		return 1, err
	}
	i, err := r.trova(id)
	if err != nil {
		return 1, err
	}
	p := r.Profili[i]
	bin, err := trovaClaude(a.Home)
	if err != nil {
		return 1, err
	}
	if indice >= 0 {
		if indice >= len(p.Cartelle) {
			return 1, errf("cartella inesistente")
		}
		if err := os.Chdir(p.Cartelle[indice]); err != nil {
			return 1, err
		}
	}
	return a.sessione(r, p, []string{bin}, args)
}

// sessione avvia argv dentro il profilo, dopo aver controllato cartella e account.
func (a Ambiente) sessione(r Registro, p Profilo, argv, args []string) (int, error) {
	if err := provaSandbox(); err != nil {
		return 1, err
	}
	dir, err := os.Getwd()
	if err != nil {
		return 1, err
	}
	if v, err := filepath.EvalSymlinks(dir); err == nil {
		dir = v
	}
	if !diServizio(args) {
		if x := r.proprietario(dir); x != nil && x.ID != p.ID {
			return 1, errf("%s è del profilo %s, non di %s", dir, x.Nome, p.Nome)
		} else if x == nil {
			fmt.Fprintf(os.Stderr, "Nota: %s non è assegnata a nessun profilo, quindi la vedono tutti gli account.\n", dir)
		}
		if e := a.emailVera(r, p); !strings.EqualFold(e, p.Email) {
			return 1, errors.New(messaggioAccount(p, e))
		}
		var altre string
		args, altre = estraiSettings(args)
		f, err := a.impostazioni(r, p, altre)
		if err != nil {
			return 1, err
		}
		argv = append(argv, "--settings", f)
	}
	c, err := a.comando(r, p, append(argv, args...))
	if err != nil {
		return 1, err
	}
	return esegui(c), nil
}

func (a Ambiente) login(id string) (int, error) {
	r, err := a.carica()
	if err != nil {
		return 1, err
	}
	i, err := r.trova(id)
	if err != nil {
		return 1, err
	}
	p := r.Profili[i]
	fmt.Print(tr("Login del profilo %s.\nNel browser controlla che l'account aperto su claude.ai sia %s: se è un altro, copia il link\nin una finestra anonima o in un altro profilo del browser.\n\n", p.Nome, p.Email))
	if n, err := a.avvia(p.ID, -1, []string{"auth", "login", "--email", p.Email}); err != nil || n != 0 {
		return n, err
	}
	if e := a.emailVera(r, p); !strings.EqualFold(e, p.Email) {
		return 1, errors.New(messaggioAccount(p, e))
	}
	fmt.Print(tr("\nFatto: %s è collegato a %s.\n", p.Nome, p.Email))
	return 0, nil
}

func messaggioAccount(p Profilo, trovata string) string {
	if trovata == "" {
		return tr("Il profilo %s non è collegato. Fai il login con: accountfence login %s", p.Nome, p.ID)
	}
	return tr("Il profilo %s è collegato a %s invece che a %s. Rifai il login con: accountfence login %s", p.Nome, trovata, p.Email, p.ID)
}
