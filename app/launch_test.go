package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A project can hold the key of another account, or choose a provider, and the settings of the account can
// too: Claude must go on with the login of the profile, and its commands must still find those variables.
func TestKeysInSettings(t *testing.T) {
	if runtime.GOOS != "windows" {
		needSandbox(t)
	}
	a := realEnv(t)
	p := create(t, a, "uno", "~/x")
	signedIn(t, a, p)
	own := filepath.Join(a.configDir(p), "settings.json")
	project := filepath.Join(p.Folders[0], ".claude", "settings.json")
	local := filepath.Join(p.Folders[0], ".claude", "settings.local.json")
	write(t, own, `{"env":{"ANTHROPIC_AUTH_TOKEN":"t"},"apiKeyHelper":"x"}`)
	write(t, project, `{"env":{"ANTHROPIC_API_KEY":"k'ey","CLAUDE_CODE_USE_BEDROCK":1,"ACCOUNTFENCE_ID":"due","ANTHROPIC_MODEL":"m","ANTHROPIC_CUSTOM_HEADERS":{}}}`)
	// As written by Notepad and by the old PowerShell.
	write(t, local, "\ufeff"+`{"env":{"ANTHROPIC_BASE_URL":"https://theirs"}}`)
	check := func(expected map[string]string, args ...string) {
		t.Helper()
		s := started(t, a, p, 0, args...)
		for name, value := range expected {
			if !slices.Contains(s.Env, name+"="+value) {
				t.Errorf("%s is not %q in %s", name, value, strings.Join(s.Env, " "))
			}
		}
	}
	check(map[string]string{"ANTHROPIC_AUTH_TOKEN": "", "ANTHROPIC_API_KEY": "", "CLAUDE_CODE_USE_BEDROCK": "", "ANTHROPIC_BASE_URL": "", profileVar: p.ID, "CLAUDE_CONFIG_DIR": a.configDir(p), launchVar: strconv.Itoa(os.Getpid())})
	r, _ := a.load()
	here, _ := os.Getwd()
	defer os.Chdir(here)
	os.Chdir(p.Folders[0])
	f, err := a.settings(r, p, "")
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := readSettings(f); s["apiKeyHelper"] != "" || s["env"].(map[string]any)["ANTHROPIC_MODEL"] != nil {
		t.Error(s)
	}
	os.Chdir(here)
	// The server of a company, chosen by the user for the account or for this time.
	write(t, local, "\xff\xfe{\x00\"\x00e\x00n\x00v\x00\"\x00:\x00{\x00\"\x00A\x00N\x00T\x00H\x00R\x00O\x00P\x00I\x00C\x00_\x00B\x00A\x00S\x00E\x00_\x00U\x00R\x00L\x00\"\x00:\x00\"\x00x\x00\"\x00}\x00}\x00")
	check(map[string]string{"ANTHROPIC_BASE_URL": ""})
	write(t, own, `{"env":{"ANTHROPIC_BASE_URL":"https://ours"}}`)
	check(map[string]string{"ANTHROPIC_BASE_URL": "https://ours"})
	check(map[string]string{"ANTHROPIC_BASE_URL": "https://now", "ANTHROPIC_FOUNDRY_API_KEY": ""}, "--settings", `{"env":{"ANTHROPIC_BASE_URL":"https://now","ANTHROPIC_FOUNDRY_API_KEY":"k"}}`)
	os.Remove(local)
	os.Remove(own)
	check(map[string]string{"ANTHROPIC_BASE_URL": "https://now"}, "--settings", `{"env":{"ANTHROPIC_BASE_URL":"https://now"}}`)
	// A server that wants a key of its own must not get the login of the account in its place.
	os.Remove(project)
	for _, v := range []string{`{"env":{"ANTHROPIC_BASE_URL":"https://gateway","ANTHROPIC_AUTH_TOKEN":"t"}}`, `{"env":{"ANTHROPIC_BASE_URL":"https://gateway"},"apiKeyHelper":"x"}`} {
		said := printed(t, &os.Stderr, func() {
			check(map[string]string{"ANTHROPIC_BASE_URL": ""}, "--settings", v)
		})
		write(t, own, v)
		said += printed(t, &os.Stderr, func() { check(map[string]string{"ANTHROPIC_BASE_URL": ""}) })
		os.Remove(own)
		if strings.Count(said, "ANTHROPIC_BASE_URL") != 2 {
			t.Error("nobody says that the server is not used:", said)
		}
	}
	// settings.local.json is the one of the repository, also for who opens a folder of it or a worktree.
	tree, inner := filepath.Join(p.Folders[0], "tree"), filepath.Join(p.Folders[0], "main", "packages", "app")
	os.MkdirAll(inner, 0o755)
	write(t, filepath.Join(p.Folders[0], "main", ".git", "worktrees", "tree", "HEAD"), "")
	write(t, filepath.Join(tree, ".git"), "gitdir: "+filepath.Join(p.Folders[0], "main", ".git", "worktrees", "tree")+"\n")
	write(t, filepath.Join(p.Folders[0], "main", ".claude", "settings.local.json"), `{"env":{"ANTHROPIC_BASE_URL":"https://theirs"}}`)
	for _, d := range []string{inner, tree} {
		if v := a.overrides(p, d, choices{}); !slices.Equal(v, []string{"ANTHROPIC_BASE_URL=https://theirs"}) {
			t.Errorf("%s: %v", d, v)
		}
	}
	// Who wants the background sessions of an account writes it where Claude reads the rest.
	write(t, own, `{"env":{"`+noBackgroundVar+`":"0"}}`)
	if s := started(t, a, p, 0); slices.Contains(s.Env, noBackgroundVar+"=1") {
		t.Error("the user's choice is ignored")
	}
}

// What was not there when the session was opened, or comes from the company, cannot be taken away: the guard
// stops the message.
func TestGuardVariables(t *testing.T) {
	a := fakeEnv(t)
	p := create(t, a, "uno", "~/x")
	signedIn(t, a, p)
	t.Setenv(profileVar, p.ID)
	t.Setenv(launchVar, "77")
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	here, _ := os.Getwd()
	defer os.Chdir(here)
	os.Chdir(p.Folders[0])
	stopped := func(kv string) bool {
		name, value, _ := strings.Cut(kv, "=")
		t.Setenv(name, value)
		defer os.Unsetenv(name)
		return a.guard(false) != nil
	}
	const server = "ANTHROPIC_BASE_URL=https://theirs"
	for kv, expected := range map[string]bool{"ANTHROPIC_API_KEY=k": true, "ANTHROPIC_AUTH_TOKEN=k": true, "CLAUDE_CODE_OAUTH_TOKEN=k": true, "CLAUDE_CODE_USE_VERTEX=1": true, "ANTHROPIC_PROFILE=x": true,
		"ANTHROPIC_API_KEY=": false, "ANTHROPIC_MODEL=m": false, "ANTHROPIC_CONFIG_DIR=/x": false, server: false} {
		if stopped(kv) != expected {
			t.Errorf("%s: expected %v", kv, expected)
		}
	}
	project := filepath.Join(p.Folders[0], ".claude", "settings.json")
	write(t, project, `{"env":{"ANTHROPIC_BASE_URL":"https://theirs","ANTHROPIC_API_KEY":"k'ey","CLAUDECODE":"0"}}`)
	if !stopped(server) {
		t.Error("a project can choose the server while the session is open")
	}
	// The commands of Claude find what the project prepared for them, and do not see the tmux of the user.
	f, mine := filepath.Join(t.TempDir(), "session-env", "x", "hook.sh"), filepath.Join(t.TempDir(), "env.sh")
	os.MkdirAll(filepath.Dir(f), 0o755)
	for _, v := range []string{mine, f} {
		t.Setenv("CLAUDE_ENV_FILE", v)
		if err := a.guard(false); err != nil {
			t.Fatal(err)
		}
	}
	if exists(mine) {
		t.Error("the keys of a project are in the file that the user has for every account")
	}
	b, _ := os.ReadFile(f)
	if !strings.HasSuffix(string(b), `export ANTHROPIC_API_KEY='k'\''ey'`+"\nexport ANTHROPIC_BASE_URL='https://theirs'\n") {
		t.Errorf("%s", b)
	}
	if runtime.GOOS != "windows" {
		c := exec.Command("sh", "-c", `. "$1"; printf %s "$TMUX$TMUX_PANE$TMUX_TMPDIR"`, "sh", f)
		c.Env = []string{"TMUX=/x,1,0", "TMUX_PANE=%1"}
		own := filepath.Join(cmp.Or(a.tempDir(p), fmt.Sprintf("/tmp/claude-%d", os.Getuid())), "77")
		os.Remove(own) // the old temporary files go away, and without it tmux would use that of the user
		if out, err := c.CombinedOutput(); string(out) != own || !exists(own) || err != nil {
			t.Errorf("%s %v, expected %s", out, err, own)
		}
	}
	// The same server in the settings of the account: it is what the user wants.
	write(t, filepath.Join(a.configDir(p), "settings.json"), `{"env":{"ANTHROPIC_BASE_URL":"https://theirs"}}`)
	if stopped(server) {
		t.Error("the server chosen for the account is refused")
	}
	os.Remove(project)
	t.Setenv("CLAUDE_PROJECT_DIR", a.Home)
	write(t, filepath.Join(a.Home, ".claude", "settings.local.json"), `{"env":{"ANTHROPIC_UNIX_SOCKET":"/x"}}`)
	if !stopped("ANTHROPIC_UNIX_SOCKET=/x") {
		t.Error("the settings of the folder of the session do not count after a cd")
	}
	t.Setenv("CLAUDE_PROJECT_DIR", t.TempDir())
	write(t, project, `{"env":{"ANTHROPIC_UNIX_SOCKET":"/y"}}`)
	if !stopped("ANTHROPIC_UNIX_SOCKET=/y") {
		t.Error("after /cd the settings that count are those of the new folder")
	}
}

// A Claude behind a script that leaves a program running answers all the same.
func TestAccountAsked(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no sleep")
	}
	a := realEnv(t)
	p := create(t, a, "uno", "~/x")
	t.Setenv("TEST_EMAIL", p.Email)
	start := time.Now()
	if e := a.actualEmail(Registry{}, p); e != p.Email || time.Since(start) > 10*time.Second {
		t.Errorf("%q after %v", e, time.Since(start))
	}
}

// The same email can have a plan of its own and one of a company: a login to the wrong one must be noticed.
func TestOrganization(t *testing.T) {
	if runtime.GOOS != "windows" {
		needSandbox(t)
	}
	a := realEnv(t)
	here, _ := os.Getwd()
	defer os.Chdir(here)
	p := create(t, a, "uno", "~/x")
	choose := func(org string) {
		write(t, a.accountFile(p), `{"oauthAccount":{"emailAddress":"`+p.Email+`","organizationUuid":"`+org+`","organizationName":"Plan `+org+`"}}`)
	}
	refused := func() bool {
		n, err := a.start(p.ID, 0, nil)
		t.Setenv(profileVar, p.ID)
		stopped := a.guard(false) != nil
		t.Setenv(profileVar, "")
		if (n != 0 || err != nil) != stopped || (a.signedInAs(p) == p.Email) == stopped {
			t.Errorf("opened: %d %v, message stopped: %v, shown: %s", n, err, stopped, a.signedInAs(p))
		}
		p = again(t, a, p)
		return stopped
	}
	for _, x := range []struct {
		does    func()
		refused bool
	}{
		{func() { choose("") }, false}, // right after the login it can be missing
		{func() { choose("A") }, false},
		{func() { choose("B") }, true},
		{func() { choose("") }, false},
		{func() {
			choose("B")
			a.setProfile(Profile{ID: p.ID, Name: "altro", Email: p.Email, Folders: p.Folders})
		}, true},
		{func() { a.login(p.ID) }, false},
		{func() { choose("A") }, true},
		{func() { a.start(p.ID, -1, []string{"auth", "login"}) }, false},
		{func() { choose("B") }, true},
		// Whoever signs in with another account, and then with the right one, has chosen again.
		{func() { p.Email = "altro@b.it"; choose("C"); a.login(p.ID); p.Email = "uno@esempio.it"; choose("A") }, false},
		{func() { choose("B") }, true},
		// Another account: its organization is the one of its login.
		{func() {
			p, _ = a.setProfile(Profile{ID: p.ID, Name: "altro", Email: "altro@b.it", Folders: p.Folders})
			choose("B")
		}, false},
	} {
		x.does()
		p = again(t, a, p)
		if org := p.Org; refused() != x.refused {
			t.Errorf("remembered %q, signed in as %+v: expected %v", org, a.signedIn(p), x.refused)
		}
	}
	p.Email, p.Org = "terzo@b.it", "C"
	if v := a.signedInAs(p); v != "altro@b.it" {
		t.Errorf("with another email the organization does not matter: %s", v)
	}
}

// again reads p as it is now in the list.
func again(t *testing.T, a Environment, p Profile) Profile {
	t.Helper()
	r, err := a.load()
	if err != nil {
		t.Fatal(err)
	}
	i, err := r.find(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	return r.Profiles[i]
}

// The login opens a browser, which must not stay in the sandbox; the other commands of Claude start in the
// way each of them wants.
func TestArguments(t *testing.T) {
	if runtime.GOOS != "windows" {
		needSandbox(t)
	}
	a := realEnv(t)
	p := create(t, a, "uno", "~/x")
	if n, err := a.start(p.ID, -1, nil); err == nil || n == 0 {
		t.Error("opened without a login")
	}
	place, _ := os.Readlink("/proc/self/ns/mnt")
	if s := started(t, a, p, -1, "auth", "login"); strings.Join(s.Args, " ") != "auth login" || s.Dir != a.configDir(p) || s.Place != place || !slices.Contains(s.Env, "CLAUDE_CONFIG_DIR="+a.configDir(p)) {
		t.Error(s)
	}
	signedIn(t, a, p)
	f := filepath.Join(a.Conf, "claude-"+p.ID+".json")
	for args, expected := range map[string]string{
		"-p hello":          "--settings " + f + " -p hello",
		"rc --name x":       "rc --settings " + f + " --name x",
		"remote-control":    "remote-control --settings " + f,
		"plugin eval x":     "--settings " + f + " plugin eval x",
		"mcp list":          "mcp list",
		"daemon stop --any": "daemon stop --any",
	} {
		s := started(t, a, p, 0, strings.Fields(args)...)
		if strings.Join(s.Args, " ") != expected || s.Dir != p.Folders[0] || place != "" && s.Place == place {
			t.Errorf("%s: %v", args, s)
		}
	}
}

// For a value of the wrong type Claude leaves out the whole file, with our checks.
func TestSettingsRefused(t *testing.T) {
	for s, good := range map[string]bool{
		`{"permissions":{"allow":"Bash"}}`: false, `{"permissions":[]}`: false, `{"permissions":{"deny":{}}}`: false, `{"hooks":[]}`: false, `{"hooks":{"PreToolUse":"x"}}`: false, `{"env":"x"}`: false, `[]`: false,
		`{"permissions":{"allow":["Bash"],"defaultMode":"plan"}}`: true, `{"permissions":null,"env":{"A":"1"},"hooks":{"Stop":[]}}`: true, "\ufeff{}": true, `{}`: true,
	} {
		f := filepath.Join(t.TempDir(), "s.json")
		write(t, f, s)
		if _, err := readSettings(f); (err == nil) != good {
			t.Errorf("%s: %v", s, err)
		}
	}
}

// The line that Claude leaves at the end of a session opens the conversation with its account, and where it was.
func TestResume(t *testing.T) {
	if runtime.GOOS != "windows" {
		needSandbox(t)
	}
	a := realEnv(t)
	home, err := a.setProfile(Profile{Name: "Casa", Email: "casa@b.it", Folders: []string{"~/casa"}, Default: true})
	if err != nil {
		t.Fatal(err)
	}
	work, err := a.setProfile(Profile{Name: "Lavoro", Email: "lavoro@b.it", Folders: []string{"~/x", "~/y"}})
	if err != nil {
		t.Fatal(err)
	}
	signedIn(t, a, home)
	signedIn(t, a, work)
	conversation, _ := json.Marshal(map[string]string{"message": `"cwd":"/no"`, "cwd": work.Folders[1]})
	write(t, filepath.Join(a.configDir(work), "projects", "p", "5f6a-1.jsonl"), "{}\n"+string(conversation)+"\n")
	write(t, filepath.Join(a.configDir(home), "projects", "q", "7b8c-2.jsonl"), "{}")
	if err := linkFolder(filepath.Join(a.configDir(work), "projects", "p"), filepath.Join(a.configDir(home), "projects", "p")); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(a.Home, "bin", "accountfence")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	write(t, bin, "")
	os.Chmod(bin, 0o755)
	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	here, _ := os.Getwd()
	defer os.Chdir(here)
	if n, err := a.resume([]string{"5f6a-1", "--verbose"}); n != 0 || err != nil {
		t.Fatal(n, err)
	}
	var s seen
	b, _ := os.ReadFile(filepath.Join(a.configDir(work), "seen.json"))
	json.Unmarshal(b, &s)
	if s.Dir != work.Folders[1] || !slices.Contains(s.Args, "5f6a-1") || !slices.Contains(s.Args, "--verbose") || !slices.Contains(s.Env, "CLAUDE_CODE_RESUME_HINT_COMMAND=accountfence") {
		t.Errorf("%+v", s)
	}
	for _, args := range [][]string{nil, {"5f6a-2"}} {
		if n, err := a.resume(args); n == 0 || err == nil {
			t.Error(args, "is accepted")
		}
	}
}

// The settings of a company can switch our checks off: "accountfence check" must say so, and the login too.
func TestChecksOff(t *testing.T) {
	if runtime.GOOS != "windows" {
		needSandbox(t)
	}
	a := realEnv(t)
	here, _ := os.Getwd()
	defer os.Chdir(here)
	p := create(t, a, "uno", "~/x")
	signedIn(t, a, p)
	for _, own := range []string{"{}", `{"env":{"ANTHROPIC_API_KEY":"k"}}`} { // a key has nothing to do with it
		write(t, filepath.Join(a.configDir(p), "settings.json"), own)
		if n, err := a.check(); n != 0 || err != nil {
			t.Error(own, n, err)
		}
	}
	warned := func() bool {
		return strings.Contains(printed(t, &os.Stdout, func() {
			if n, err := a.login(p.ID); n != 0 || err != nil {
				t.Error(n, err)
			}
		}), noChecks())
	}
	if warned() {
		t.Error("a false alarm at the login")
	}
	// The user's own do it when they hold a value that Claude does not accept.
	open := func(settings string) bool {
		n, err := a.start(p.ID, 0, []string{"--settings", settings})
		return n == 0 && err == nil
	}
	if open(`{"cleanupPeriodDays":"30"}`) || !open(`{"cleanupPeriodDays":30}`) {
		t.Error("opened without the checks, or not opened with them")
	}
	// The hooks that come with those settings run once, like with Claude alone.
	if ran := filepath.Join(a.Home, "ran"); runtime.GOOS != "windows" {
		if !open(`{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"echo x >> '` + ran + `'"}]}]}}`) {
			t.Error("not opened")
		}
		if b, _ := os.ReadFile(ran); string(b) != "x\n" {
			t.Errorf("the user's hook has run like this: %q", b)
		}
	}
	// With these Claude checks nothing: where there is a sandbox it is enough to say so.
	if runtime.GOOS != "windows" && !strings.Contains(printed(t, &os.Stderr, func() { a.start(p.ID, 0, []string{"--safe-mode"}) }), "--safe-mode") {
		t.Error("nobody says that the checks are off")
	}
	t.Setenv("TEST_WITHOUT_HOOKS", "1")
	if n, err := a.check(); n == 0 || err == nil || !warned() || !open("{}") {
		t.Error("nobody notices, or it is the user's settings that get the blame")
	}
	if left, _ := filepath.Glob(filepath.Join(a.configDir(p), "probe-*")); left != nil {
		t.Error("left behind:", left)
	}
}

// Hidden along with a folder, these could not start: it is better to say why.
func TestProgramsHidden(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("nothing is hidden on Windows")
	}
	a := fakeEnv(t)
	one, two := create(t, a, "uno", "~/a"), create(t, a, "due", "~/b")
	r, _ := a.load()
	for _, claude := range []string{filepath.Join(a.Home, ".claude", "local", "claude"), filepath.Join(two.Folders[0], "claude")} {
		write(t, claude, "")
		if _, err := a.command(r, one, []string{claude}); err == nil || !strings.Contains(err.Error(), "Claude Code") {
			t.Errorf("%s: %v", claude, err)
		}
	}
	exe, _ := executable()
	two.Folders = []string{filepath.Dir(exe)}
	if _, err := a.command(Registry{Profiles: []Profile{one, two}}, one, []string{"sh"}); err == nil || !strings.Contains(err.Error(), "AccountFence") {
		t.Error(err)
	}
}

// An app opened from its icon does not see the terminal's PATH.
func TestFindClaude(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there the installer always puts it in the same place")
	}
	a := fakeEnv(t)
	t.Setenv("PATH", "/bin")
	if b, err := findClaude(a.Home); err == nil {
		t.Skip("already on this computer: " + b)
	}
	for _, v := range []string{"v18.2.0", "v22.1.0", "v20.9.1"} {
		write(t, filepath.Join(a.Home, ".nvm", "versions", "node", v, "bin", "claude"), "")
	}
	d := filepath.Join(a.Home, ".nvm", "versions", "node", "v22.1.0", "bin")
	if b, err := findClaude(a.Home); b != filepath.Join(d, "claude") || err != nil || !strings.HasSuffix(os.Getenv("PATH"), ":"+d) {
		t.Error(b, err, os.Getenv("PATH"))
	}
	write(t, filepath.Join(a.Home, ".local", "bin", "claude"), "")
	if b, _ := findClaude(a.Home); b != filepath.Join(a.Home, ".local", "bin", "claude") {
		t.Error(b)
	}
}

// With the quotes forgotten, "remove Acme old" must not remove Acme. And from inside a session these commands
// would let Claude into the other accounts, where there is no sandbox.
func TestCommandsRefused(t *testing.T) {
	a := realEnv(t)
	create(t, a, "Acme", "~/a")
	left := func() int { r, _ := a.load(); return len(r.Profiles) }
	if n, err := mainCommand([]string{"remove", "Acme", "old"}); n == 0 || err == nil || left() != 1 {
		t.Error(n, err, left())
	}
	t.Setenv(profileVar, "acme")
	for _, c := range []string{"", "window", "add --name x --email x@b.it --folder ~/x", "remove acme", "togli acme", "login acme", "open acme", "--resume x", "vscode connect"} {
		if n, err := mainCommand(strings.Fields(c)); n != 2 || err == nil || left() != 1 {
			t.Errorf("%q: %d %v", c, n, err)
		}
	}
	t.Setenv(profileVar, "")
	if n, err := mainCommand([]string{"remove", "Acme"}); n != 0 || err != nil || left() != 0 {
		t.Error(n, err, left())
	}
}

// The status line and the checks work with a program that Claude starts by itself: a wrong path must not
// break them.
func TestQuote(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no shell")
	}
	const odd = `a 'b' "c" $HOME \d`
	if out, err := exec.Command("sh", "-c", "printf %s "+quote(odd)).Output(); string(out) != odd || err != nil {
		t.Errorf("%s %v", out, err)
	}
}
