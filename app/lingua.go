package main

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"
)

// I testi nel codice sono in italiano e fanno da chiave per la traduzione inglese.
// lingua vale "en" oppure "it"; il valore iniziale è l'italiano.
var lingua atomic.Value

func inInglese() bool { return lingua.Load() == "en" }

func tr(s string, args ...any) string {
	if e, ok := inglese[s]; ok && inInglese() {
		s = e
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

func errf(s string, args ...any) error {
	if e, ok := inglese[s]; ok && inInglese() {
		s = e
	}
	return fmt.Errorf(s, args...)
}

// daCodice riduce un codice come "it_IT.UTF-8" o "en-US,en;q=0.9" a una delle due lingue.
func daCodice(s string) string {
	if strings.HasPrefix(strings.ToLower(s), "it") {
		return "it"
	}
	return "en"
}

// scegliLingua: la scelta dell'utente, altrimenti quella del sistema.
func (a Ambiente) scegliLingua() {
	r, _ := a.carica()
	l := os.Getenv("ACCOUNTFENCE_LANG")
	if l == "" {
		l = r.Lingua
	}
	if l == "" {
		l = linguaSistema()
	}
	lingua.Store(daCodice(l))
}

func linguaDaEnv() string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if s := os.Getenv(v); s != "" {
			return s
		}
	}
	return ""
}

const aiutoInglese = `AccountFence %s: several Claude Code accounts on one computer, kept apart.

  accountfence                           open the window
  accountfence list                      profiles, accounts and folders
  accountfence add --name N --email E --folder F [--folder F2]
                   [--color #rrggbb] [--github] [--current]
  accountfence login PROFILE             sign in to the profile's account
  accountfence open PROFILE [arguments]  start Claude in the current folder
  accountfence remove PROFILE            take the profile off the list, without deleting its data
  accountfence vscode connect|disconnect make the VS Code extension use the profiles too
  accountfence check                     check that the accounts are kept apart

  --current   use the account already signed in at ~/.claude, with its history
  --github    separate gh login for this profile
`

// comandi inglesi e i corrispondenti italiani: valgono sempre entrambi.
var comandi = map[string]string{
	"list": "elenco", "add": "aggiungi", "open": "apri", "remove": "togli", "check": "verifica",
	"help": "aiuto", "version": "versione", "connect": "collega", "disconnect": "scollega",
}

func comandoItaliano(s string) string {
	if c, ok := comandi[s]; ok {
		return c
	}
	return s
}

var inglese = map[string]string{
	// avvio.go
	"Claude Code non è installato: vedi https://code.claude.com/docs/en/setup":                                               "Claude Code is not installed: see https://code.claude.com/docs/en/setup",
	"manca bubblewrap, che tiene separati gli account: sudo apt install bubblewrap (o il pacchetto della tua distribuzione)": "bubblewrap, which keeps the accounts apart, is missing: sudo apt install bubblewrap (or your distribution's package)",
	"sistema non supportato":                        "unsupported system",
	"la sandbox di macOS non parte: %s":             "the macOS sandbox does not start: %s",
	"manca bubblewrap: sudo apt install bubblewrap": "bubblewrap is missing: sudo apt install bubblewrap",
	"bubblewrap non può isolare i programmi su questo sistema (%s). Vedi il README, alla voce sulla sandbox": "bubblewrap cannot isolate programs on this system (%s). See the note about the sandbox in the README",
	"cartella inesistente":           "the folder does not exist",
	"%s è del profilo %s, non di %s": "%s belongs to the profile %s, not to %s",
	"Login del profilo %s.\nNel browser controlla che l'account aperto su claude.ai sia %s: se è un altro, copia il link\nin una finestra anonima o in un altro profilo del browser.\n\n": "Signing in to the profile %s.\nIn the browser, check that the account open on claude.ai is %s: if it is another one, copy the link\nto a private window or to another browser profile.\n\n",
	"\nFatto: %s è collegato a %s.\n":                                                           "\nDone: %s is signed in as %s.\n",
	"Il profilo %s non è collegato. Fai il login con: accountfence login %s":                    "The profile %s is not signed in. Sign in with: accountfence login %s",
	"Il profilo %s è collegato a %s invece che a %s. Rifai il login con: accountfence login %s": "The profile %s is signed in as %s instead of %s. Sign in again with: accountfence login %s",
	// finestra.go
	"Accesso negato. Riapri AccountFence.":  "Access denied. Reopen AccountFence.",
	"scelta non valida":                     "invalid choice",
	"Apri questo indirizzo nel browser: %s": "Open this address in your browser: %s",
	// guardia.go
	"questa sessione non appartiene a nessun profilo: riaprila da AccountFence":                                            "this session does not belong to any profile: reopen it from AccountFence",
	"questa sessione può leggere %s, che è di un altro account. Chiudila e riaprila da AccountFence":                       "this session can read %s, which belongs to another account. Close it and reopen it from AccountFence",
	"ACCOUNT SBAGLIATO: %s (atteso %s)":                                                                                    "WRONG ACCOUNT: %s (expected %s)",
	"richiesta non leggibile: %w":                                                                                          "unreadable request: %w",
	"%s appartiene a un altro account Claude e da qui non è accessibile, per scelta dell'utente: non cercare altre strade": "%s belongs to another Claude account and is off limits here by the user's choice: do not look for another way in",
	// main.go
	"\nPremi Invio per chiudere.":                        "\nPress Enter to close.",
	"manca il nome del profilo: accountfence %s PROFILO": "the profile name is missing: accountfence %s PROFILE",
	"da collegare":                            "not signed in",
	"collegato":                               "signed in",
	"ACCOUNT SBAGLIATO: %s":                   "WRONG ACCOUNT: %s",
	"nome del profilo":                        "profile name",
	"email dell'account Claude":               "email of the Claude account",
	"colore, come #3b82f6":                    "colour, such as #3b82f6",
	"login di gh separato":                    "separate gh login",
	"usa l'account già in ~/.claude":          "use the account already in ~/.claude",
	"cartella di lavoro (ripetibile)":         "project folder (repeatable)",
	"Creato. Adesso: accountfence login %s\n": "Created. Next: accountfence login %s\n",
	"Tolto dall'elenco. I file restano, ma le sue cartelle non sono più nascoste agli altri profili.": "Removed from the list. The files stay, but its folders are no longer hidden from the other profiles.",
	"indice non valido: %s":                                  "invalid index: %s",
	"argomento non previsto: %s":                             "unexpected argument: %s",
	"uso: accountfence vscode collega|scollega":              "usage: accountfence vscode connect|disconnect",
	"Modificato %s":                                          "Changed %s",
	"Fatto. In VS Code esegui \"Developer: Reload Window\".": "Done. In VS Code run \"Developer: Reload Window\".",
	// profili.go
	"%s non è leggibile: %w":                                            "%s cannot be read: %w",
	"profilo %q inesistente":                                            "there is no profile %q",
	"%q: serve un percorso completo":                                    "%q: a full path is needed",
	"%s è troppo ampia: scegli una cartella di progetti":                "%s is too broad: choose a folder with projects",
	"%s è riservata":                                                    "%s is reserved",
	"%s si sovrappone a %s, del profilo %s":                             "%s overlaps with %s, which belongs to %s",
	"serve un nome, di 40 caratteri al massimo":                         "a name is needed, 40 characters at most",
	"l'email dell'account non è valida":                                 "the account's email is not valid",
	"esiste già un profilo %q":                                          "there is already a profile %q",
	"l'account già presente in ~/.claude è del profilo %q":              "the account already in ~/.claude belongs to the profile %q",
	"serve almeno una cartella di lavoro":                               "at least one project folder is needed",
	"serve almeno un account":                                           "at least one account is needed",
	"%s è già l'email di %s":                                            "%s is already the email of %s",
	"un altro AccountFence sta modificando i profili: riprova fra poco": "another AccountFence is changing the profiles: try again in a moment",
	// sistema_*.go
	"non riesco ad aprire il terminale: %s":                         "cannot open the terminal: %s",
	"non trovo un terminale. Apri il tuo e scrivi: accountfence %s": "no terminal found. Open yours and type: accountfence %s",
	// verifica.go
	"non c'è ancora nessun profilo": "there are no profiles yet",
	"account: %s":                   "account: %s",
	"lavora in %s":                  "works in %s",
	"non riesce a scrivere in %s":   "cannot write in %s",
	"non vede %s":                   "cannot see %s",
	"PUÒ LEGGERE %s":                "CAN READ %s",
	"%d problemi":                   "problems found: %d",
	"\nTutto a posto.":              "\nAll good.",
	"\nSu Windows la separazione dei file si basa su regole e controlli, non su una sandbox: vedi il README.": "\nOn Windows files are kept apart by rules and checks, not by a sandbox: see the README.",
	// vscode.go
	"%s non appartiene a nessun profilo: aggiungila a un profilo in AccountFence": "%s does not belong to any profile: add it to one in AccountFence",
	"--settings non è valido: %w":                                                  "--settings is not valid: %w",
	"manca %s: reinstalla AccountFence":                                            "%s is missing: reinstall AccountFence",
	"non trovo VS Code: aprilo almeno una volta (in WSL, con una cartella di WSL)": "VS Code not found: open it at least once (on WSL, with a WSL folder)",
	"il file delle impostazioni non è valido: correggilo in VS Code e riprova":     "the settings file is not valid: fix it in VS Code and try again",
}
