# Contributing

Thanks for helping. Bug reports and pull requests are welcome.

The code, its comments and the commit history use Italian names; the interface and the README are in
English and Italian. The map and the glossary below are meant to make the code readable either way.

## Layout

The app is one Go program in `app/`, with no dependencies beyond the standard library.

| File | What it does |
|---|---|
| `main.go` | Command line: parses the command and calls the rest |
| `profili.go` | Accounts ("profili"), the registry file, folder checks, what each account must not see |
| `avvio.go` | Starts Claude inside an account: environment, generated settings, Linux sandbox (bubblewrap) |
| `mac.go` | macOS sandbox rules, real on-disk names of paths |
| `guardia.go` | Hooks run by Claude Code: account check at every message, path filter on Windows |
| `finestra.go`, `pagina.html` | The window: a local web page and the server behind it |
| `vscode.go` | VS Code: wrapper for the extension, comment-preserving edit of `settings.json` |
| `verifica.go` | `accountfence check` |
| `lingua.go` | Italian to English texts |
| `sistema_*.go` | What differs by operating system: terminal, browser, links |
| `packaging/`, `build.sh` | Packages for Linux, macOS and Windows |

Outside `app/`: `docs/` is the website (accountfence.dev) and `.github/workflows/` holds the checks and the
Release workflow.

The folders `linux/`, `macos/`, `windows/`, `lib/`, and `install.sh` and `config.env` in the root, belong
to the two older setups based on separate system users. They are not part of the app.

## Glossary

| Italian | English |
|---|---|
| profilo, registro | account profile, the list of profiles (`profili.json`) |
| cartella, cartelle | folder, folders |
| vietati | paths an account must not see |
| guardia, filtro | the account-check hook, the Windows path-filter hook |
| avvia, sessione | start, a Claude session |
| finestra, pagina | the window, its web page |
| collega, scollega | connect, disconnect (VS Code); "collegato" also means signed in |
| imposta, togli | create or edit, remove |
| verifica, prova | check, test |

## Before you open a pull request

From `app/`:

```
gofmt -l .                      # prints nothing
go vet . && GOOS=windows go vet . && GOOS=darwin go vet .
go test -race .
golangci-lint run               # optional locally, required by the checks
```

- Texts shown to the user go through `tr` or `errf` (Go) or `T` (page), written in Italian, with the
  English text added to the table in `lingua.go` or `pagina.html`. `TestTraduzioni` fails if one is missing.
- A change to what an account can see needs a test that enters the sandbox, like `TestSandbox`.
- `packaging/prova.sh` runs only on GitHub Actions: it creates accounts in the home folder.

## Security

AccountFence protects against mistakes, not against a program that is trying to get around it (see the
README). If you find a way for one account to read another's files that falls outside the limits listed
there, please report it privately with GitHub's "Report a vulnerability" rather than in a public issue.
