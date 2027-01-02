<a href="https://accountfence.dev/it.html">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/social-it-dark.png">
    <img src="docs/social-it.png" alt="AccountFence. Un computer, più account Claude Code, in mezzo un recinto." width="100%">
  </picture>
</a>

# <img src="docs/accountfence.svg" alt="" width="32" height="32"> AccountFence

[English](README.md) · **Italiano** · [accountfence.dev](https://accountfence.dev/it.html)

Usa più account Claude Code sullo stesso computer senza mescolarli. Per esempio uno di lavoro e uno
personale: ognuno ha il suo login, la sua cronologia, le sue impostazioni e le sue cartelle, e il Claude
di un account non vede i file dell'altro. Tu apri tutto come sempre: il limite vale solo per Claude.

Funziona su **Mac, Linux, WSL e Windows**, nel terminale e con l'estensione di Claude per VS Code. Una
procedura guidata ti fa dare un nickname a ogni account e lo collega.

> Progetto indipendente, non affiliato ad Anthropic né approvato da Anthropic. "Claude" è un marchio di Anthropic.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/window-it-dark.png">
  <img src="docs/window-it-light.png" alt="La finestra di AccountFence con un account personale e uno di lavoro" width="760">
</picture>

## Perché serve

- **`/login` usa l'account già aperto nel browser.** Se è quello sbagliato, Claude Code si collega
  all'account sbagliato senza avvisare.
- **Una sessione remota appartiene all'account, non alla cartella.** Un progetto personale può comparire
  tra le sessioni dell'account di lavoro.
- **Con una sola `~/.claude` tutto si mescola:** cronologia, memoria, plugin.

## Cosa separa

| | Ubuntu, Linux, WSL, Mac | Windows |
|---|---|---|
| Login, cronologia, memoria, plugin, impostazioni | sì | sì |
| Account sbagliato: Claude non parte e i messaggi sono bloccati | sì | sì |
| File degli altri profili | **sandbox**: per Claude e per ogni comando che lancia non esistono | regole e controlli: vedi sotto |
| Login GitHub (`gh`) | a scelta, per profilo | a scelta, per profilo |

**Su Windows la protezione dei file è più debole.** Claude Code non ha una sandbox per Windows. L'app
vieta a Claude di leggere e modificare i file altrui e ferma i comandi che ne nominano il percorso,
ma un programma o uno script che li raggiunge in altro modo non viene fermato. Per una separazione
vera usa WSL2 e installa lì il pacchetto `.deb`: la finestra si apre comunque nel browser di Windows.

## Installazione

Serve [Claude Code](https://code.claude.com/docs/en/setup) già installato e, su Mac, macOS 13.1 o successivo.
Scarica il pacchetto per il tuo sistema dall'**[ultima versione](https://github.com/endjneer/accountfence/releases/latest)**, poi:

- **Ubuntu, Debian, WSL:** `sudo apt install ./accountfence_VERSIONE_amd64.deb`
- **Altre distribuzioni:** installa `bubblewrap`, estrai il `.tar.gz` e lancia `./install.sh`
- **Windows:** `AccountFence-VERSIONE-Setup.exe`. Non è firmato, quindi SmartScreen mostra un avviso. Claude
  Code deve essere alla versione 2.1.295 o successiva: `claude update`.
- **Mac:** apri `AccountFence-VERSIONE.dmg` e trascina l'app in Applicazioni. Non è autenticata da Apple,
  quindi la prima volta macOS la blocca: apri Impostazioni di Sistema > Privacy e sicurezza e premi **Apri
  comunque**. Per avere il comando `accountfence` nel terminale lancia
  `mkdir -p ~/.local/bin && ln -sf /Applications/AccountFence.app/Contents/MacOS/accountfence ~/.local/bin/`.
  Per evitare il blocco usa `accountfence-VERSIONE-mac.tar.gz`: estrailo e lancia `bash install-mac.sh`,
  che mette l'app in `~/Applications`. Prima di aggiornare, esci da AccountFence dalla sua icona nella barra
  dei menu.

**Per aggiornare** installa il nuovo pacchetto sopra il vecchio: account, login e cronologia restano. L'app non
cerca da sola le nuove versioni: per saperlo premi **Watch > Custom > Releases** su GitHub. Come controllare
che un file scaricato sia autentico è scritto in [SECURITY.md](SECURITY.md) (in inglese).

**Dal `.tar.gz` al `.deb`:** cancella prima la vecchia copia, altrimenti continua ad aprirsi quella:
`rm ~/.local/bin/accountfence ~/.local/bin/accountfence-vscode ~/.local/share/applications/accountfence.desktop`.
Poi ricollega VS Code. **Su Mac, dal `.tar.gz` al `.dmg`:** cancella prima `~/Applications/AccountFence.app`, poi
rilancia il comando per il terminale e ricollega VS Code.

## Uso

1. Apri **AccountFence** dal menu. In WSL scrivi `accountfence` nel terminale.
2. La prima volta parte una procedura guidata:
   - **Nomi:** un nickname e un colore per ogni account, per esempio "Lavoro" e "Personale". Quanti ne vuoi.
     Se sul computer c'è già un account collegato lo riconosce e ne tiene la cronologia.
   - **Email e cartelle:** l'email di ogni account e dove tieni i suoi progetti. Se non cambi nulla usa
     `~/Claude/NICKNAME`.
   - **Login:** un account alla volta. Se nel browser era aperto quello sbagliato, te lo dice.
   - **Fine:** se usi VS Code puoi collegarlo subito.
3. **Apri Claude** accanto alla cartella. Due account possono lavorare insieme. Se hai collegato VS Code c'è
   anche **Apri in VS Code**.

Per altri account premi **Aggiungi account**. Nickname, colore e cartelle si cambiano con **Modifica**, nel
menu **···** di ogni account. Trascina gli account per metterli nell'ordine che preferisci. Nelle
**Impostazioni**, in alto, trovi la lingua (italiano o inglese) e l'aspetto.

**Su Mac** AccountFence resta anche nella barra dei menu in alto: dalla sua icona apri Claude o VS Code con un
account senza aprire la finestra, e nelle **Impostazioni** scegli se aprirla all'avvio
del Mac.

## VS Code

Premi **Collega VS Code** (o `accountfence vscode collega`), poi in VS Code esegui
"Developer: Reload Window". Da quel momento l'estensione di Claude usa il profilo della cartella
aperta, con la stessa protezione del terminale. In WSL fallo dall'app installata in WSL, dopo aver
aperto almeno una volta una cartella di WSL in VS Code.

- **Cartella non assegnata, o account da collegare:** Claude non risponde e mostra il motivo. Il login
  si fa dall'app, non dal pannello di VS Code.
- **Conversazioni passate:** vedi quelle del profilo. Se prima usavi quella cartella senza profili,
  l'elenco continua a mostrare le vecchie conversazioni di `~/.claude`.
- **Nessuna cartella aperta:** Claude non parte, perché non può sapere quale account usare. Premi **Apri in
  VS Code** in AccountFence, oppure usa File > Apri cartella.
- **Una finestra per cartella.** Se apri più cartelle insieme, conta quella in cui parte Claude.
- **Crei un nuovo profilo di VS Code?** Premi di nuovo **Collega VS Code**: ogni profilo ha le sue impostazioni.
- **Cosa perdi:** Claude non può leggere i terminali e le schede aperte di VS Code. È un limite
  dell'estensione quando la si avvia da un altro programma.
- **"Use Terminal"** nelle impostazioni dell'estensione non passa dall'app: lascialo spento.
- **Prima di disinstallare su Linux o Mac** scollega VS Code, altrimenti l'estensione non trova più il
  programma. Su Windows lo fa la disinstallazione.

L'app cambia una sola riga di `settings.json`; accanto resta il file com'era prima del collegamento, come
`.bak-accountfence`.

## Da terminale

`accountfence aiuto` elenca i comandi. Ogni comando ha anche il nome inglese
(`list`, `add`, `open`, `remove`, `check`). `accountfence verifica` prova la separazione. Quando chiudi una
conversazione Claude scrive la riga per riaprirla: `accountfence --resume ID`. Non usare mai `sudo` davanti ad
`accountfence`.

Su Windows il comando non è nel PATH. In PowerShell scrivi
`& "$env:LOCALAPPDATA\Programs\AccountFence\accountfence.exe"` al posto di `accountfence`. Dove il comando non è
nel PATH, la riga che Claude scrive quando lo chiudi comincia con `claude`: prendi da lì solo l'ID.

## Da sapere

- **Avvia Claude dall'app** o con `accountfence apri NOME`. Il comando `claude` da solo e l'app
  desktop di Claude non passano dai profili e vedono tutto. VS Code sì, dopo averlo collegato.
- **Le cartelle non assegnate sono visibili a tutti i profili**, compresi `/tmp` e, in WSL, il disco `C:`.
- **In WSL tieni i progetti nella home di Linux**, non su `C:`. Lì una cartella è nascosta solo col suo nome
  esatto, maiuscole comprese, e i programmi di Windows che Claude avvia, come `powershell.exe`, sono fuori dal
  recinto.
- **Chiavi SSH e configurazione di git** sono in comune. `gh` è separato solo se lo scegli.
- **Chiavi e fornitori nelle impostazioni di un progetto** (`ANTHROPIC_API_KEY`, `apiKeyHelper`, Bedrock e
  simili) non hanno effetto su Claude, che usa sempre il login dell'account; i comandi che lancia li trovano
  ancora, i server MCP e gli hook no. Se la tua azienda raggiunge Claude da un suo server, scrivilo nelle
  impostazioni dell'account. Un server che vuole una chiave sua non funziona con AccountFence.
- **I controlli a ogni messaggio** sono hook: `disableAllHooks` non ha effetto, e la riga di stato è quella di
  AccountFence. `--safe-mode` e `--bare` li saltano: su Mac e Linux il recinto resta, su Windows sono rifiutati.
- **Le impostazioni di un'azienda** vincono su AccountFence e possono spegnere i suoi controlli:
  `accountfence verifica` te lo dice.
- **Ogni account ha bisogno di una sua email.** Se la stessa email è in due organizzazioni, per esempio la tua
  e quella dell'azienda, AccountFence ricorda quella del login e ferma Claude quando cambia. Per un account di
  Claude Console il login è `accountfence apri NOME auth login --console`.
- **Assegni una cartella mentre Claude è aperto?** Su Linux sparisce subito dalle sessioni degli altri
  profili; su Mac quelle sessioni vengono bloccate finché non le riapri.
- **Sposti la cartella di un progetto?** Sceglila di nuovo con **Modifica**: finché non lo fai, col nuovo nome
  la vedono anche gli altri account. La finestra ti avvisa quando una cartella non è più al suo posto.
- **I team di agenti** restano in una sola finestra: i riquadri separati di tmux o iTerm2 sarebbero fuori dal
  recinto. Per lo stesso motivo Claude non vede le tue sessioni di tmux, ma ha un tmux tutto suo, nuovo ogni
  volta che lo apri.
- **Le sessioni in background** (`/background`, `claude agents`) sono spente su Mac, Linux e WSL: andrebbero
  avanti fuori dal recinto, o dentro uno vecchio. Per averle lo stesso imposta
  `CLAUDE_CODE_DISABLE_AGENT_VIEW=0`, nel terminale o nelle impostazioni dell'account: quando il recinto non tiene
  più vengono bloccate.
- **Togliere un profilo** non cancella nulla, ma le sue cartelle non sono più nascoste agli altri. Se lo
  aggiungi di nuovo con la stessa email ritrova login e cronologia.
- **`sudo` e i programmi installati come snap** su Linux non funzionano dentro Claude: lancia quei comandi dal
  tuo terminale.
- **Mac:** dentro Claude non funzionano gli strumenti che creano una loro sandbox (`/sandbox`, Homebrew da
  sorgente, `xcodebuild`, `swift build` senza `--disable-sandbox`) e forse `sudo`: lanciali dal terminale.
  I login di tutti i profili stanno nello stesso Portachiavi, che la sandbox non separa: un comando lanciato
  da Claude potrebbe leggere il login di un altro account.
- Protegge dagli errori, non da un programma che voglia aggirarla apposta.

## Se la sandbox non parte

Ubuntu 23.10 e successivi bloccano le sandbox dei programmi non autorizzati. Il `.deb` installa
l'autorizzazione (`/etc/apparmor.d/accountfence`); l'archivio `.tar.gz` no, quindi su Ubuntu usa il
`.deb`. Senza sandbox l'app non avvia Claude.

## Dove stanno i dati

| | Linux e Mac | Windows |
|---|---|---|
| Elenco dei profili | `~/.config/accountfence` | `%LOCALAPPDATA%\AccountFence\conf` |
| Login e cronologia | `~/.local/share/accountfence/profili` | `%LOCALAPPDATA%\AccountFence\profili` |

La disinstallazione non li cancella. Accanto all'elenco, `profili.json`, c'è una copia, `profili.json.bak`. Su
Linux e Mac con la cronologia ci sono anche i file temporanei di Claude (risultati dei comandi, immagini
incollate), cancellati dopo un mese; quelli dell'account che usa `~/.claude` restano in `/tmp`.

Nulla viene inviato altrove: la finestra è una pagina servita solo su `127.0.0.1`, protetta da un codice
casuale; chiusa la pagina, il programma termina.

## Sviluppo

`app/build.sh VERSIONE` esegue i test e crea i pacchetti in `app/dist/` (servono `go`, `dpkg-deb`,
`makensis`). Le prove in `.github/workflows/app.yml` girano su Mac, Windows e Ubuntu veri, con Claude Code
ma senza login. Per pubblicare una versione avvia **Release** dalla pagina Actions: crea i pacchetti e li allega.
La mappa del codice è in [CONTRIBUTING.md](CONTRIBUTING.md) (in inglese).

## Licenza

[MIT](LICENSE). Il font incluso, Figtree, ha la licenza [SIL Open Font](app/font/OFL.txt).
