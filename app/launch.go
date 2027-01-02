package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const profileVar = "ACCOUNTFENCE_ID"

// These variables would make Claude use an account other than the profile's, show an email that is
// not its own, or start without the guard. Of those that begin with ANTHROPIC_ only the ones about the
// models are harmless, and new ones appear often: the others are dropped without being listed.
var (
	reAccountVar = regexp.MustCompile(`(?i)^(ANTHROPIC_.*|CLAUDE_CONFIG_DIR|CLAUDE_SECURESTORAGE_CONFIG_DIR|CLAUDECODE|` + profileVar +
		`|CLAUDE_SESSION_INGRESS_TOKEN_FILE|CLAUDE_TRUSTED_DEVICE_TOKEN` +
		`|CLAUDE_CODE_(OAUTH_(REFRESH_)?TOKEN.*|(API_KEY|WEBSOCKET_AUTH)_FILE_DESCRIPTOR|SESSION_(ACCESS|IDENTITY)_TOKEN|CUSTOM_OAUTH_URL` +
		`|USE_(ANTHROPIC_.*|BEDROCK|FOUNDRY|GATEWAY.*|MANTLE|VERTEX)|HOST_(AUTH|CREDS)_.*|PROVIDER_MANAGED_BY_HOST` +
		`|ACCOUNT_UUID|ORGANIZATION_UUID|USER_EMAIL|SIMPLE|SAFE_MODE))$`)
	reModelVar  = regexp.MustCompile(`(?i)^ANTHROPIC_(.*MODEL.*|BETAS|LOG)$`)
	reRoute     = regexp.MustCompile(`(?i)^ANTHROPIC_(BASE_URL|CUSTOM_HEADERS)$`)
	reGitHubVar = regexp.MustCompile(`(?i)^(GH_CONFIG_DIR|(GH|GITHUB)_(ENTERPRISE_)?TOKEN)$`)
	reOurs      = regexp.MustCompile(`(?i)^(` + profileVar + `|CLAUDECODE|.*_CONFIG_DIR)$`)
)

func isAccountVar(name string) bool {
	return reAccountVar.MatchString(name) && !reModelVar.MatchString(name)
}

func (a Environment) environ(p Profile, base []string) []string {
	var env []string
	for _, kv := range base {
		name, value, _ := strings.Cut(kv, "=")
		if isAccountVar(name) || p.GitHub && reGitHubVar.MatchString(name) ||
			name == tempVar && inside(value, a.Data) {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, profileVar+"="+p.ID)
	// At the end Claude tells how to go on with the conversation: with "claude" it would be out of the fence.
	if _, err := exec.LookPath("accountfence"); err == nil {
		env = append(env, "CLAUDE_CODE_RESUME_HINT_COMMAND=accountfence")
	}
	// A session sent to the background goes on in a service that Claude starts once and keeps: it would stay in
	// the sandbox of that day, or in none, and the guard would stop it. Whoever wants it anyway says 0.
	if runtime.GOOS != "windows" && os.Getenv(noBackgroundVar) == "" && a.ownChoices(p).Env[noBackgroundVar] == nil {
		env = append(env, noBackgroundVar+"=1")
	}
	if !p.Default {
		// The second is for whoever signs in to the Console without an API key: Claude keeps that outside its
		// folder, in a single place for all accounts.
		env = append(env, "CLAUDE_CONFIG_DIR="+a.configDir(p), "ANTHROPIC_CONFIG_DIR="+filepath.Join(a.configDir(p), "anthropic"))
	}
	if d := a.tempDir(p); d != "" {
		env = append(env, tempVar+"="+d)
	}
	if p.GitHub {
		env = append(env, "GH_CONFIG_DIR="+filepath.Join(a.configDir(p), "gh"))
	}
	return env
}

const noBackgroundVar = "CLAUDE_CODE_DISABLE_AGENT_VIEW"

// choices are what the settings of Claude can say about the account to use.
type choices struct {
	Env          map[string]any
	APIKeyHelper string
}

// hasKey tells whether these choices bring a key. The server they name wants that one: it must not get the
// login of the account in its place.
func (c choices) hasKey() bool {
	for name, value := range c.Env {
		if reLogin.MatchString(name) && fmt.Sprint(value) != "" {
			return true
		}
	}
	return c.APIKeyHelper != ""
}

func readChoices(file string) (c choices) {
	if b, err := readFile(file); err == nil {
		_ = json.Unmarshal(b, &c) // Claude leaves out a file with errors, too
	}
	return c
}

func (a Environment) ownChoices(p Profile) choices {
	return readChoices(filepath.Join(a.configDir(p), "settings.json"))
}

// overrides lists what would change account in the settings that Claude reads in a folder and in those typed
// with --settings: variables, which win over those of the environment, and the program that gives an API key.
// As NAME=VALUE.
func (a Environment) overrides(p Profile, dir string, typed choices) []string {
	var v []string
	own := a.ownChoices(p)
	all := []choices{own, typed, readChoices(filepath.Join(dir, ".claude", "settings.json"))}
	for _, d := range append(repository(dir), dir) {
		all = append(all, readChoices(filepath.Join(d, ".claude", "settings.local.json")))
	}
	for i, c := range all {
		for name, value := range c.Env {
			// The user can say, for the account or for this time, through which server Claude is reached, as in some
			// companies. The settings of a project cannot: others may have written them.
			if reRoute.MatchString(name) && !own.hasKey() && !typed.hasKey() &&
				(i < 2 || reflect.DeepEqual(value, own.Env[name]) || reflect.DeepEqual(value, typed.Env[name])) {
				continue
			}
			if x := fmt.Sprint(value); isAccountVar(name) && x != "" {
				v = append(v, name+"="+x)
			}
		}
		if c.APIKeyHelper != "" {
			v = append(v, "apiKeyHelper="+c.APIKeyHelper)
		}
	}
	slices.Sort(v)
	return slices.Compact(v)
}

// repository gives the root of the git repository a folder is in and, for a worktree, that of the main one:
// from 2.1.211 Claude looks for settings.local.json there, whatever the folder it was opened in.
func repository(dir string) []string {
	if v, err := filepath.EvalSymlinks(dir); err == nil {
		dir = v
	}
	for d := dir; ; d = filepath.Dir(d) {
		git := filepath.Join(d, ".git")
		if exists(git) {
			b, _ := os.ReadFile(git) // a file in a worktree: "gitdir: MAIN/.git/worktrees/NAME"
			g, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
			if !filepath.IsAbs(g) {
				g = filepath.Join(d, g)
			}
			if main := filepath.Dir(filepath.Dir(g)); ok && filepath.Base(filepath.Dir(g)) == "worktrees" {
				return []string{d, filepath.Dir(main)}
			}
			return []string{d}
		}
		if d == filepath.Dir(d) {
			return nil
		}
	}
}

func findClaude(home string) (string, error) {
	name := "claude"
	if runtime.GOOS == "windows" {
		name = "claude.exe"
	}
	b := filepath.Join(home, ".local", "bin", name)
	if _, err := os.Stat(b); err == nil {
		return b, nil
	}
	if b, err := exec.LookPath("claude"); err == nil {
		return b, nil
	}
	// Apps opened from their icon do not see the terminal's PATH, which is where Homebrew and the managers
	// of Node versions put claude.
	places := []string{"/opt/homebrew/bin", "/usr/local/bin", "/home/linuxbrew/.linuxbrew/bin"}
	for _, d := range []string{".claude/local", ".npm-global/bin", ".volta/bin", ".bun/bin", ".asdf/shims", ".local/share/mise/shims", ".local/share/pnpm", "Library/pnpm"} {
		places = append(places, filepath.Join(home, d))
	}
	nvm, _ := filepath.Glob(filepath.Join(home, ".nvm/versions/node/*/bin"))
	slices.Reverse(nvm) // the latest version first
	for _, d := range append(places, nvm...) {
		if b := filepath.Join(d, "claude"); runtime.GOOS != "windows" && exists(b) {
			// Its MCP servers need what is next to it: node and npx.
			_ = os.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+d)
			return b, nil
		}
	}
	return "", errf("Claude Code is not installed: see https://code.claude.com/docs/en/setup")
}

func findGitBash() string {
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

// settings generates the file for "claude --settings": guard, status line and, on Windows, deny
// rules. It adds to the profile's settings, which are not modified.
func (a Environment) settings(r Registry, p Profile, extra string) (string, error) {
	base, err := readSettings(extra)
	if err != nil {
		return "", err
	}
	exe, err := executable()
	if err != nil {
		return "", err
	}
	exe = filepath.ToSlash(exe)
	hook := func(cmd string) []any {
		// Claude stops only for exit code 2. If this program does not start, because it was moved or is being
		// updated, or takes too long, the messages would go through unchecked. onFailure is ignored by the
		// versions before 2.1.295: where there is a shell, it gives the right code to those too.
		h := map[string]any{"type": "command", "command": exe, "args": []any{cmd}, "timeout": 30, "onFailure": "block"}
		if runtime.GOOS != "windows" {
			delete(h, "args")
			h["command"] = quote(exe) + " " + cmd + " || exit 2"
		}
		return []any{map[string]any{"hooks": []any{h}}}
	}
	// PreToolUse is for the sessions that Claude moves out of the sandbox, where it goes on by itself:
	// those sent to the background, if its service was started by a Claude opened without AccountFence.
	hooks := map[string]any{"SessionStart": hook("guard"), "UserPromptSubmit": hook("guard"), "PreToolUse": hook("guard")}
	status := `"` + exe + `" stato`
	// A project, or the account's own settings, could choose another account: an API key, a provider, the
	// profile the guard has to check. Set to nothing here, a variable is as if it were not there.
	env := map[string]any{}
	dir, _ := os.Getwd()
	own, typed := a.ownChoices(p), typedChoices(base)
	for _, kv := range a.overrides(p, dir, typed) {
		if name, _, _ := strings.Cut(kv, "="); isAccountVar(name) {
			env[name] = ""
		}
	}
	for _, c := range []choices{own, typed} {
		for name, v := range c.Env { // the server chosen by the user, in place of the project's
			if reRoute.MatchString(name) && !own.hasKey() && !typed.hasKey() {
				env[name] = v
			}
		}
	}
	for _, kv := range a.environ(p, nil) {
		name, value, _ := strings.Cut(kv, "=")
		env[name] = value
	}
	// The third line stops them from switching the guard off. The last keeps the agents of a team in this
	// session: in a tmux pane they would be out of the sandbox.
	s := map[string]any{"hooks": hooks,
		"env":             env,
		"apiKeyHelper":    "",
		"disableAllHooks": false,
		"teammateMode":    "in-process",
	}
	if runtime.GOOS == "windows" {
		hooks["PreToolUse"] = hook("filter")
		if findGitBash() == "" {
			status = "& " + status
		}
		var deny []any
		rule := func(path string, tools ...string) {
			// C:\Users\x -> //c/Users/x, the form required by Claude Code's rules. In them [ ] is a choice of
			// characters: ? stands for the bracket.
			u := strings.NewReplacer("[", "?", "]", "?").Replace(filepath.ToSlash(path))
			if len(u) < 3 || u[1] != ':' {
				return
			}
			u = "//" + strings.ToLower(u[:1]) + strings.TrimSuffix(u[2:], "/")
			for _, t := range tools {
				deny = append(deny, t+"("+u+")", t+"("+u+"/**)")
			}
		}
		for _, v := range a.hidden(r, p) {
			rule(v, "Read", "Edit")
		}
		// Without a sandbox, the registry and the hooks must at least be protected from Claude's
		// changes.
		rule(a.Conf, "Edit")
		s["permissions"] = map[string]any{"deny": deny}
	}
	s["statusLine"] = map[string]any{"type": "command", "command": status}
	merge(base, s)
	// With extra settings the file differs at every launch: the name depends on the content.
	name := "claude-" + p.ID
	if extra != "" {
		b, err := json.Marshal(base)
		if err != nil {
			return "", err
		}
		name += fmt.Sprintf("-%x", sha256.Sum256(b))[:13]
	}
	f := filepath.Join(a.Conf, name+".json")
	a.cleanSettings()
	return f, writeJSON(f, base)
}

// typedChoices are those in the settings given with --settings.
func typedChoices(base map[string]any) (c choices) {
	b, err := json.Marshal(base)
	if err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

// quote writes a word for the shell.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

var reOldSettings = regexp.MustCompile(`^claude-(.+)-[0-9a-f]{12}\.json$`)

// cleanSettings removes the files generated for a single launch and unused for a month. They are
// rewritten at every launch, so a session opened later still has its own.
func (a Environment) cleanSettings() {
	entries, _ := os.ReadDir(a.Conf)
	for _, v := range entries {
		if i, err := v.Info(); err == nil && reOldSettings.MatchString(v.Name()) && time.Since(i.ModTime()) > 30*24*time.Hour {
			_ = os.Remove(filepath.Join(a.Conf, v.Name())) // it is tried again at the next launch
		}
	}
}

// cleanTemp removes the temporary files of the sessions not used for a month: the system empties
// /tmp by itself, but not this folder.
func (a Environment) cleanTemp(p Profile) {
	d := a.tempDir(p)
	if d == "" {
		return
	}
	files := os.DirFS(d)
	used := func(f string) bool {
		i, err := fs.Stat(files, f)
		return err != nil || time.Since(i.ModTime()) < 30*24*time.Hour
	}
	sessions, _ := fs.Glob(files, "claude-*/*/*") // claude-USER/PROJECT/SESSION
	launches, _ := fs.Glob(files, "[0-9]*")       // see prepare
	for _, v := range append(sessions, launches...) {
		inner, _ := fs.Glob(files, v+"/*")
		if !slices.ContainsFunc(append(inner, v), used) {
			_ = os.RemoveAll(filepath.Join(d, v)) // it is tried again at the next launch
		}
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// covered lists what the Linux sandbox hides, outermost folders first. bubblewrap does not mount over
// a link, so only real paths count; and it cannot mount inside a folder that is already hidden.
func (a Environment) covered(r Registry, p Profile) []string {
	var all []string
	for _, v := range a.hidden(r, p) {
		v = followLinks(v)
		// On a disk that ignores capitals each way of writing a name is hidden by itself.
		if all = append(all, v); responds(v) {
			all = append(all, realName(v))
		}
	}
	slices.Sort(all)
	data := realPath(a.Data)
	var v []string
	for _, x := range all {
		if !inside(x, data) && !slices.ContainsFunc(v, func(y string) bool { return inside(x, y) }) {
			v = append(v, x)
		}
	}
	return v
}

// bwrapArgs builds the Linux sandbox: everything stays as it is, except what belongs to the other
// accounts.
func (a Environment) bwrapArgs(r Registry, p Profile) []string {
	conf := realPath(a.Conf)
	args := []string{"--die-with-parent", "--dev-bind", "/", "/", "--ro-bind", conf, conf}
	_ = os.MkdirAll(conf, 0o700)
	// Shown in place of a folder, nobody can open it: bubblewrap 0.4 cannot give a mode to a tmpfs. In the home,
	// where the programs that make copies complain about what they cannot read, only if there is no other place.
	empty := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "accountfence-hidden")
	if filepath.IsAbs(empty) {
		_ = os.Mkdir(empty, 0)
	}
	if !filepath.IsAbs(empty) || !exists(empty) {
		empty = filepath.Join(conf, "hidden")
		_ = os.Mkdir(empty, 0) // without it bubblewrap does not start
	}
	for _, v := range a.covered(r, p) {
		if !responds(v) {
			continue // it is hidden when it answers again: see keepHidden
		}
		info, err := os.Stat(v)
		switch {
		case err != nil: // it is hidden if it appears later: see keepHidden
		case info.IsDir():
			args = append(args, "--ro-bind", empty, v)
		default:
			args = append(args, "--ro-bind", "/dev/null", v)
		}
	}
	// The whole folder is masked, so profiles created later are left out too.
	if data := realPath(a.Data); exists(data) {
		args = append(args, "--tmpfs", data)
		if !p.Default {
			own := filepath.Join(data, p.ID)
			args = append(args, "--bind", own, own)
		}
		args = append(args, "--remount-ro", data)
	}
	for file, copied := range sshFiles(a.Home, filepath.Join(conf, "ssh")) {
		args = append(args, "--ro-bind", copied, file)
	}
	return args
}

// command prepares the run of a program inside the profile.
func (a Environment) command(r Registry, p Profile, argv []string) (*exec.Cmd, error) {
	// What does not exist cannot be hidden: without the Data folder, an account added while this session
	// is open would be in view. The folder of this account is missing after restoring only the registry.
	for _, d := range []string{a.Data, a.configDir(p)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	_ = os.MkdirAll(a.serverLogs(), 0o700) // where we cannot, the Claude of another account cannot either
	exe, err := executable()
	if err != nil {
		return nil, err
	}
	// Hidden along with its folder, AccountFence could not check the session, nor Claude start. The latter
	// is in ~/.claude/local for those who installed it long ago.
	for _, v := range a.hidden(r, p) {
		for name, file := range map[string]string{"AccountFence": exe, "Claude Code": argv[0]} {
			if runtime.GOOS != "windows" && filepath.IsAbs(file) && inside(followLinks(file), v) {
				return nil, errf("%s is in %s, which this account cannot see: install it again, or move it elsewhere", name, v)
			}
		}
	}
	switch runtime.GOOS {
	case "linux":
		bwrap, err := exec.LookPath("bwrap")
		if err != nil {
			return nil, errf("bubblewrap, which keeps the accounts apart, is missing: sudo apt install bubblewrap (or your distribution's package)")
		}
		argv = append(append(append([]string{bwrap}, a.bwrapArgs(r, p)...), "--", exe, "--inside"), argv...)
	case "darwin":
		argv = append([]string{sandboxExec, "-p", a.macProfile(r, p)}, argv...)
	case "windows":
	default:
		return nil, errf("unsupported system")
	}
	c := exec.Command(argv[0], argv[1:]...)
	c.Env = append(a.environ(p, os.Environ()), launchVar+"="+strconv.Itoa(os.Getpid()))
	return c, nil
}

// run starts c in our terminal and waits for it; meanwhile what hidden lists stays hidden. Without
// hidden, c is not in a sandbox.
func run(c *exec.Cmd, hidden func() []string) int {
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	// Ctrl+C already reaches Claude from the terminal: here it only has to be ignored. The close
	// request from VS Code instead reaches only us and must be passed on to Claude, which then
	// saves the session.
	signals := make(chan os.Signal, 4)
	claude, err := launch(c, hidden, signals, os.Interrupt, syscall.SIGHUP, syscall.SIGTERM)
	if err == nil {
		go func() {
			for s := range signals {
				if s != os.Interrupt {
					_ = claude.Signal(s) // if it has already ended there is nothing to do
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
		fmt.Fprintln(os.Stderr, tr("Error:"), err)
		return 1
	}
	return 0
}

// debProgram is the only one that has the permission of AppArmor: see packaging/apparmor.
const debProgram = "/usr/bin/accountfence"

// checkSandbox checks that the sandbox really works on this system, with the options that are used.
func checkSandbox() error {
	switch runtime.GOOS {
	case "darwin":
		if out, err := exec.Command(sandboxExec, "-p", "(version 1)(allow default)", "/usr/bin/true").CombinedOutput(); err != nil {
			return errf("the macOS sandbox does not start: %s", strings.TrimSpace(string(out)))
		}
		return nil
	case "windows":
		return nil
	}
	b, err := exec.LookPath("bwrap")
	if err != nil {
		return errf("bubblewrap is missing: sudo apt install bubblewrap")
	}
	// A disk that does not respond can stop bubblewrap too.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, b, "--die-with-parent", "--dev-bind", "/", "/", "--tmpfs", "/tmp", "--remount-ro", "/tmp", "true")
	c.WaitDelay = time.Second
	out, err := c.CombinedOutput()
	if ctx.Err() != nil {
		return errf("bubblewrap does not finish: maybe a disk is not responding. Connect it again, or detach it")
	}
	if exe, _ := executable(); err != nil && exe != debProgram && exists(debProgram) {
		return errf("this is an old copy of AccountFence, in %s, which comes before the installed one: delete it and open AccountFence again", exe)
	}
	if err != nil {
		return errf("bubblewrap cannot isolate programs on this system (%s). See the note about the sandbox in the README", strings.TrimSpace(string(out)))
	}
	return nil
}

// actualEmail reads the account from Claude's file or, right after the login, asks Claude for it.
func (a Environment) actualEmail(r Registry, p Profile) string {
	if e := a.signedInEmail(p); e != "" {
		return e
	}
	bin, err := findClaude(a.Home)
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, bin, "auth", "status")
	c.WaitDelay = time.Second // a program it leaves behind must not hold us up
	c.Env = a.environ(p, os.Environ())
	hideWindow(c)
	var d struct {
		Email string `json:"email"`
	}
	// Without a readable answer the email stays empty, which means "not signed in".
	if out, err := c.Output(); err == nil || errors.Is(err, exec.ErrWaitDelay) {
		_ = json.Unmarshal(out, &d)
	}
	return d.Email
}

// oldestClaude is the first version whose checks hold on Windows, where they are all there is: the ones
// before 2.1.139 ignore the arguments of the hooks, those before 2.1.162 part of the rules on paths, and
// those before 2.1.295 go on when a hook fails.
var oldestClaude = []int{2, 1, 295}

// checkClaude refuses what would silently leave a session on Windows without protection.
func checkClaude(bin string, args []string) error {
	for _, x := range []string{"--bare", "--safe-mode"} {
		if !slices.Contains(args, x) {
			continue
		}
		if runtime.GOOS == "windows" {
			return errf("with %s Claude does not run AccountFence's checks, which on Windows are the only protection of the other accounts", x)
		}
		fmt.Fprint(os.Stderr, tr("Note: with %s Claude does not run the checks at every message: look at the account with /status.\n", x))
	}
	if runtime.GOOS != "windows" {
		return nil // there is the sandbox, and the hooks are written in a form that every version runs
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, bin, "--version")
	c.WaitDelay = time.Second
	hideWindow(c)
	out, err := c.Output()
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return nil // the real error comes when it is started
	}
	v := make([]int, 3)
	if n, _ := fmt.Sscanf(string(out), "%d.%d.%d", &v[0], &v[1], &v[2]); n == 3 && slices.Compare(v, oldestClaude) < 0 {
		return errf("Claude Code %d.%d.%d is too old: it can skip AccountFence's checks. Update it with: claude update (in VS Code, update the Claude Code extension)", v[0], v[1], v[2])
	}
	return nil
}

// Subcommands that do not open a session: they do not accept --settings and are needed even
// without a login.
var serviceCommands = map[string]bool{"auth": true, "update": true, "doctor": true, "install": true, "mcp": true, "plugin": true, "daemon": true,
	"-v": true, "--version": true, "-h": true, "--help": true}

func isService(args []string) bool {
	// The VS Code extension puts options first: --setting-sources user workspace-trust.
	for i := range args {
		if args[i] == "workspace-trust" && i > 0 && args[0] == "--setting-sources" {
			return true
		}
	}
	if len(args) > 1 && args[0] == "plugin" && args[1] == "eval" {
		return false // this one does open sessions
	}
	return len(args) > 0 && (serviceCommands[args[0]] || args[0] == "workspace-trust")
}

func (a Environment) start(id string, index int, args []string) (int, error) {
	r, err := a.load()
	if err != nil {
		return 1, err
	}
	i, err := r.find(id)
	if err != nil {
		return 1, err
	}
	p := r.Profiles[i]
	bin, err := findClaude(a.Home)
	if err != nil {
		return 1, err
	}
	if index >= 0 {
		if index >= len(p.Folders) {
			return 1, errf("the folder does not exist")
		}
		if err := os.Chdir(p.Folders[index]); err != nil {
			return 1, err
		}
	}
	return a.session(r, p, []string{bin}, args)
}

var reFolder = regexp.MustCompile(`"cwd":("(?:[^"\\]|\\.)*")`)

// resume goes on with a conversation, given the line that Claude leaves in the terminal: see environ.
func (a Environment) resume(args []string) (int, error) {
	r, err := a.load()
	if err != nil {
		return 1, err
	}
	if len(args) == 0 {
		return 1, errf("no account has this conversation")
	}
	for _, p := range r.Profiles {
		projects := filepath.Join(a.configDir(p), "projects")
		folders, _ := os.ReadDir(projects)
		for _, f := range folders {
			b, err := os.ReadFile(filepath.Join(projects, f.Name(), args[0]+".jsonl"))
			if err != nil || !f.IsDir() { // a link leads to the conversations of another account: see linkHistory
				continue
			}
			var dir string
			if m := reFolder.FindSubmatch(b); m != nil && json.Unmarshal(m[1], &dir) == nil {
				_ = os.Chdir(dir) // it can have been deleted
			}
			return a.start(p.ID, -1, append([]string{"--resume"}, args...))
		}
	}
	return 1, errf("no account has this conversation")
}

// session starts argv inside the profile, after checking the folder and the account.
func (a Environment) session(r Registry, p Profile, argv, args []string) (int, error) {
	// The login runs outside the sandbox, and away from any project: the browser it opens would stay
	// inside for as long as it is used or, if it is a snap, would not start.
	if len(args) > 0 && args[0] == "auth" {
		c := exec.Command(argv[0], append(argv[1:], args...)...)
		c.Dir, c.Env = a.configDir(p), a.environ(p, os.Environ())
		if err := os.MkdirAll(c.Dir, 0o700); err != nil {
			return 1, err
		}
		n := run(c, nil)
		if n == 0 && len(args) > 1 && args[1] == "login" { // the organization is the one just chosen in the browser
			return n, a.keepOrg(p)
		}
		return n, nil
	}
	if err := checkSandbox(); err != nil {
		return 1, err
	}
	dir, err := os.Getwd()
	if err != nil {
		return 1, err
	}
	if v, err := filepath.EvalSymlinks(dir); err == nil {
		dir = v
	}
	if !isService(args) {
		if err := checkClaude(argv[0], args); err != nil {
			return 1, err
		}
		if x := r.owner(dir); x != nil && x.ID != p.ID {
			return 1, errf("%s belongs to the profile %s, not to %s", dir, x.Name, p.Name)
		} else if x == nil {
			fmt.Fprint(os.Stderr, tr("Note: %s is not assigned to any profile, so every account can see it.\n", dir))
		}
		if err := a.checkAccount(r, p); err != nil {
			return 1, err
		}
		if p.Org == "" && a.signedIn(p).OrganizationUuid != "" {
			_ = a.keepOrg(p) // it is tried again at the next launch
		}
		for _, x := range r.Profiles {
			for _, c := range x.missing() {
				if x.ID != p.ID {
					fmt.Fprint(os.Stderr, tr("Note: %s, which belongs to %s, is not there. If you moved it, every account can see it: choose it again in AccountFence.\n", c, x.Name))
				}
			}
		}
		if p.Default {
			a.linkHistory(p, dir) // it only takes away the link of the account that had this folder before
		}
		var extra string
		args, extra = extractSettings(args)
		f, err := a.settings(r, p, extra)
		if err != nil {
			return 1, err
		}
		typed, _ := readSettings(extra)
		var ignored []string
		for _, kv := range a.overrides(p, dir, typedChoices(typed)) {
			name, _, _ := strings.Cut(kv, "=")
			ignored = append(ignored, name)
		}
		if ignored = slices.Compact(ignored); len(ignored) > 0 {
			fmt.Fprint(os.Stderr, tr("Note: Claude ignores %s, found in its settings: this session uses %s.\n", strings.Join(ignored, ", "), p.Email))
		}
		// For a single value of the wrong type Claude leaves out the whole file, our checks included. If they do
		// not run without it either, it is the company that does not want them.
		if extra != "" && !a.runsHooks(r, p, f) {
			if plain, err := a.settings(r, p, ""); err != nil || a.runsHooks(r, p, plain) {
				return 1, errf("Claude does not accept the settings given with --settings: with them it would not run the checks")
			}
			fmt.Fprintln(os.Stderr, "⚠", noChecks())
		}
		if len(args) > 0 && (args[0] == "remote-control" || args[0] == "rc") {
			argv, args = append(argv, args[0]), args[1:] // it refuses the options that come before its name
		}
		argv = append(argv, "--settings", f)
		a.cleanTemp(p)
	}
	c, err := a.command(r, p, append(argv, args...))
	if err != nil {
		return 1, err
	}
	return run(c, func() []string {
		// A folder assigned meanwhile to another account disappears from here right away.
		if v, err := a.load(); err == nil {
			r = v
		}
		return a.covered(r, p)
	}), nil
}

func (a Environment) login(id string) (int, error) {
	r, err := a.load()
	if err != nil {
		return 1, err
	}
	i, err := r.find(id)
	if err != nil {
		return 1, err
	}
	p := r.Profiles[i]
	fmt.Print(tr("Signing in to the profile %s.\nIn the browser, check that the account open on claude.ai is %s: if it is another one, copy the link\nto a private window or to another browser profile.\n\n", p.Name, p.Email))
	if n, err := a.start(p.ID, -1, []string{"auth", "login", "--email", p.Email}); err != nil || n != 0 {
		return n, err
	}
	if e := a.actualEmail(r, p); !strings.EqualFold(e, p.Email) {
		return 1, errors.New(accountMessage(p, e))
	}
	fmt.Print(tr("\nDone: %s is signed in as %s.\n", p.Name, p.Email))
	if f, err := a.settings(r, p, ""); err == nil && checkSandbox() == nil && !a.runsHooks(r, p, f) {
		fmt.Println("⚠", noChecks())
	}
	return 0, nil
}

// checkAccount gives an error when the login is not the one of the profile.
func (a Environment) checkAccount(r Registry, p Profile) error {
	v := a.signedIn(p)
	if v.EmailAddress == "" {
		v.EmailAddress = a.actualEmail(r, p)
	}
	if !strings.EqualFold(v.EmailAddress, p.Email) {
		return errors.New(accountMessage(p, v.EmailAddress))
	}
	if o := p.otherOrg(v); o != "" {
		return errf("the profile %s is signed in to another organization with the same email: %s. To go back, or to stay with this one, sign in again: accountfence login %s", p.Name, o, p.ID)
	}
	return nil
}

func accountMessage(p Profile, found string) string {
	if found == "" {
		return tr("The profile %s is not signed in. Sign in from the AccountFence window, or with: accountfence login %s", p.Name, p.ID)
	}
	return tr("The profile %s is signed in as %s instead of %s. Sign in again from the AccountFence window, or with: accountfence login %s", p.Name, found, p.Email, p.ID)
}
