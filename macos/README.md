# Versione macOS

Due account Claude Code sullo stesso Mac, uno per utente macOS. **Il limite riguarda solo Claude:**
l'utente principale apre, modifica e cancella liberamente i file del secondo, da Finder, terminale
o editor. Il suo Claude invece non li può né leggere né scrivere.

| Chi | Home del principale | Home del secondo |
|---|---|---|
| Tu, come principale | sì | **sì, lettura e scrittura** |
| Claude del principale | sì | **no** |
| Tu, come secondo utente | no | sì |
| Claude del secondo utente | **no** | sì |

## Installazione

1. Copia `macos/config.env` in `macos/config.local.env` e scrivi lì nomi ed email dei due account.
2. Dal terminale dell'utente principale, con le sessioni Claude chiuse: `sudo bash macos/install.sh`
3. Segui i passi stampati alla fine: login in ciascun utente, poi `claude-separazione-verifica`.

Non sposta né cancella progetti, cronologia o login esistenti.

## Come funziona

- **`claude-isolato`** avvia il Claude del principale nella sandbox di macOS (`sandbox-exec`) con un solo divieto: la
  home dell'altro account. Vale anche per i comandi Bash e i server MCP lanciati da Claude.
- **Permessi (ACL)** sulla home del secondo utente: accesso pieno al principale, anche sui file
  futuri. Restano private `Library`, `.claude`, `.ssh` e `.gnupg`. Il resto (per esempio
  `.config/gh` o `.zsh_history`) è leggibile da te, ma non dal tuo Claude.
- **Il secondo utente** non ha bisogno della sandbox: la home del principale gli è chiusa (`700`).
- **Guardia**: a ogni messaggio un hook controlla che l'account sia quello giusto e che Claude non
  veda la home dell'altro. Se qualcosa non torna, il messaggio viene bloccato.

## Uso quotidiano

- **File del secondo utente:** in Finder, Cmd+Maiusc+G e `/Users/NOME`.
- **Lavorare con Claude su quei progetti:** passa al secondo utente con il cambio rapido utente.
- **Scrivania, Documenti e Download del secondo utente** sono protetti anche da macOS: per aprirli dai
  l'Accesso completo al disco (Privacy e sicurezza) all'app che usi, oppure tieni i progetti in una
  cartella diversa, come `~/Progetti`.
- **Copiare è meglio che spostare.** Un file spostato con `mv` o trascinato mantiene i permessi
  vecchi e il secondo utente potrebbe non poterlo usare. Rilanciare `install.sh` sistema tutto.
- **Quello che copi tu** da una home all'altra diventa visibile al Claude di quella home.

## VS Code e app desktop

- **VS Code (principale):** serve `"claudeCode.claudeProcessWrapper": "/usr/local/bin/claude-isolato"` nelle
  impostazioni. Senza, la guardia blocca i messaggi del principale.
- **App desktop di Claude:** non passa da `claude-isolato`, quindi per il principale la guardia
  blocca le sessioni locali di Claude Code. Usa terminale o VS Code.

## Limiti noti

- **Protegge dagli errori, non da chi vuole aggirarla.** Claude potrebbe per esempio far aprire un
  file a un'altra app, che gira fuori dalla sandbox.
- **Le cartelle comuni restano visibili a entrambi i Claude:** `/Users/Shared`, `/tmp`, dischi esterni.
- **Le sandbox non si annidano.** Dentro Claude non funzionano `/sandbox` e gli strumenti che ne
  creano una loro: per Swift serve `swift build --disable-sandbox`, per Chrome `--no-sandbox`; anche
  Homebrew (compilazione da sorgente), `xcodebuild`, Bazel e Nix possono fallire, e `sudo` può essere
  rifiutato. Riguarda solo il Claude del principale: quei comandi lanciali tu dal terminale.
- **Bash, fish e script** non passano dalla funzione di zsh: usa `/usr/local/bin/claude-isolato claude`.
- **Git più vecchio della 2.46** può rifiutare i repo dell'altro utente ("dubious ownership"): aggiungi il
  singolo repo con `git config --global --add safe.directory PERCORSO`.
- La home del principale diventa `700`: la sua cartella `Pubblica` non è più visibile agli altri utenti.
- **GitHub:** se lo stesso account GitHub è collegato in entrambi gli utenti, i repo sono visibili da
  tutti e due. La regola su `DENY_GITHUB_ORGS` ferma solo i comandi di Claude che nominano l'org.
- `sandbox-exec` è segnato come deprecato da Apple, ma è ancora presente in macOS.

## Disinstallazione

```bash
sudo rm /usr/local/bin/claude-account-check /usr/local/bin/claude-isolato \
        /usr/local/bin/claude-separazione-verifica /etc/claude-accounts \
        "/Library/Application Support/ClaudeCode/managed-settings.d/50-claude-separazione.json"
# togli il blocco "claude-separazione-account" da ~/.zshrc di entrambi gli utenti
# togli la nota "Isolamento fra account Claude" da ~/.claude/CLAUDE.md di entrambi
# permessi: sudo chmod -R -N /Users/NOME   (toglie tutte le ACL, anche quelle di macOS)
# git: togli da ~/.gitconfig di entrambi la riga safe.directory
# togli claudeCode.claudeProcessWrapper dalle impostazioni di VS Code
```
