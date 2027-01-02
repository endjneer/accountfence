<a href="https://accountfence.dev">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/social-dark.png">
    <img src="docs/social.png" alt="AccountFence. One computer, several Claude Code accounts, a fence between them." width="100%">
  </picture>
</a>

# <img src="docs/accountfence.svg" alt="" width="32" height="32"> AccountFence

**English** · [Italiano](README.it.md) · [accountfence.dev](https://accountfence.dev)

Use several Claude Code accounts on one computer without mixing them up. Say, one for work and one
for yourself: each has its own login, history, settings and project folders, and the Claude of one
account cannot see the other's files. You still open everything as usual; the fence is only for Claude.

Runs on **macOS, Linux, WSL and Windows**, in the terminal and with the Claude extension for VS Code.
A setup guide lets you give each account a nickname and signs you in.

> Independent project, not affiliated with or endorsed by Anthropic. "Claude" is a trademark of Anthropic.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/window-dark.png">
  <img src="docs/window-light.png" alt="The AccountFence window with a personal and a work account" width="760">
</picture>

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

You need [Claude Code](https://code.claude.com/docs/en/setup) and, on a Mac, macOS 13.1 or later. Download
the package for your system from the **[latest release](https://github.com/endjneer/accountfence/releases/latest)**, then:

- **Ubuntu, Debian, WSL:** `sudo apt install ./accountfence_VERSION_amd64.deb`
- **Other Linux:** install `bubblewrap`, extract the `.tar.gz` and run `./install.sh`
- **macOS:** open `AccountFence-VERSION.dmg` and drag the app into Applications. It is not notarized by
  Apple, so the first time macOS blocks it: open System Settings > Privacy & Security and press **Open
  Anyway**. For the `accountfence` command in the terminal, run
  `mkdir -p ~/.local/bin && ln -sf /Applications/AccountFence.app/Contents/MacOS/accountfence ~/.local/bin/`.
  To avoid the block, use `accountfence-VERSION-mac.tar.gz` instead: extract it and run
  `bash install-mac.sh`, which puts the app in `~/Applications`. Before updating, quit AccountFence from
  its icon in the menu bar.
- **Windows:** `AccountFence-VERSION-Setup.exe`. It is not signed, so SmartScreen shows a warning. Claude Code
  must be version 2.1.295 or later: `claude update`.

**To update**, install the new package over the old one: accounts, logins and history stay. AccountFence does
not look for new versions by itself: on GitHub press **Watch > Custom > Releases** to be told. How to check
that a download is genuine is in [SECURITY.md](SECURITY.md).

**From the `.tar.gz` to the `.deb`**, delete the old copy first, or it will keep opening instead of the new one:
`rm ~/.local/bin/accountfence ~/.local/bin/accountfence-vscode ~/.local/share/applications/accountfence.desktop`.
Then connect VS Code again. **On a Mac, from the `.tar.gz` to the `.dmg`**, delete
`~/Applications/AccountFence.app` first; then run the command for the terminal again and connect VS Code again.

## Use

1. Open **AccountFence** from your applications. On WSL, type `accountfence`.
2. The first time, a setup guide starts:
   - **Names:** a nickname and a colour for each account, as many as you like. If an account is
     already signed in on this computer, it is recognised and keeps its history.
   - **Email and folders:** each account's email and where its projects live. The
     default is `~/Claude/NICKNAME`.
   - **Sign in:** one account at a time. If the browser was signed in to the wrong one, you are told.
   - **Done:** if you use VS Code, connect it here.
3. Press **Open Claude** next to a folder. Two accounts can work at the same time. With VS Code connected,
   **Open in VS Code** is there too.

**Add account** adds an account; **Edit**, in the **···** menu of each account, changes nickname, colour and
folders. Drag the accounts to put them in the order you like. **Settings**, at the top, has the
language (English or Italian) and the appearance.

**On macOS** AccountFence also stays in the menu bar at the top: from its icon you open Claude or VS Code
with an account without opening the window, and in **Settings** you choose
whether to open it at login.

## VS Code

Press **Connect VS Code** (or run `accountfence vscode connect`), then run "Developer: Reload Window" in
VS Code. From then on the Claude extension uses the account that owns the open folder, with the same
protection as the terminal. On WSL do this from the app installed in WSL, after opening a WSL folder in
VS Code at least once.

- **Folder not assigned, or account not signed in:** Claude does not answer and tells you why. Sign in
  from the app, not from the VS Code panel.
- **Past conversations** are those of the account. If you used that folder before, the list keeps showing
  the old conversations from `~/.claude`.
- **No folder open:** Claude does not start, because it cannot tell which account to use. Press **Open in
  VS Code** in AccountFence, or use File > Open Folder.
- **One window per folder.** With several folders open, the one Claude starts in counts.
- **New profile of VS Code?** Press **Connect VS Code** again: each profile has its own settings.
- **What you lose:** Claude cannot read the terminals and tabs open in VS Code. This is a limit of the
  extension when another program starts it.
- **Leave "Use Terminal" off** in the extension's settings: it bypasses AccountFence.
- **Before uninstalling on Linux or macOS**, disconnect VS Code (**Disconnect**), or the extension will not
  find the program. On Windows the uninstaller does it.

Only one line of `settings.json` changes; the file as it was before connecting is kept next to it as
`.bak-accountfence`.

## Command line

| | |
|---|---|
| `accountfence` | open the window |
| `accountfence list` | list accounts and folders |
| `accountfence add --name N --email E --folder F` | add an account |
| `accountfence login NAME` | sign in |
| `accountfence open NAME` | start Claude in the current folder |
| `accountfence --resume ID` | go on with a conversation: Claude prints this line when you close it |
| `accountfence remove NAME` | remove an account from the list; its data stays |
| `accountfence vscode connect` / `disconnect` | connect or disconnect VS Code |
| `accountfence vscode open NAME` | open the account's folder in VS Code |
| `accountfence check` | check that the accounts are separated |

On Windows the command is not in the PATH. In PowerShell write
`& "$env:LOCALAPPDATA\Programs\AccountFence\accountfence.exe"` in place of `accountfence`. Where the command is not
in the PATH, the line that Claude prints when you close it begins with `claude`: take only the ID from it. Never
put `sudo` before `accountfence`.

## Good to know

- **Start Claude from AccountFence.** Plain `claude` and the Claude desktop app bypass it and see everything.
- **Folders you have not assigned are visible to every account**, including `/tmp` and, on WSL, the `C:` drive.
- **On WSL keep the projects in the Linux home**, not on `C:`. There a folder is hidden only under its exact
  name, capitals included, and the Windows programs that Claude starts, such as `powershell.exe`, run outside
  the fence.
- **SSH keys and git configuration** are shared. `gh` is separate only if you choose so.
- **Keys and providers in the settings of a project** (`ANTHROPIC_API_KEY`, `apiKeyHelper`, Bedrock and the
  like) have no effect on Claude, which always uses the login of the account; the commands it runs still find
  them, MCP servers and hooks do not. If your company reaches Claude through a server of its own, say so in the
  settings of the account. A server that wants a key of its own does not work with AccountFence.
- **The checks at every message** are hooks: `disableAllHooks` has no effect, and the status line is the one of
  AccountFence. `--safe-mode` and `--bare` skip them: on macOS and Linux the fence stays, on Windows they are refused.
- **The settings of a company** win over AccountFence and can switch its checks off: `accountfence check` tells you.
- **Each account needs its own email.** If one email belongs to two organizations, such as yours and your
  company's, AccountFence remembers the one you signed in to and stops Claude when it changes. For a Claude
  Console account sign in with `accountfence open NAME auth login --console`.
- **Assigning a folder while Claude is open:** on Linux it disappears at once from the sessions of the other
  accounts; on macOS those sessions are blocked until you reopen them.
- **Moving a project folder:** choose it again with **Edit**. Under its new name the other accounts can see it
  until you do. The window tells you when a folder is not where it was.
- **Agent teams** stay in one window: separate tmux or iTerm2 panes would be outside the fence. For the same
  reason Claude does not see your tmux sessions, but has a tmux of its own, a new one each time it is opened.
- **Background sessions** (`/background`, `claude agents`) are off on macOS, Linux and WSL: they would go on
  outside the fence, or inside an old one. To have them anyway set `CLAUDE_CODE_DISABLE_AGENT_VIEW=0`, in the
  terminal or in the settings of the account: when the fence no longer holds they are blocked.
- **Removing an account** deletes nothing, but its folders are no longer hidden from the others. Added again
  with the same email, it finds its login and history.
- **`sudo` and the programs installed as snaps** do not work inside Claude on Linux. On macOS `sudo` may not
  either. Use your own terminal.
- **macOS:** tools that create their own sandbox fail inside Claude (`/sandbox`, Homebrew from source,
  `xcodebuild`, `swift build` without `--disable-sandbox`). All logins share one Keychain, which the sandbox
  does not separate: a command run by Claude could read the login of another account.
- **If the sandbox does not start on Ubuntu 23.10 or later**, install the `.deb`: it adds the AppArmor
  permission that the `.tar.gz` lacks. Without a sandbox, AccountFence does not start Claude.

## Where your data is

| | macOS and Linux | Windows |
|---|---|---|
| List of accounts | `~/.config/accountfence` | `%LOCALAPPDATA%\AccountFence\conf` |
| Logins and history | `~/.local/share/accountfence/profili` | `%LOCALAPPDATA%\AccountFence\profili` |

Uninstalling does not delete it. Next to the list, `profili.json`, there is a copy, `profili.json.bak`. On
macOS and Linux Claude's temporary files (output of commands, pasted images) are kept with the history, and
deleted after a month; those of the account that uses `~/.claude` stay in `/tmp`. Nothing is sent anywhere: the window is a page served only on `127.0.0.1`, protected by a
random code, and the program ends when you close it.

## Development

`app/build.sh VERSION` runs the tests and writes the packages to `app/dist/` (needs `go`, `dpkg-deb`,
`makensis`). The checks in `.github/workflows/app.yml` run on real macOS, Windows and Ubuntu machines with
Claude Code installed, but without signing in. To publish a release, run the **Release** workflow from the
Actions page: it builds the packages and attaches them. The code layout is described in
[CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE). The bundled Figtree font is under the [SIL Open Font License](app/font/OFL.txt).
