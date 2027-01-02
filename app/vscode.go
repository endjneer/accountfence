package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const vscodeKey = "claudeCode.claudeProcessWrapper"

// The VS Code setting accepts only a path, without arguments: under this name the program acts as
// the wrapper for the extension.
const vscodeName = "accountfence-vscode"

func startedByVSCode(arg0 string) bool {
	return strings.TrimSuffix(strings.ToLower(filepath.Base(arg0)), ".exe") == vscodeName
}

// fromVSCode starts Claude for the extension, with the profile the open folder belongs to.
func (a Environment) fromVSCode(args []string) (int, error) {
	r, err := a.load()
	if err != nil {
		return 1, err
	}
	dir, err := os.Getwd()
	if err != nil {
		return 1, err
	}
	if v, err := filepath.EvalSymlinks(dir); err == nil {
		dir = v
	}
	p := r.owner(dir)
	if p == nil {
		// Without an open folder the extension starts Claude in the home folder.
		if len(r.Profiles) > 0 && len(r.Profiles[0].Folders) > 0 && inside(a.Home, dir) {
			return 1, errf("no folder is open in VS Code. Use File > Open Folder and pick a folder of one of your accounts, such as %s", r.Profiles[0].Folders[0])
		}
		return 1, errf("%s does not belong to any profile: add it to one in AccountFence", dir)
	}
	// The first argument is the Claude bundled with the extension, when there is one.
	var argv []string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") && filepath.IsAbs(args[0]) {
		argv, args = args[:1:1], args[1:]
	} else {
		bin, err := findClaude(a.Home)
		if err != nil {
			return 1, err
		}
		argv = []string{bin}
	}
	a.linkHistory(*p, dir)
	return a.session(r, *p, argv, args)
}

var reSlug = regexp.MustCompile(`[^a-zA-Z0-9]`)

// linkHistory lets the extension find the profile's conversations. The extension reads the list by
// itself in ~/.claude/projects/FOLDER, whatever the profile: a link to the real ones goes there.
// If there is already a folder, it is the history of another account and is left alone.
func (a Environment) linkHistory(p Profile, dir string) {
	name := reSlug.ReplaceAllString(dir, "-")
	if len(name) > 143 { // beyond this, Claude Code shortens the name in its own way
		return
	}
	link := filepath.Join(a.Home, ".claude", "projects", name)
	actual := filepath.Join(a.configDir(p), "projects", name)
	if t, err := os.Readlink(link); err == nil {
		if t == actual || !inside(t, a.Data) {
			return
		}
		_ = os.Remove(link) // the folder has moved to another profile
	} else if _, err := os.Lstat(link); err == nil {
		return
	}
	if p.Default {
		return
	}
	// An error here only loses the list of past conversations: Claude starts anyway.
	if os.MkdirAll(actual, 0o700) == nil && os.MkdirAll(filepath.Dir(link), 0o700) == nil {
		_ = linkFolder(actual, link)
	}
}

// unlinkHistory removes the links of linkHistory that lead to a folder of ours. With nobody looking
// after them, Claude opened with the account of ~/.claude would write its conversations there.
func (a Environment) unlinkHistory(folder string) {
	links := filepath.Join(a.Home, ".claude", "projects")
	entries, _ := os.ReadDir(links)
	for _, e := range entries {
		link := filepath.Join(links, e.Name())
		if t, err := os.Readlink(link); err == nil && inside(t, folder) {
			_ = os.Remove(link) // only the link: the conversations stay
		}
	}
}

// extractSettings takes --settings out of the arguments: it must be merged with ours, because
// only one counts.
func extractSettings(args []string) (rest []string, value string) {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--":
			return append(rest, args[i:]...), value
		case args[i] == "--settings" && i+1 < len(args):
			i++
			value = args[i]
		case strings.HasPrefix(args[i], "--settings="):
			value = strings.TrimPrefix(args[i], "--settings=")
		default:
			rest = append(rest, args[i])
		}
	}
	return rest, value
}

// merge adds our settings to base: lists are appended, the rest is decided by us.
func merge(base, ours map[string]any) {
	for k, v := range ours {
		switch n := v.(type) {
		case map[string]any:
			if b, ok := base[k].(map[string]any); ok {
				merge(b, n)
				continue
			}
		case []any:
			if b, ok := base[k].([]any); ok {
				base[k] = append(b, n...)
				continue
			}
		}
		base[k] = v
	}
}

func readSettings(value string) (map[string]any, error) {
	m := map[string]any{}
	if value == "" {
		return m, nil
	}
	b := []byte(value)
	if !strings.HasPrefix(strings.TrimSpace(value), "{") {
		var err error
		if b, err = readFile(value); err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, errf("--settings is not valid: %w", err)
	}
	// For a value of the wrong type Claude leaves out the whole file, our checks included.
	for key, lists := range map[string][]string{"hooks": {"SessionStart", "UserPromptSubmit", "PreToolUse"}, "env": nil, "permissions": {"allow", "ask", "deny"}} {
		inner, ok := m[key].(map[string]any)
		wrong := !ok && m[key] != nil
		for _, k := range lists {
			_, ok := inner[k].([]any)
			wrong = wrong || !ok && inner[k] != nil
		}
		if wrong {
			return nil, errf("--settings is not valid: %w", errors.New(key))
		}
	}
	return m, nil
}

// vscodeFiles lists the settings.json files of the editors present. In WSL the ones that count are
// those of the remote server, because the extension runs there.
func (a Environment) vscodeFiles() []string {
	var bases []string
	switch runtime.GOOS {
	case "windows":
		for _, n := range []string{"Code", "Code - Insiders", "VSCodium", "Cursor"} {
			bases = append(bases, filepath.Join(os.Getenv("APPDATA"), n, "User"))
		}
	default:
		conf := ".config"
		if runtime.GOOS == "darwin" {
			conf = "Library/Application Support"
		}
		for _, n := range []string{"Code", "Code - Insiders", "VSCodium", "Cursor"} {
			bases = append(bases, filepath.Join(a.Home, conf, n, "User"))
		}
		for _, n := range []string{".vscode-server", ".vscode-server-insiders", ".cursor-server"} {
			if exists(filepath.Join(a.Home, n)) {
				bases = append(bases, filepath.Join(a.Home, n, "data", "Machine"))
			}
		}
	}
	var f []string
	for _, b := range bases {
		if exists(b) || filepath.Base(b) == "Machine" {
			f = append(f, filepath.Join(b, "settings.json"))
		}
		// Each profile of VS Code has its own settings and takes nothing from the main ones.
		profiles, _ := os.ReadDir(filepath.Join(b, "profiles"))
		for _, v := range profiles {
			if v.IsDir() && v.Name() != "builtin" {
				f = append(f, filepath.Join(b, "profiles", v.Name(), "settings.json"))
			}
		}
	}
	return f
}

// openVSCode opens a folder in the first editor found, only if it is connected: otherwise Claude
// would start there with the wrong account.
func (a Environment) openVSCode(dir string) error {
	if a.vscodeStatus() != "yes" {
		return errf("connect VS Code first")
	}
	if !exists(dir) {
		return errf("the folder does not exist")
	}
	useShellPath() // opened with its command, VS Code does not look for it by itself. It can take seconds: once
	for _, e := range []struct{ mac, linux, windows string }{
		{"Visual Studio Code", "code", `Microsoft VS Code\Code.exe`},
		{"Visual Studio Code - Insiders", "code-insiders", `Microsoft VS Code Insiders\Code - Insiders.exe`},
		{"VSCodium", "codium", `VSCodium\VSCodium.exe`},
		{"Cursor", "cursor", `cursor\Cursor.exe`},
	} {
		switch runtime.GOOS {
		case "darwin":
			if exec.Command("/usr/bin/open", "-a", e.mac, dir).Run() == nil {
				return nil
			}
		case "windows":
			for _, base := range []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs"), os.Getenv("ProgramFiles")} {
				if exe := filepath.Join(base, e.windows); exists(exe) {
					return exec.Command(exe, dir).Start()
				}
			}
		default:
			if exe, err := exec.LookPath(e.linux); err == nil {
				c := exec.Command(exe, dir)
				if err := c.Start(); err != nil {
					return err
				}
				go func() { _ = c.Wait() }() // only to avoid leaving a zombie process
				return nil
			}
		}
	}
	return errf("VS Code not found: open it yourself, then File > Open Folder > %s", dir)
}

func wrapper() (string, error) {
	exe, err := executable()
	if err != nil {
		return "", err
	}
	n := filepath.Join(filepath.Dir(exe), vscodeName)
	if runtime.GOOS == "windows" {
		n += ".exe"
	}
	if !exists(n) {
		return "", errf("%s is missing: reinstall AccountFence", n)
	}
	return n, nil
}

// vscode connects or disconnects the editors and returns the changed files.
func (a Environment) vscode(connect bool) ([]string, error) {
	value := ""
	if connect {
		n, err := wrapper()
		if err != nil {
			return nil, err
		}
		value = n
	}
	file := a.vscodeFiles()
	if connect && len(file) == 0 { // to disconnect, as whoever uninstalls does, there is nothing to do
		return nil, errf("VS Code not found: open it at least once (on WSL, with a WSL folder)")
	}
	var handled []string
	var failed []error // a file that cannot be changed must not leave the others as they were
	for _, f := range file {
		changed, err := connectEditor(f, value)
		if err != nil {
			failed = append(failed, err)
		} else if changed {
			handled = append(handled, f)
		}
	}
	if !connect {
		a.unlinkHistory(a.Data)
	}
	return handled, errors.Join(failed...)
}

// connectEditor writes the path of the wrapper in a settings.json, or removes it if it is empty.
func connectEditor(f, wrapper string) (changed bool, err error) {
	// A settings.json can be a link (dotfiles): the real file is changed.
	if v, err := filepath.EvalSymlinks(f); err == nil {
		f = v
	}
	b, err := os.ReadFile(f)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if wrapper == "" && !strings.Contains(string(b), vscodeName) {
		return false, nil // the one of someone else, such as a company, is not ours to remove
	}
	updated, err := setKey(string(b), vscodeKey, wrapper)
	if err != nil {
		return false, fmt.Errorf("%s: %w", f, err)
	}
	if updated == string(b) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return false, err
	}
	// The copy is the file as it was without us: disconnecting must not write over it.
	if bak := f + ".bak-accountfence"; len(b) > 0 && (!strings.Contains(string(b), vscodeName) || !exists(bak)) {
		if err := writeAtomic(bak, b, 0o600); err != nil {
			return false, err
		}
	}
	err = writeAtomic(f, []byte(updated), 0o644)
	// If only the replacement fails (on Windows, file open in another program) the file is rewritten in
	// place: the backup copy is already there. For any other error, such as a full disk, that would
	// leave it cut short.
	if replace := (*os.LinkError)(nil); errors.As(err, &replace) {
		err = os.WriteFile(f, []byte(updated), 0o644)
	}
	return err == nil, err
}

// vscodeStatus: "" if there is no editor, "yes" if all go through the app, otherwise "no".
func (a Environment) vscodeStatus() string {
	file := a.vscodeFiles()
	if len(file) == 0 {
		return ""
	}
	n, err := wrapper()
	if err != nil {
		return "no"
	}
	for _, f := range file {
		b, _ := os.ReadFile(f)
		if x, err := setKey(string(b), vscodeKey, n); err != nil || x != string(b) {
			return "no"
		}
	}
	return "yes"
}

// setKey changes a single key of a settings.json, leaving comments and formatting as they are.
// Empty value = removes the key.
func setKey(t, key, value string) (string, error) {
	vj, _ := json.Marshal(value)
	line := fmt.Sprintf("%q: %s", key, vj)
	broken := errf("the settings file is not valid: fix it in VS Code and try again")
	bom := len(t) - len(strings.TrimPrefix(t, "\ufeff"))
	i := skipBlanks(t, bom)
	if i == len(t) {
		if value == "" {
			return t, nil
		}
		// After a comment left open the added object would end up inside the comment.
		if skipBlanks(t+"{", bom) != len(t) {
			return t, broken
		}
		return t + "{\n    " + line + "\n}\n", nil
	}
	if t[i] != '{' {
		return t, broken
	}
	start := i + 1
	comma := -1 // comma before the current entry
	// The whole file is read before anything is changed, so a file cut short is refused instead of
	// being edited. Every entry with the key is noted: when a key is repeated the last one counts.
	type entry struct{ key, value, end, after, comma int }
	var found []entry
	for i = skipBlanks(t, start); i < len(t) && t[i] != '}'; i = skipBlanks(t, i) {
		k := i
		f := valueEnd(t, i)
		if t[i] != '"' || f < 0 {
			return t, broken
		}
		var name string
		if json.Unmarshal([]byte(t[i:f]), &name) != nil {
			return t, broken
		}
		if i = skipBlanks(t, f); i >= len(t) || t[i] != ':' {
			return t, broken
		}
		v := skipBlanks(t, i+1)
		if f = valueEnd(t, v); f < 0 {
			return t, broken
		}
		i = skipBlanks(t, f)
		if i >= len(t) || t[i] != ',' && t[i] != '}' {
			return t, broken
		}
		if name == key {
			found = append(found, entry{k, v, f, i, comma})
		}
		if t[i] == ',' {
			comma = i
			i++
		}
	}
	if i >= len(t) || skipBlanks(t, i+1) != len(t) {
		return t, broken
	}
	if len(found) > 0 && value != "" {
		e := found[len(found)-1]
		return t[:e.value] + string(vj) + t[e.end:], nil
	}
	if len(found) > 0 {
		var without string
		switch e := found[0]; {
		case t[start:e.key] == "\n    " && t[e.end] == ',': // as added below: the rest goes back to how it was
			without = t[:start] + t[e.after+1:]
		case t[e.after] == ',':
			without = t[:e.key] + strings.TrimLeft(t[e.after+1:], " \t\r\n")
		case e.comma >= 0:
			without = t[:e.comma] + t[e.comma+1:e.key] + t[e.end:]
		default:
			without = t[:e.key] + t[e.end:]
		}
		return setKey(without, key, "") // a repeated key is removed everywhere
	}
	if value == "" {
		return t, nil
	}
	if skipBlanks(t, start) == i { // empty object
		return t[:start] + "\n    " + line + "\n" + strings.TrimLeft(t[start:], " \t\r\n"), nil
	}
	return t[:start] + "\n    " + line + "," + t[start:], nil
}

// skipBlanks skips spaces and comments.
func skipBlanks(t string, i int) int {
	for i < len(t) {
		switch {
		case strings.ContainsRune(" \t\r\n", rune(t[i])):
			i++
		case strings.HasPrefix(t[i:], "//"):
			n := strings.IndexByte(t[i:], '\n')
			if n < 0 {
				return len(t)
			}
			i += n
		case strings.HasPrefix(t[i:], "/*"):
			n := strings.Index(t[i+2:], "*/")
			if n < 0 {
				return len(t)
			}
			i += n + 4
		default:
			return i
		}
	}
	return i
}

// valueEnd returns the position after the JSON value that starts at i, or -1.
func valueEnd(t string, i int) int {
	start, depth := i, 0
	for i < len(t) {
		switch c := t[i]; {
		case c == '"':
			for i++; i < len(t) && t[i] != '"'; i++ {
				if t[i] == '\\' {
					i++
				}
			}
			if i >= len(t) {
				return -1
			}
			i++
		case c == '{' || c == '[':
			depth++
			i++
		case c == '}' || c == ']':
			if depth == 0 {
				if i == start {
					return -1
				}
				return i
			}
			depth--
			i++
		case depth > 0 || c == '/':
			if j := skipBlanks(t, i); j > i {
				i = j
				continue
			}
			i++
			continue
		case strings.ContainsRune(" \t\r\n,:", rune(c)):
			if i == start {
				return -1
			}
			return i
		default:
			i++
			continue
		}
		if depth == 0 {
			return i
		}
	}
	return -1
}
