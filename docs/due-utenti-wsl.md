# Due utenti Linux su WSL

> Per la maggior parte delle persone è meglio l'app [AccountFence](../README.it.md): più semplice,
> con quanti account vuoi e senza creare utenti. Questa è la strada con due utenti Linux separati, per
> chi vuole una home, un `gh` e un git distinti per ogni account. Le due cose non vanno usate insieme.

Due account Claude Code sullo stesso PC (Windows + WSL), separati davvero. Il lavoro fatto con un
account non deve mai finire nelle sessioni dell'altro: né in quelle locali né in quelle remote
(Remote Control, claude.ai/code, app sul telefono).

Negli esempi di questa pagina i due utenti si chiamano `mario` e `anna`:

| Utente Linux | Ruolo | Account Claude | Cartella |
|---|---|---|---|
| `mario` | principale, ha sudo | mario@example.com | `/home/mario` |
| `anna` | isolato, senza sudo | anna@example.com | `/home/anna` |

Su Windows, il Claude Code nativo (`C:\Users\mario\.claude`) è dell'account mario.

## Perché serve

- **Una sessione remota appartiene all'account collegato, non alla cartella.** Se lanci
  `/remote-control` in un progetto mario mentre Claude Code è collegato ad anna, la sessione
  compare su anna.
- **`/login` usa l'account già aperto nel browser.** Il link di login autorizza l'account claude.ai
  attivo in quel profilo Chrome. Se è quello sbagliato, la cartella si collega all'account sbagliato
  senza nessun avviso.
- **Con una sola `~/.claude` tutto si mescola:** cronologia, memoria, plugin, skill sincronizzate.

## Come funziona

Ogni rischio ha la sua difesa:

| Rischio | Difesa |
|---|---|
| Claude collegato all'account sbagliato | **Guardia account.** `claude` non parte, ogni prompt viene bloccato e la status line diventa rossa. L'email si legge da `~/.claude.json`; subito dopo il login, quando lì non c'è ancora, la si chiede a `claude auth status`. Su Linux: `/usr/local/bin/claude-account-check`, chiamato dalla funzione `claude()` in `.bashrc` e dagli hook in `/etc/claude-code/managed-settings.json` (di root, valgono per tutti gli utenti e non si scavalcano). Su Windows: `account-check.sh` con hook nel `settings.json`. |
| Cronologia, memoria e plugin condivisi | **Due utenti Linux**, ognuno con la sua `~/.claude`, il suo login, il suo `gh` e il suo git. |
| Il Claude dell'isolato legge i file del principale | Home del principale con permessi `750`: l'isolato non può nemmeno elencarla. In più una regola `Read(//home/mario/**)`. |
| Accesso da Windows alla home dell'isolato (Esplora risorse legge come principale) | Il principale è nel gruppo dell'isolato: **legge** la sua home (credenziali e cronologia Claude restano private, `600`/`700`) e **scrive solo** in `~/scambio`, che con le ACL è modificabile da entrambi (`SHARED_DIR`). Il Claude del principale **legge** `/home/anna` ma non ci scrive: regola di deny `Edit(//home/anna/**)` più una nota in `~/.claude/CLAUDE.md` del principale per le scritture via Bash. |
| ...o li legge da `C:`, o usa `wsl.exe -u mario` per cambiare utente | `/etc/wsl.conf` monta `C:` come proprietà del principale con `fmask=077,dmask=066`. Per l'isolato i file di `C:` sono illeggibili e non eseguibili (niente `wsl.exe`, `cmd.exe`, `powershell.exe`) e le cartelle non sono elencabili. Le può solo attraversare: così Claude Code trova "non esiste" per `C:\Program Files\ClaudeCode` e non segnala errori di impostazioni. |
| GitHub: il tuo account vede sia i repo anna sia l'org `org-privata` (mario) | Regola di deny `Bash(*org-privata*)` nel Claude dell'isolato; `gh` del principale senza gli account dell'isolato (`MAIN_GH_LOGOUT`); app GitHub di Claude **mai** installata su `org-privata` (passo manuale). |
| Il Claude dell'isolato prova a "riparare" i permessi negati | Nota in `~/.claude/CLAUDE.md` dell'isolato: i confini sono voluti, non va proposto di riaprirli. |
| Confondere le finestre | Profili di Windows Terminal colorati (mario blu, anna arancione) e status line con l'email. |

## Contenuto del repo

```
config.env                         modello di configurazione: copialo in config.local.env
install.sh                         parte Linux, da lanciare con sudo
lib/claude_data.py                 impostazioni, migrazione e pulizia dei dati di Claude
linux/claude-account-check         guardia account   -> /usr/local/bin
linux/claude-separazione-verifica  verifica          -> /usr/local/bin
linux/managed-settings.json        hook + status line -> /etc/claude-code
linux/bashrc-claude.sh             funzione claude() -> ~/.bashrc di entrambi
windows/install-windows.sh         parte Windows, da WSL come principale, senza sudo
windows/account-check.sh           guardia per il Claude di Windows (gira in Git Bash)
```

## Installazione su una macchina nuova

1. Copia `config.env` in `config.local.env` e compilalo. La parte "Solo per la migrazione" si può lasciare vuota.
2. Da un terminale del principale, **con tutte le sessioni Claude chiuse**:
   ```bash
   sudo bash install.sh
   bash windows/install-windows.sh
   ```
3. Da Windows (PowerShell): `wsl --shutdown`, poi riapri Windows Terminal.
4. Fai il login in ciascun utente (vedi sotto) e lancia `claude-separazione-verifica`.

## Migrazione da una home mista

Serve se finora tutto stava in `/home/mario`, con un solo login. Prima compila la seconda parte di
`config.local.env`.

```bash
sudo bash install.sh --migra --pulizia
```

Lo script si rifiuta di partire se c'è una sessione Claude aperta, compresa questa o una in VS Code.

**Sposta all'isolato** (stesso disco, quindi è un rinomina istantaneo):
- gli elementi in `MIGRATE_ITEMS` e i dati in `MIGRATE_DOTDIRS` (per esempio cache di modelli);
- i collegamenti di `~/.local/bin` che puntano a quei dati;
- di Claude: le cartelle di progetto con conversazioni e memoria, le righe di `history.jsonl` di quei progetti, le note di memoria della home che li nominano, le skill sincronizzate dell'account isolato e le chiavi di `settings.json` in `MOVE_SETTINGS_KEYS`.

**Copia** (resta anche al principale): `COPY_DOTDIRS` (configurazione `gh`, il Python di uv su cui si basano i venv...), `uv`, `uvx`, `gh`, plugin e skill di Claude, la versione di Claude Code.

**Corregge** i percorsi `/home/mario` → `/home/anna` nei venv Python (link al Python di uv, `activate`, script in `bin/`) e nelle conversazioni spostate. Non tocca i file tracciati da git: le citazioni rimaste (commenti, documentazione, log) vengono elencate.

**Pulisce il principale** (`--pulizia`):
- i temporanei di Claude (`paste-cache`, `shell-snapshots`, `session-env`, `cache`) e i backup di `.claude.json`;
- da `.claude.json`, i progetti spostati e il collegamento GitHub dell'altro account;
- il login, se era quello dell'isolato;
- le versioni vecchie di Claude Code;
- i residui della vecchia installazione npm, la cache npm e la cache pip.

Per vedere cosa farebbe con i dati di Claude senza toccare nulla:

```bash
source config.env; source config.local.env
python3 lib/claude_data.py migrate --dry-run --main-home /home/$MAIN_USER --iso-home /home/$ISOLATED_USER \
  --iso-email "$ISOLATED_EMAIL" --items "$MIGRATE_ITEMS" --copy-skills "$COPY_SKILLS" \
  --move-keys "$MOVE_SETTINGS_KEYS" --copy-memories "$COPY_HOME_MEMORIES"
```

(Stesso comando con `clean` al posto di `migrate` per la pulizia.)

## Dopo l'installazione: passi manuali

1. **`wsl --shutdown`** da Windows. Serve perché la chiusura di `C:` all'isolato valga.
2. **Due profili Chrome**, uno per account, ognuno collegato a claude.ai con il suo account e con la
   sua estensione Claude. Il link di login di Claude Code va aperto **solo** nel profilo giusto.
   L'isolato non può aprire il browser da solo: copia il link a mano.
3. **Login**, ognuno nel suo terminale:
   ```bash
   claude auth login --email mario@example.com                  # terminale mario
   claude auth login --email anna@example.com  # terminale anna
   ```
4. **Verifica**, in ciascun terminale: `claude-separazione-verifica`. Risultato atteso:
   ```
   Utente: anna (isolato)          Utente: mario (principale)
     ✓ account Claude: anna@example.com           ✓ account Claude: mario@example.com
     ✓ Claude Code 2.1.311                    ✓ Claude Code 2.1.311
     ✓ hook di controllo account installati   ✓ hook di controllo account installati
     ✓ /home/mario non leggibile             ✓ /home/anna leggibile, non scrivibile
     ✓ /mnt/c non leggibile                   ✓ cartelle scrivibili per lo scambio: scambio
     ✓ wsl.exe e cmd.exe non eseguibili
     ✓ file di C: non leggibili             Risultato: 5 ok, 0 problemi
     ✓ nessun avviso di Claude sulle impostazioni gestite di Windows
     ✓ venv ok: (uno per progetto con .venv)
   Risultato: 12 ok, 0 problemi
   ```
5. **claude.ai**, con l'account anna: apri l'elenco delle sessioni di Claude Code e di
   Remote Control ed elimina quelle nate da progetti mario.
6. **GitHub**: se colleghi GitHub all'account anna su claude.ai (per claude.ai/code), in
   github.com → Settings → Applications controlla che l'app di Claude **non** sia installata
   sull'org `org-privata`.

## Uso quotidiano

- **mario**: profilo "mario (WSL)" o il solito Ubuntu. VS Code va bene.
- **anna**: profilo "anna (WSL)" in Windows Terminal. Da un terminale mario
  anche `sudo -iu anna`.
- Pacchetti di sistema (`apt`): dal terminale mario, perché anna non ha sudo.
- **File da Windows:** in Esplora risorse apri `\\wsl.localhost\Ubuntu\home\anna`. Lì
  vedi e copi tutto; per **mettere** file (dataset, immagini...) usa la cartella `scambio`. Da lì
  anna li sposta dove servono.
- **File dal terminale mario:** `cp file /home/anna/scambio/`.
- In basso, nella status line, c'è sempre l'email dell'account in uso. Se è rossa, fermati.

## Un progetto nuovo

La parte a cui appartiene un progetto la decide **la cartella in cui sta**: non c'è niente da
configurare.

- **Progetto anna:** apri la scheda arancione, poi `git clone …` o `mkdir` nella home, `cd`, `claude`.
- **Progetto mario:** la stessa cosa dalla scheda blu.
- I repo di `org-privata` (mario) si clonano solo dalla scheda blu.

**Spostare un progetto che esiste già da mario ad anna:**
1. aggiungi il nome della cartella a `MIGRATE_ITEMS` in `config.local.env`;
2. chiudi le sessioni Claude;
3. lancia `sudo bash install.sh --migra`.

Lo script sposta la cartella, ripara i venv e porta con sé la cronologia Claude di quel progetto.
Quello che anna ha già (configurazioni, login di `gh`, skill) non viene toccato.
L'ultimo passo rimette in ordine i permessi di tutta la home di anna: con le cache dei
modelli può richiedere qualche minuto.

Nel verso opposto, da anna a mario, lo script non lo fa: si sposta a mano dalla scheda
blu con `sudo mv` e `sudo chown -R mario:mario`.

## Limiti noti

- **Non è una barriera contro chi la vuole aggirare apposta.** mario con sudo può leggere tutto,
  e così Windows. Protegge da errori e da un Claude che "esplora" la macchina.
- **Il principale legge la home dell'isolato e scrive in `scambio`**: serve per Esplora risorse.
  Quello che copi tu a mano in `scambio` arriva ad anna. Non metterci mai lavoro di mario.
- **Il Claude del principale legge i file di anna**: quello che
  legge finisce nelle sessioni dell'account mario. La separazione vale quindi in un verso solo:
  da mario ad anna non passa niente, da anna a mario sì, quando lo chiedi.
  Le scritture le ferma la regola su Edit/Write; per Bash c'è solo la nota in `CLAUDE.md`, più i
  permessi Linux (il principale scrive solo in `scambio` e nei file di anna scrivibili
  dal gruppo).
- **L'isolato può sapere se un percorso di `C:` esiste**, ma solo se ne conosce il nome esatto. Non
  può elencare cartelle né leggere file. È il prezzo per non avere l'avviso sulle impostazioni
  gestite di Windows a ogni avvio di Claude.
- **GitHub è separato solo a metà**: il tuo account è su entrambi i lati, quindi il `gh` di anna
  può tecnicamente leggere `org-privata`. La regola di deny ferma Claude, non `gh` usato a mano.
  Per una separazione completa serve un account GitHub dedicato a mario che diventi proprietario
  di `org-privata`, togliendo il tuo account dall'org.
- **VS Code Remote-WSL** apre solo l'utente predefinito della distro (mario). Per anna si
  usa il terminale. Se servisse VS Code anche lì, la strada è una distro WSL separata.
- Sul Claude di Windows la guardia blocca i messaggi, ma non può impedire un `/remote-control` dato
  prima del primo messaggio. La status line rossa e l'avviso all'avvio lo segnalano.

## Disinstallazione

```bash
sudo rm /usr/local/bin/claude-account-check /usr/local/bin/claude-separazione-verifica \
        /etc/claude-accounts /etc/claude-code/managed-settings.json
# togli il blocco "claude-separazione-account" da ~/.bashrc di entrambi gli utenti
# togli la sezione [automount] da /etc/wsl.conf, poi wsl --shutdown
# Windows: ripristina C:\Users\mario\.claude\settings.json.bak-separazione e cancella
#   %LOCALAPPDATA%\Microsoft\Windows Terminal\Fragments\claude-separazione
# Accesso da Windows: sudo gpasswd -d mario anna
# L'utente si rimuove con: sudo userdel -r anna   (cancella anche la sua home!)
```
