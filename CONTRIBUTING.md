# Contributing

Thanks for helping. Bug reports and pull requests are welcome.

## Layout

The app is one Go program in `app/`, with no dependencies beyond the standard library.

| File | What it does |
|---|---|
| `main.go` | Command line: parses the command and calls the rest |
| `profiles.go` | Profiles (one per account), the registry file and its lock, folder checks, what each account must not see |
| `launch.go` | Starts Claude inside a profile: environment, generated settings, Linux sandbox (bubblewrap) |
| `sandbox_linux.go` | What runs inside the Linux sandbox first, and what hides again the files replaced while a session is open |
| `sandbox_other.go` | The same start, simpler, on the other systems |
| `mac.go` | macOS sandbox rules, real on-disk names of paths |
| `guard.go` | Hook run by Claude Code at every message and tool: account, folder, what the session can read |
| `filter.go` | Hook run by Claude Code on Windows at every tool: the paths it names |
| `window.go`, `page.html` | The window: a local web page and the server behind it |
| `vscode.go` | VS Code: wrapper for the extension, comment-preserving edit of `settings.json` |
| `check.go` | `accountfence check` |
| `i18n.go` | Italian translation of the texts, Italian spelling of the commands |
| `os_*.go`, `lock_unix.go` | What differs by operating system: terminal, browser, links, file lock |
| `packaging/`, `build.sh` | Packages for Linux, macOS and Windows |

Outside `app/`: `docs/` is the website (accountfence.dev) and `.github/workflows/` holds the checks and the
Release workflow. The Mac packages (`packaging/mac.sh`) can only be built on a Mac: the workflows do it. The
menu bar icon and the window there are in `packaging/AccountFenceApp.swift`, which shows the same page.

## Names kept from the first versions

The first versions were written in Italian. A few names remain so that existing installations keep working:

- On disk: the registry is `profili.json` (with `profili.lock`) and each profile's data is under a folder
  named `profili`. A registry with the old Italian keys is still read and is rewritten at the next change.
- Commands and options: the Italian spelling (`elenco`, `aggiungi --nome`, `apri`, `guardia`...) is accepted
  next to the English one. The table is `italianCommands` in `i18n.go`.

## Before you open a pull request

From `app/`:

```
gofmt -l .                      # prints nothing
go vet . && GOOS=windows go vet . && GOOS=darwin go vet .
go test -race .
golangci-lint run               # optional locally, required by the checks
```

- Texts shown to the user go through `tr` or `errf` (Go) or `T` (page), written in English, with the
  Italian text added to the table in `i18n.go` or `page.html`. `TestTranslations` fails if one is missing.
- A change to what an account can see needs a test that enters the sandbox, like `TestSandbox`. Run them as a
  normal user too: as root some protections are not there. Where the sandbox does not start they are skipped,
  except on GitHub Actions.
- `packaging/e2e.sh` runs only on GitHub Actions: it creates profiles in the home folder.

## Security

If you find a way for one account to read another's files, please report it privately, as explained in
[SECURITY.md](SECURITY.md), rather than opening a public issue.
