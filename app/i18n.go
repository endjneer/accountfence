package main

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"
)

// Texts in the code are in English and are the keys of the Italian translation.
// language holds "en" or "it"; until it is set, English is used.
var language atomic.Value

func inItalian() bool { return language.Load() == "it" }

func tr(s string, args ...any) string {
	if t, ok := italian[s]; ok && inItalian() {
		s = t
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

func errf(s string, args ...any) error {
	if t, ok := italian[s]; ok && inItalian() {
		s = t
	}
	return fmt.Errorf(s, args...)
}

// fromCode reduces a code such as "it_IT.UTF-8" or "en-US,en;q=0.9" to one of the two languages.
func fromCode(s string) string {
	if strings.HasPrefix(strings.ToLower(s), "it") {
		return "it"
	}
	return "en"
}

// chooseLanguage: the user's choice, otherwise the system's.
func (a Environment) chooseLanguage() {
	r, _ := a.load()
	l := os.Getenv("ACCOUNTFENCE_LANG")
	if l == "" {
		l = r.Language
	}
	if l == "" {
		l = systemLanguage()
	}
	language.Store(fromCode(l))
}

func languageFromEnv() string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if s := os.Getenv(v); s != "" {
			return s
		}
	}
	return ""
}

const helpText = `AccountFence %s: several Claude Code accounts on one computer, kept apart.

  accountfence                           open the window
  accountfence list                      profiles, accounts and folders
  accountfence add --name N --email E --folder F [--folder F2]
                   [--color #rrggbb] [--github] [--current]
  accountfence login PROFILE             sign in to the profile's account
  accountfence open PROFILE [arguments]  start Claude in the current folder
  accountfence remove PROFILE            take the profile off the list, without deleting its data
  accountfence vscode connect|disconnect make the VS Code extension use the profiles too
  accountfence vscode open PROFILE       open its folder in VS Code
  accountfence check                     check that the accounts are kept apart

  --current   use the account already signed in at ~/.claude, with its history
  --github    separate gh login for this profile
`

const helpItalian = `AccountFence %s: più account Claude Code sullo stesso computer.

  accountfence                           apre la finestra
  accountfence elenco                    profili, account e cartelle
  accountfence aggiungi --nome N --email E --cartella C [--cartella C2]
                          [--colore #rrggbb] [--github] [--presente]
  accountfence login PROFILO             collega l'account del profilo
  accountfence apri PROFILO [argomenti]  avvia Claude nella cartella attuale
  accountfence togli PROFILO             toglie il profilo dall'elenco, senza cancellare i dati
  accountfence vscode collega|scollega   fa passare dai profili anche l'estensione di VS Code
  accountfence vscode apri PROFILO       apre la sua cartella in VS Code
  accountfence verifica                  controlla che gli account siano separati

  --presente  usa l'account già collegato in ~/.claude, con la sua cronologia
  --github    login di gh separato per questo profilo
`

// italianCommands maps the Italian spelling of commands and options to the English one. Both
// always work: the Italian ones were the only ones in the first versions, and settings files
// written by those versions still call "guardia", "filtro" and "stato".
var italianCommands = map[string]string{
	"elenco": "list", "aggiungi": "add", "apri": "open", "togli": "remove", "verifica": "check",
	"aiuto": "help", "versione": "version", "collega": "connect", "scollega": "disconnect",
	"finestra": "window", "guardia": "guard", "filtro": "filter", "stato": "status",
	"--pausa": "--pause", "--indice": "--index", "--senza-browser": "--no-browser",
}

func canonicalCommand(s string) string {
	if c, ok := italianCommands[s]; ok {
		return c
	}
	return s
}

var italian = map[string]string{
	// launch.go
	"Claude Code is not installed: see https://code.claude.com/docs/en/setup":                                              "Claude Code non è installato: vedi https://code.claude.com/docs/en/setup",
	"bubblewrap, which keeps the accounts apart, is missing: sudo apt install bubblewrap (or your distribution's package)": "manca bubblewrap, che tiene separati gli account: sudo apt install bubblewrap (o il pacchetto della tua distribuzione)",
	"%q has characters that cannot be saved in its name: rename it":                                                        "%q ha nel nome caratteri che non si possono salvare: rinominala",
	"Claude does not accept the settings given with --settings: with them it would not run the checks":                     "Claude non accetta le impostazioni date con --settings: con quelle non farebbe i controlli",
	"no account has this conversation":                   "nessun account ha questa conversazione",
	"unsupported system":                                 "sistema non supportato",
	"the macOS sandbox does not start: %s":               "la sandbox di macOS non parte: %s",
	"bubblewrap is missing: sudo apt install bubblewrap": "manca bubblewrap: sudo apt install bubblewrap",
	"bubblewrap cannot isolate programs on this system (%s). See the note about the sandbox in the README":                    "bubblewrap non può isolare i programmi su questo sistema (%s). Vedi il README, alla voce sulla sandbox",
	"bubblewrap does not finish: maybe a disk is not responding. Connect it again, or detach it":                              "bubblewrap non finisce: forse un disco non risponde. Ricollegalo, oppure scollegalo",
	"this is an old copy of AccountFence, in %s, which comes before the installed one: delete it and open AccountFence again": "questa è una vecchia copia di AccountFence, in %s, che si apre al posto di quella installata: cancellala e riapri AccountFence",
	"%s is in %s, which this account cannot see: install it again, or move it elsewhere":                                      "%s è in %s, che questo account non può vedere: installalo di nuovo, oppure spostalo altrove",
	"Error:": "Errore:",
	"Note: %s is not assigned to any profile, so every account can see it.\n":                                                    "Nota: %s non è assegnata a nessun profilo, quindi la vedono tutti gli account.\n",
	"Note: %s, which belongs to %s, is not there. If you moved it, every account can see it: choose it again in AccountFence.\n": "Nota: %s, che è di %s, non c'è. Se l'hai spostata la vedono tutti gli account: sceglila di nuovo in AccountFence.\n",
	"the folder does not exist":               "cartella inesistente",
	"%s belongs to the profile %s, not to %s": "%s è del profilo %s, non di %s",
	"Signing in to the profile %s.\nIn the browser, check that the account open on claude.ai is %s: if it is another one, copy the link\nto a private window or to another browser profile.\n\n": "Login del profilo %s.\nNel browser controlla che l'account aperto su claude.ai sia %s: se è un altro, copia il link\nin una finestra anonima o in un altro profilo del browser.\n\n",
	"\nDone: %s is signed in as %s.\n": "\nFatto: %s è collegato a %s.\n",
	"The profile %s is not signed in. Sign in from the AccountFence window, or with: accountfence login %s":                                                   "Il profilo %s non è collegato. Fai il login dalla finestra di AccountFence, oppure con: accountfence login %s",
	"the profile %s is signed in to another organization with the same email: %s. To go back, or to stay with this one, sign in again: accountfence login %s": "il profilo %s è collegato a un'altra organizzazione con la stessa email: %s. Per tornare indietro, o per restare con questa, rifai il login: accountfence login %s",
	"The profile %s is signed in as %s instead of %s. Sign in again from the AccountFence window, or with: accountfence login %s":                             "Il profilo %s è collegato a %s invece che a %s. Rifai il login dalla finestra di AccountFence, oppure con: accountfence login %s",
	// window.go
	"Access denied. Reopen AccountFence.":   "Accesso negato. Riapri AccountFence.",
	"invalid choice":                        "scelta non valida",
	"Open this address in your browser: %s": "Apri questo indirizzo nel browser: %s",
	// guard.go
	"the checks on this session do not finish: maybe a disk is not responding. Try again in a moment":                                                                                                                    "i controlli su questa sessione non finiscono: forse un disco non risponde. Riprova tra poco",
	"this session does not belong to any profile: reopen it from AccountFence":                                                                                                                                           "questa sessione non appartiene a nessun profilo: riaprila da AccountFence",
	"%s, in the settings of this folder, of the account or of your company, would make Claude use another account. Open the session again from AccountFence or, if that is not enough, take it out of the settings":      "%s, nelle impostazioni di questa cartella, dell'account o della tua azienda, farebbe usare a Claude un altro account. Riapri la sessione da AccountFence o, se non basta, toglila dalle impostazioni",
	"Note: with %s Claude does not run the checks at every message: look at the account with /status.\n":                                                                                                                 "Nota: con %s Claude non esegue i controlli a ogni messaggio: guarda l'account con /status.\n",
	"Note: Claude ignores %s, found in its settings: this session uses %s.\n":                                                                                                                                            "Nota: Claude ignora %s, nelle sue impostazioni: questa sessione usa %s.\n",
	"with %s Claude does not run AccountFence's checks, which on Windows are the only protection of the other accounts":                                                                                                  "con %s Claude non esegue i controlli di AccountFence, che su Windows sono l'unica protezione degli altri account",
	"Claude Code %d.%d.%d is too old: it can skip AccountFence's checks. Update it with: claude update (in VS Code, update the Claude Code extension)":                                                                   "Claude Code %d.%d.%d è troppo vecchio: può saltare i controlli di AccountFence. Aggiornalo con: claude update (in VS Code, aggiorna l'estensione Claude Code)",
	"this command is for you, not for Claude: use a terminal that was not opened by it":                                                                                                                                  "questo comando è per te, non per Claude: usa un terminale che non sia stato aperto da lui",
	"%s is on a network share: give the share a drive letter in Windows and choose the folder from there. For a folder of WSL, install AccountFence in WSL":                                                              "%s è su una condivisione di rete: assegna alla condivisione una lettera di unità in Windows e scegli la cartella da lì. Per una cartella di WSL, installa AccountFence in WSL",
	"this session can read %s, which belongs to another account. Close it and reopen it from AccountFence. If that is not enough, first end the sessions left in the background: accountfence open %s daemon stop --any": "questa sessione può leggere %s, che è di un altro account. Chiudila e riaprila da AccountFence. Se non basta, prima chiudi le sessioni rimaste in background: accountfence open %s daemon stop --any",
	"WRONG ACCOUNT: %s (expected %s)": "ACCOUNT SBAGLIATO: %s (atteso %s)",
	"unreadable request: %w":          "richiesta non leggibile: %w",
	"%s is off limits for this Claude account, by the user's choice: do not look for another way in": "%s non è accessibile da questo account Claude, per scelta dell'utente: non cercare altre strade",
	// main.go
	"\nPress Enter to close.":                              "\nPremi Invio per chiudere.",
	"the profile name is missing: accountfence %s PROFILE": "manca il nome del profilo: accountfence %s PROFILO",
	"not signed in":                                        "da collegare",
	"signed in":                                            "collegato",
	"WRONG ACCOUNT: %s":                                    "ACCOUNT SBAGLIATO: %s",
	"profile name":                                         "nome del profilo",
	"email of the Claude account":                          "email dell'account Claude",
	"colour, such as #3b82f6":                              "colore, come #3b82f6",
	"separate gh login":                                    "login di gh separato",
	"use the account already in ~/.claude":                 "usa l'account già in ~/.claude",
	"project folder (repeatable)":                          "cartella di lavoro (ripetibile)",
	"Created. Next: accountfence login %s\n":               "Creato. Adesso: accountfence login %s\n",
	"Removed from the list. The files stay, but its folders are no longer hidden from the other profiles.": "Tolto dall'elenco. I file restano, ma le sue cartelle non sono più nascoste agli altri profili.",
	"invalid index: %s":       "indice non valido: %s",
	"unexpected argument: %s": "argomento non previsto: %s",
	"usage: accountfence vscode connect|disconnect|open PROFILE": "uso: accountfence vscode collega|scollega|apri PROFILO",
	"Changed %s": "Modificato %s",
	"Done. In VS Code run \"Developer: Reload Window\".": "Fatto. In VS Code esegui \"Developer: Reload Window\".",
	// profiles.go
	"this account was changed from elsewhere in the meantime: press Cancel, then Edit again": "nel frattempo questo account è stato cambiato altrove: premi Annulla e poi di nuovo Modifica",
	"Note: %s did not exist and was created empty.\n":                                        "Nota: %s non esisteva ed è stata creata vuota.\n",
	"the accounts have changed in the meantime: try again":                                   "nel frattempo gli account sono cambiati: riprova",
	"%s cannot be read: %w. To have your accounts back, copy %s over it":                     "%s non è leggibile: %w. Per riavere i tuoi account copiaci sopra %s",
	"%q is not a valid id": "%q non è un id valido",
	"the list of accounts was written by a newer AccountFence: update this one":                     "l'elenco degli account è stato scritto da un AccountFence più recente: aggiorna questo",
	"use AccountFence without sudo: its files would become root's, and nothing would work any more": "usa AccountFence senza sudo: i suoi file diventerebbero di root e non funzionerebbe più nulla",
	"%s cannot be read: %w":                                                     "%s non è leggibile: %w",
	"there is no profile %q":                                                    "profilo %q inesistente",
	"%s does not answer: maybe its disk is not connected":                       "%s non risponde: forse il suo disco non è collegato",
	"%q: a full path is needed":                                                 "%q: serve un percorso completo",
	"%s is too broad: choose a folder with projects":                            "%s è troppo ampia: scegli una cartella di progetti",
	"%s is reserved":                                                            "%s è riservata",
	"%s overlaps with %s, which belongs to %s":                                  "%s si sovrappone a %s, del profilo %s",
	"a name is needed, 40 characters at most":                                   "serve un nome, di 40 caratteri al massimo",
	"the account's email is not valid":                                          "l'email dell'account non è valida",
	"%q was the first nickname of %s and still leads to it: choose another one": "%q è stato il primo nickname di %s e porta ancora a quell'account: scegline un altro",
	"there is already a profile %q":                                             "esiste già un profilo %q",
	"the account already in ~/.claude belongs to the profile %q":                "l'account già presente in ~/.claude è del profilo %q",
	"at least one project folder is needed":                                     "serve almeno una cartella di lavoro",
	"at least one account is needed":                                            "serve almeno un account",
	"%s is already the email of %s":                                             "%s è già l'email di %s",
	"another AccountFence is changing the profiles: try again in a moment":      "un altro AccountFence sta modificando i profili: riprova fra poco",
	// mac.go
	"drag AccountFence into the Applications folder first, then open it from there": "prima trascina AccountFence nella cartella Applicazioni, poi aprila da lì",
	// os_*.go
	"cannot open the terminal: %s":                            "non riesco ad aprire il terminale: %s",
	"no terminal found. Open yours and type: accountfence %s": "non trovo un terminale. Apri il tuo e scrivi: accountfence %s",
	// check.go
	"there are no profiles yet":               "non c'è ancora nessun profilo",
	"account: %s":                             "account: %s",
	"works in %s":                             "lavora in %s",
	"cannot write in %s":                      "non riesce a scrivere in %s",
	"Claude runs the checks at every message": "Claude esegue i controlli a ogni messaggio",
	"Claude does NOT run the checks at every message: the settings of your company may forbid it": "Claude NON esegue i controlli a ogni messaggio: forse lo vietano le impostazioni della tua azienda",
	"%s is not there. If you moved it, every account can see it: choose it again in AccountFence": "%s non c'è. Se l'hai spostata la vedono tutti gli account: sceglila di nuovo in AccountFence",
	"cannot see %s":      "non vede %s",
	"CAN READ %s":        "PUÒ LEGGERE %s",
	"problems found: %d": "%d problemi",
	"\nAll good.":        "\nTutto a posto.",
	"\nOn Windows files are kept apart by rules and checks, not by a sandbox: see the README.": "\nSu Windows la separazione dei file si basa su regole e controlli, non su una sandbox: vedi il README.",
	// vscode.go
	"connect VS Code first": "prima collega VS Code",
	"VS Code not found: open it yourself, then File > Open Folder > %s":                                          "VS Code non trovato: aprilo tu, poi File > Apri cartella > %s",
	"no folder is open in VS Code. Use File > Open Folder and pick a folder of one of your accounts, such as %s": "in VS Code non è aperta nessuna cartella. Usa File > Apri cartella e scegli una cartella di uno dei tuoi account, per esempio %s",
	"%s does not belong to any profile: add it to one in AccountFence":                                           "%s non appartiene a nessun profilo: aggiungila a un profilo in AccountFence",
	"--settings is not valid: %w":                                          "--settings non è valido: %w",
	"%s is missing: reinstall AccountFence":                                "manca %s: reinstalla AccountFence",
	"VS Code not found: open it at least once (on WSL, with a WSL folder)": "non trovo VS Code: aprilo almeno una volta (in WSL, con una cartella di WSL)",
	"the settings file is not valid: fix it in VS Code and try again":      "il file delle impostazioni non è valido: correggilo in VS Code e riprova",
}
