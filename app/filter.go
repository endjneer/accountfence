package main

import (
	"encoding/json"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// On Windows there is no sandbox. What keeps Claude away from the files of the other accounts are the
// rules written by settings and this filter, which reads what the tools are asked to do. They are there
// for mistakes: a path that a program puts together by itself goes unnoticed.

var (
	// A drive as written in Git Bash, WSL and Cygwin.
	reDrive = regexp.MustCompile("(^|[\\s\"'`=(:,;|<>&@\\[{])/(?:mnt/|cygdrive/)?([a-z]):?/")
	reFull  = regexp.MustCompile(`^(?:/|[a-z]:(?:/|$))`)
	// A variable as written in Git Bash, PowerShell and cmd, and the command that gives it a value.
	reVar = regexp.MustCompile(`\$\(\$(?:env:)?(\w+)\)|\$\{?(?:env:)?(\w+)\}?|%(\w+)%`)
	reSet = regexp.MustCompile(`(?:^|[\s;&|(])\$?(\w+) ?= ?(?:"([^"]*)"|'([^']*)'|([^\s;|&]+))`)
	reCd  = regexp.MustCompile(`^(?:cd|chdir|pushd|sl|set-location|push-location)$`)
	// What goes back to a folder left with cd, or never moved from it: ( ), popd, cd -, bash -c and a lone &.
	reBack = regexp.MustCompile(`\(|\bpop|\b(?:cd|sl|set-location) -(?:\s|$)|\s[-/]{1,2}c(?:ommand)?\s|[^&>]&(?:[^&]|$)`)
	// Commands that go through everything a folder holds.
	reDeep = regexp.MustCompile(`(?i:(?:^|[\s;|&(/])(?:rg|ag|find|fd|tree|tar|zip|7z|rsync|robocopy|xcopy)(?:\.exe)?\s` +
		`|\b(?:[ef]?grep|cp|rm|diff|chmod|chown)\b[^;|&]*\s-\w*r|\bcp\b[^;|&]*\s-\w*a|\b(?:gci|dir|get-childitem)\b[^;|&]*\s-r\b|\s--?rec(?:\b|ur)|\s/s\b)|\bls\b[^;|&]*\s-\w*R`)
	// A path stuck to an option, or to the @ that asks curl for a file.
	reStuck   = regexp.MustCompile(`^(?:@|-{1,2}[\w-]+?:?)(\.\.?(?:/.*)?|[a-z]:/.*)$`)
	reCommand = regexp.MustCompile(`^(?:command|cmd|script|args)$`)
	reContent = regexp.MustCompile(`^(?:content|old_string|new_string|new_source)$`)
)

// The current folder, as each shell writes it, and the bar that in cmd and PowerShell ends a folder: in Bash
// it keeps a space in the name.
var (
	here   = strings.NewReplacer("$(pwd)", "$pwd", "`pwd`", "$pwd", "$pwd.path", "$pwd", "$(get-location)", "$pwd", "%cd%", "$pwd")
	reSlip = regexp.MustCompile(`(^|[\s"'=(])([a-zA-Z]:|[^\s"']*\.\.)\\ `)
)

// separators end a word in a command.
const separators = " \t\r\n\"'`;|&<>()=,{}"

// simple writes the paths of a text in a single form, whatever the shell: c:/users/x. A space that does
// not separate two words becomes a NUL.
func simple(text, home string) string {
	n := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, `\`, "/")) }
	t := n(strings.NewReplacer(`\ `, "\x00", "` ", "\x00").Replace(reSlip.ReplaceAllString(text, "$1$2/ ")))
	t = here.Replace(t)
	values := map[string]string{"home": n(home), "userprofile": n(home), "pwd": "."}
	expand := func() {
		t = reVar.ReplaceAllStringFunc(t, func(v string) string {
			m := reVar.FindStringSubmatch(v)
			name := m[1] + m[2] + m[3]
			if x, ok := values[name]; ok {
				return x
			}
			if x := os.Getenv(strings.ToUpper(name)); x != "" {
				return n(x)
			}
			return v
		})
	}
	// Twice, because a value can hold other variables. The command's own count more: $path is rarely that of the
	// system.
	for range 2 {
		for _, m := range reSet.FindAllStringSubmatch(t, -1) {
			values[m[1]] = m[2] + m[3] + m[4]
		}
		expand()
	}
	t = strings.ReplaceAll(strings.ReplaceAll(t, "~/", n(home)+"/"), "file://", "")
	for strings.Contains(t, "//") {
		t = strings.ReplaceAll(t, "//", "/")
	}
	return reDrive.ReplaceAllString(t, "$1$2:/")
}

// mentions tells whether a text holds a full path. Both are in the form of simple.
func mentions(t, v string) bool {
	if strings.HasSuffix(v, ":") { // a whole drive: "add: x" does not name D:, nor "https://x" S:
		return regexp.MustCompile(`(?:^|[^\pL\pN_.}-])` + v + `/`).MatchString(t)
	}
	for i := 0; ; {
		j := strings.Index(t[i:], v)
		if j < 0 {
			return false
		}
		i += j + len(v)
		// "c:/lavoro" must not block "c:/lavoro2".
		if c, _ := utf8.DecodeRuneInString(t[i:]); i == len(t) || !unicode.IsLetter(c) && !unicode.IsDigit(c) && !strings.ContainsRune("_-.", c) {
			return true
		}
	}
}

// paths lists what in a command can be a path, also when something is stuck to it: -I../x, @../x, ../x:/data.
func paths(t string, isPath func(string) bool) []string {
	var v []string
	for _, w := range words(t, isPath) {
		v = append(v, w)
		if m := reStuck.FindStringSubmatch(w); m != nil {
			v = append(v, m[1])
		}
		for start, i := 0, 0; strings.Contains(w, ":") && i <= len(w); i++ {
			if i == len(w) && start > 0 || i < len(w) && w[i] == ':' && i != start+1 { // not the one of a drive
				v = append(v, w[start:i])
				start = i + 1
			}
		}
	}
	return v
}

// words lists the pieces of a command. What is in quotes is a single piece if it is a path, otherwise it is
// split again: it can be code, or another command.
func words(t string, isPath func(string) bool) []string {
	var v []string
	for t != "" {
		i := strings.IndexAny(t, separators)
		if i < 0 {
			return append(v, t)
		}
		if i > 0 {
			v = append(v, t[:i])
		}
		q, rest := t[i], t[i+1:]
		if j := strings.IndexByte(rest, q); j > 0 && (q == '"' || q == '\'') {
			if x := rest[:j]; isPath(x) {
				v = append(v, x)
			} else {
				v = append(v, words(x, isPath)...)
			}
			rest = rest[j+1:]
		}
		t = rest
	}
	return v
}

// position compares a path, which can hold wildcards, with a folder: 1 if it is the folder or something
// in it, -1 if it is a folder that holds it, otherwise 0.
func position(p, folder string) int {
	a, b := strings.Split(p, "/"), strings.Split(folder, "/")
	for i := range min(len(a), len(b)) {
		if ok, _ := path.Match(a[i], b[i]); !ok && strings.TrimRight(a[i], " .") != b[i] {
			return 0
		}
	}
	if len(a) < len(b) {
		return -1
	}
	return 1
}

// texts visits every text of a request: the tools of the MCP servers name their fields as they like.
func texts(name string, v any, f func(name, text string)) {
	switch v := v.(type) {
	case string:
		f(name, v)
	case []any:
		for _, x := range v {
			texts(name, x, f)
		}
	case map[string]any:
		for k, x := range v {
			texts(k, x, f)
		}
	}
}

// filter is the PreToolUse hook used on Windows: it stops the tools that point to the files of another
// account or to ours.
func (a Environment) filter(in io.Reader) error {
	r, p, err := a.currentProfile()
	if err != nil {
		return err
	}
	var d struct {
		Cwd   string `json:"cwd"`
		Tool  string `json:"tool_name"`
		Input any    `json:"tool_input"`
	}
	if err := json.NewDecoder(in).Decode(&d); err != nil {
		return errf("unreadable request: %w", err)
	}
	form := func(v string) string { return strings.TrimSuffix(simple(v, a.Home), "/") }
	cwd, home := form(d.Cwd), form(a.Home)
	full := func(base, w string) string {
		if w = strings.ReplaceAll(w, "\x00", " "); w == "~" {
			return home
		}
		if !reFull.MatchString(w) {
			w = base + "/" + w
		}
		x := path.Clean(w)
		if drive, _, ok := strings.Cut(w, ":/"); ok && !reFull.MatchString(x) {
			return drive + ":" // there is nothing above a drive
		}
		return x
	}
	isPath := func(w string) bool {
		return strings.ContainsAny(w, separators) && strings.Contains(w, "/") && exists(path.Dir(full(cwd, w)))
	}
	for _, v := range append(a.hidden(r, p), a.Conf) {
		f := form(v)
		// command looks at every word, starting from each folder the command may have moved to.
		command := func(s string) bool {
			t := simple(s, a.Home)
			// "Mario Work", which belongs to this profile, is not "Mario".
			for _, x := range append([]string{a.configDir(p)}, p.Folders...) {
				if x = form(x); len(x) > len(f) && strings.HasPrefix(x, f) {
					t = strings.NewReplacer(x, "own", strings.ReplaceAll(x, " ", "\x00"), "own").Replace(t)
				}
			}
			if mentions(t, f) || mentions(strings.NewReplacer(`"`, "", "'", "", "\x00", " ").Replace(t), f) {
				return true
			}
			deep, back := reDeep.MatchString(s), reBack.MatchString(t)
			list, bases, here, cd := paths(t, isPath), []string{}, cwd, false
			if back {
				bases = append(bases, cwd)
			}
			// Without the name of something in here, such a command goes through the whole folder of the session.
			if deep && position(cwd, f) == -1 && !slices.ContainsFunc(list, func(w string) bool {
				x := full(cwd, w)
				return x != cwd && position(x, cwd) == 1 && exists(x)
			}) {
				return true
			}
			for _, w := range list {
				x := full(here, w)
				n := position(x, f)
				if n == 1 || n == -1 && deep {
					return true
				}
				if (n == -1 || cd && back) && !slices.Contains(bases, x) {
					bases = append(bases, x) // what comes next can be relative to this folder
				}
				if cd && !strings.HasPrefix(w, "-") {
					if !exists(x) {
						bases = append(bases, here) // a cd that fails leaves what follows where it was
					}
					here = x
				}
				cd = reCd.MatchString(w) || cd && strings.HasPrefix(w, "-")
			}
			for _, b := range bases {
				for _, w := range list {
					if position(full(b, w), f) == 1 {
						return true
					}
				}
			}
			return false
		}
		found := position(cwd, f) == 1
		texts("", d.Input, func(name, s string) {
			switch {
			case found, reContent.MatchString(name), name == "pattern" && d.Tool == "Grep": // a text, not a path
			case reCommand.MatchString(name):
				if d.Tool == "PowerShell" {
					s = strings.ReplaceAll(s, `\ `, "/ ")
				}
				found = command(s)
			case strings.HasPrefix(s, "**") && (d.Tool == "Glob" || d.Tool == "Grep"): // the rules leave that folder out
			default: // the whole text is the path
				found = position(full(cwd, simple(s, a.Home)), f) == 1
			}
		})
		if found {
			return errf("%s is off limits for this Claude account, by the user's choice: do not look for another way in", v)
		}
	}
	return nil
}
