// AccountFence: several Claude Code accounts on the same computer, independent of each other.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
)

var version = "dev"

type list []string

func (e *list) String() string     { return strings.Join(*e, ",") }
func (e *list) Set(s string) error { *e = append(*e, s); return nil }

func main() {
	args := os.Args[1:]
	if startedByVSCode(os.Args[0]) {
		a, err := newEnvironment()
		n := 1
		if err == nil {
			a.chooseLanguage()
			n, err = a.fromVSCode(args)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "AccountFence:", err)
		}
		os.Exit(n)
	}
	// For the Mac app: runs the rest of the line in a new terminal window.
	if len(args) > 1 && args[0] == "--terminal" {
		if err := openTerminal(args[1:]...); err != nil {
			fmt.Fprintln(os.Stderr, "⛔", err)
			os.Exit(1)
		}
		return
	}
	pause := len(args) > 1 && canonicalCommand(args[0]) == "--pause"
	if pause {
		args = args[1:]
	}
	n, err := mainCommand(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "⛔", err)
	}
	// A window opened by the app would close before the message can be read.
	if pause && (err != nil || n != 0 || args[0] == "login") {
		fmt.Print(tr("\nPress Enter to close."))
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(n)
}

func mainCommand(args []string) (int, error) {
	a, err := newEnvironment()
	if err != nil {
		return 1, err
	}
	a.chooseLanguage()
	cmd, typed := "", ""
	if len(args) > 0 {
		typed, args = args[0], args[1:]
		cmd = canonicalCommand(typed)
	}
	need := func() (string, error) {
		if len(args) == 0 {
			return "", errf("the profile name is missing: accountfence %s PROFILE", typed)
		}
		return args[0], nil
	}
	switch cmd {
	case "", "window":
		if err := window(a, len(args) == 0 || canonicalCommand(args[0]) != "--no-browser"); err != nil {
			return 1, err
		}
	case "list":
		r, err := a.load()
		if err != nil {
			return 1, err
		}
		if len(args) > 0 && args[0] == "--json" { // for the menu of the Mac app
			d := map[string]any{"language": "en", "vscode": a.vscodeStatus(), "profiles": append([]Profile{}, r.Profiles...)}
			if inItalian() {
				d["language"] = "it"
			}
			return 0, json.NewEncoder(os.Stdout).Encode(d)
		}
		for _, p := range r.Profiles {
			status := tr("not signed in")
			if e := a.signedInEmail(p); strings.EqualFold(e, p.Email) {
				status = tr("signed in")
			} else if e != "" {
				status = tr("WRONG ACCOUNT: %s", e)
			}
			fmt.Printf("%s (%s)  %s  [%s]\n", p.Name, p.ID, p.Email, status)
			for _, c := range p.Folders {
				fmt.Println("    " + c)
			}
		}
	case "add":
		var p Profile
		var c list
		f := flag.NewFlagSet("add", flag.ContinueOnError)
		for _, n := range []string{"nome", "name"} {
			f.StringVar(&p.Name, n, "", tr("profile name"))
		}
		f.StringVar(&p.Email, "email", "", tr("email of the Claude account"))
		for _, n := range []string{"colore", "color"} {
			f.StringVar(&p.Color, n, "", tr("colour, such as #3b82f6"))
		}
		f.BoolVar(&p.GitHub, "github", false, tr("separate gh login"))
		for _, n := range []string{"presente", "current"} {
			f.BoolVar(&p.Default, n, false, tr("use the account already in ~/.claude"))
		}
		for _, n := range []string{"cartella", "folder"} {
			f.Var(&c, n, tr("project folder (repeatable)"))
		}
		if err := f.Parse(args); err != nil {
			return 2, nil
		}
		// Options after a word without dashes would be silently ignored.
		if f.NArg() > 0 {
			return 2, errf("unexpected argument: %s", f.Arg(0))
		}
		p.Folders = c
		p, err := a.setProfile(p)
		if err != nil {
			return 1, err
		}
		fmt.Print(tr("Created. Next: accountfence login %s\n", p.ID))
	case "remove":
		id, err := need()
		if err != nil {
			return 1, err
		}
		if err := a.remove(id); err != nil {
			return 1, err
		}
		fmt.Println(tr("Removed from the list. The files stay, but its folders are no longer hidden from the other profiles."))
	case "login":
		id, err := need()
		if err != nil {
			return 1, err
		}
		return a.login(id)
	case "open":
		index := -1
		if len(args) > 1 && canonicalCommand(args[0]) == "--index" {
			if _, err := fmt.Sscan(args[1], &index); err != nil || index < 0 {
				return 1, errf("invalid index: %s", args[1])
			}
			args = args[2:]
		}
		id, err := need()
		if err != nil {
			return 1, err
		}
		return a.start(id, index, args[1:])
	case "guard", "filter":
		if cmd == "guard" {
			err = a.guard(runtime.GOOS != "windows")
		} else {
			err = a.filter(os.Stdin)
		}
		if err != nil {
			return 2, err // in Claude Code hooks, exit code 2 blocks
		}
	case "status":
		fmt.Println(a.status())
	case "vscode":
		if len(args) == 1 {
			args[0] = canonicalCommand(args[0])
		}
		if len(args) > 1 && canonicalCommand(args[0]) == "open" {
			// PROFILE, or PROFILE INDEX for a folder other than the first.
			i := 0
			if len(args) > 2 {
				if _, err := fmt.Sscan(args[2], &i); err != nil {
					return 2, errf("invalid index: %s", args[2])
				}
			}
			r, err := a.load()
			if err != nil {
				return 1, err
			}
			n, err := r.find(args[1])
			if err != nil {
				return 1, err
			}
			if i < 0 || i >= len(r.Profiles[n].Folders) {
				return 1, errf("the folder does not exist")
			}
			if err := a.openVSCode(r.Profiles[n].Folders[i]); err != nil {
				return 1, err
			}
			return 0, nil
		}
		if len(args) != 1 || args[0] != "connect" && args[0] != "disconnect" {
			return 2, errf("usage: accountfence vscode connect|disconnect|open PROFILE")
		}
		file, err := a.vscode(args[0] == "connect")
		for _, f := range file {
			fmt.Println(tr("Changed %s", f))
		}
		if err != nil {
			return 1, err
		}
		fmt.Println(tr("Done. In VS Code run \"Developer: Reload Window\"."))
	case "check":
		return a.check()
	case "version", "--version":
		fmt.Println(version)
	default:
		text := helpText
		if inItalian() {
			text = helpItalian
		}
		fmt.Printf(text, version)
		if cmd != "help" && cmd != "--help" && cmd != "-h" {
			return 2, nil
		}
	}
	return 0, nil
}
