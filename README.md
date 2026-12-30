# AccountFence

**English** · [Italiano](README.it.md)

Use several Claude Code accounts on one computer without mixing them up. Say, one for work and one
for yourself: each has its own login, history, settings and project folders, and the Claude of one
account cannot see the other's files. You still open everything as usual; the fence is only for Claude.

Runs on **macOS, Linux, WSL and Windows**, in the terminal and with the Claude extension for VS Code.
A setup guide lets you give each account a nickname and signs you in.

> The app itself is in Italian for now. The names of its buttons and commands are given below as they appear.
>
> Independent project, not affiliated with or endorsed by Anthropic. "Claude" is a trademark of Anthropic.

## Why

- **`/login` uses whichever account is open in your browser.** If it is the wrong one, Claude Code
  connects to it without warning.
- **A remote session belongs to the account, not to the folder.** A personal project can show up among
  the sessions of your work account.
- **With a single `~/.claude` everything blends together:** history, memory, plugins.

## What it separates

| | macOS, Linux, WSL | Windows |
|---|---|---|
| Login, history, memory, plugins, settings | yes | yes |
| Wrong account: Claude does not start and messages are blocked | yes | yes |
| Files of the other accounts | **sandbox**: hidden from Claude and from every command it runs | rules and checks, see below |
| GitHub login (`gh`) | optional, per account | optional, per account |

**File protection is weaker on Windows.** Claude Code has no sandbox there. AccountFence forbids Claude to
read or edit the other accounts' files and stops commands that name their path, but a program or script
that reaches them another way is not stopped. For real separation use WSL2 and install the `.deb` there;
the window still opens in your Windows browser.

It protects you from mistakes, not from a program that is deliberately trying to get around it.

## Install

You need [Claude Code](https://code.claude.com/docs/en/setup). Build the packages with `app/build.sh`
(see [Development](#development)), then:

- **Ubuntu, Debian, WSL:** `sudo apt install ./accountfence_VERSION_amd64.deb`
- **Other Linux:** install `bubblewrap`, extract the `.tar.gz` and run `./installa.sh`
- **macOS:** extract `accountfence-VERSION-mac.tar.gz` and run `bash installa-mac.sh` from that folder. The
  app goes in `~/Applications`. It is not notarized by Apple: the script signs it for your Mac only, so do
  not copy the installed app to another Mac.
- **Windows:** `AccountFence-VERSION-Setup.exe`. It is not signed, so SmartScreen shows a warning.

## Use

1. Open **AccountFence** from your applications. On WSL, type `accountfence`.
2. The first time, a setup guide starts:
   - **Nomi** (names): a nickname and a colour for each account, as many as you like. If an account is
     already signed in on this computer, it is recognised and keeps its history.
   - **Email e cartelle** (email and folders): each account's email and where its projects live. The
     default is `~/Claude/NICKNAME`.
   - **Login:** one account at a time. If the browser was signed in to the wrong one, you are told.
   - **Fine** (done): if you use VS Code, connect it here.
3. Press **Apri Claude** (open Claude) next to a folder. Two accounts can work at the same time.

**Aggiungi account** adds an account; **Modifica** changes nickname, colour and folders. The switch at the
top picks the appearance: automatic, light or dark.

## VS Code

Press **Collega VS Code** (or run `accountfence vscode collega`), then run "Developer: Reload Window" in
VS Code. From then on the Claude extension uses the account that owns the open folder, with the same
protection as the terminal. On WSL do this from the app installed in WSL, after opening a WSL folder in
VS Code at least once.

- **Folder not assigned, or account not signed in:** Claude does not answer and tells you why. Sign in
  from the app, not from the VS Code panel.
- **Past conversations** are those of the account. If you used that folder before, the list keeps showing
  the old conversations from `~/.claude`.
- **One window per folder.** With several folders open, the one Claude starts in counts.
- **What you lose:** Claude cannot read the terminals and tabs open in VS Code. This is a limit of the
  extension when another program starts it.
- **Leave "Use Terminal" off** in the extension's settings: it bypasses AccountFence.
- **Before uninstalling on Linux or macOS**, disconnect VS Code (**Scollega**), or the extension will not
  find the program. On Windows the uninstaller does it.

Only one line of `settings.json` changes; the original is kept next to it as `.bak-accountfence`.

## Command line

| | |
|---|---|
| `accountfence` | open the window |
| `accountfence elenco` | list accounts and folders |
| `accountfence aggiungi --nome N --email E --cartella C` | add an account |
| `accountfence login NAME` | sign in |
| `accountfence apri NAME` | start Claude in the current folder |
| `accountfence togli NAME` | remove an account from the list; its data stays |
| `accountfence vscode collega` / `scollega` | connect or disconnect VS Code |
| `accountfence verifica` | check that the accounts are separated |

## Good to know

- **Start Claude from AccountFence.** Plain `claude` and the Claude desktop app bypass it and see everything.
- **Folders you have not assigned are visible to every account**, including `/tmp` and, on WSL, the `C:` drive.
- **SSH keys and git configuration** are shared. `gh` is separate only if you choose so.
- **Assigning a folder while Claude is open:** on Linux, other accounts' sessions that can still see it are
  blocked until you reopen them.
- **Removing an account** deletes nothing, but its folders are no longer hidden from the others.
- **`sudo`** does not work inside Claude on Linux, and may not on macOS. Use your own terminal.
- **macOS:** tools that create their own sandbox fail inside Claude (`/sandbox`, Homebrew from source,
  `xcodebuild`, `swift build` without `--disable-sandbox`). All logins share one Keychain, which is
  protected by macOS but not by the sandbox.
- **If the sandbox does not start on Ubuntu 23.10 or later**, install the `.deb`: it adds the AppArmor
  permission that the `.tar.gz` lacks. Without a sandbox, AccountFence does not start Claude.

## Where your data is

| | macOS and Linux | Windows |
|---|---|---|
| List of accounts | `~/.config/accountfence` | `%LOCALAPPDATA%\AccountFence\conf` |
| Logins and history | `~/.local/share/accountfence/profili` | `%LOCALAPPDATA%\AccountFence\profili` |

Uninstalling does not delete it. Nothing is sent anywhere: the window is a page served only on
`127.0.0.1`, protected by a random code, and the program ends when you close it.

## Development

`app/build.sh VERSION` runs the tests and writes the packages to `app/dist/` (needs `go`, `dpkg-deb`,
`makensis`). The checks in `.github/workflows/app.yml` run on real macOS, Windows and Ubuntu machines with
Claude Code installed, but without signing in.

Two older alternatives use separate system users instead of the app. Do not combine them with it. Their
guides are in Italian: [two Linux users on WSL](docs/due-utenti-wsl.md), [two macOS users](macos/README.md).

## License

[MIT](LICENSE)
