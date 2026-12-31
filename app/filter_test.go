package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every ordinary way to name the folder of another account must be stopped, and nothing else. Work is
// the current profile; the paths are written as on Windows, in every shell's own way.
func TestFilterForms(t *testing.T) {
	const home = `C:\Users\Mario`
	local := t.TempDir()
	if err := os.MkdirAll(filepath.Join(local, "AccountFence", "profili", "personal"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("APPDATA", home+`\AppData\Roaming`)
	t.Setenv("HOMEDRIVE", "C:")
	t.Setenv("HOMEPATH", `\Users\Mario`)
	t.Setenv(profileVar, "work")
	a := Environment{Home: home, Conf: t.TempDir(), Data: filepath.Join(local, "AccountFence", "profili")}
	run := func(folders, mine []string, cwd, tool string, input map[string]any) bool {
		r := Registry{Profiles: []Profile{{ID: "work", Name: "Work", Email: "w@x.it", Folders: mine}, {ID: "personal", Name: "Personal", Email: "p@x.it", Folders: folders}}}
		if err := a.save(r); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(map[string]any{"cwd": cwd, "tool_name": tool, "tool_input": input})
		return a.filter(strings.NewReader(string(b))) != nil
	}
	std, rossi, nas, drive := []string{home + `\Claude\Personal`}, []string{home + `\Claude\Mario Rossi`}, []string{`\\nas\projects\personal`}, []string{`D:\`}
	mine := []string{home + `\Claude\Work`}
	cwd := home + `\Claude\Work`
	t.Setenv("PWD", cwd) // as in Git Bash
	check := func(want bool, folders []string, cmd string) {
		if got := run(folders, mine, cwd, "Bash", map[string]any{"command": cmd}); got != want {
			t.Errorf("stopped=%v, wanted %v: %s", got, want, cmd)
		}
	}
	for _, c := range []string{`cat C:/Users/Mario/Claude/Personal/a`, `cat ../Personal/a`, `less ../Personal/a`, `cd .. && cat Personal/a`, `cd ~/Claude && cat Personal/a`, `cat "$HOME"/Claude/Personal/a`,
		`cat "$USERPROFILE/Claude/Personal/a"`, `Get-Content (Join-Path $HOME 'Claude\Personal\a')`, `type %HOMEDRIVE%%HOMEPATH%\Claude\Personal\a`, `gc $env:HOMEDRIVE$env:HOMEPATH\Claude\Personal\a`,
		`gc "$($env:USERPROFILE)\Claude\Personal\a"`, `gc ${env:USERPROFILE}\Claude\Personal\a`, `$p = "$HOME\Claude"; Get-Content "$HOME\Claude\Personal\a"`, `Set-Location ..; Get-Content Personal\a`, `Set-Location -Path ..; Get-Content Personal\a`,
		`Push-Location ..; Get-Content Personal\a; Pop-Location`, `$f='..\Personal\a'; Get-Content $f`, `[IO.File]::ReadAllText('C:\Users\Mario\Claude\Work\..\Personal\a')`, `cat ~/Claude/*/a`, `cat ~/Claude/P*/a`, `cat ../*/a`, `cat ../{Work,Personal}/a`,
		`type "%LOCALAPPDATA%\AccountFence\profili\personal\.credentials.json"`, `gc $env:LOCALAPPDATA\AccountFence\profili\personal\h.jsonl`, `cat ~/Claude/./Personal/a`, `cat ~/Claude/Work/../Personal/a`,
		`python3 -c "print(open('../Personal/notes.txt').read())"`, `python -c "print(open(\"../Personal/notes.txt\").read())"`, `node -e "console.log(require('fs').readFileSync('../Personal/n.txt','utf8'))"`, `bash -c 'cat ../Personal/notes.txt'`, `bash -c "cd .. && cat Personal/notes.txt"`,
		`for f in ../Personal/*.txt; do cat $f; done`, `xargs cat <<< ../Personal/notes.txt`, `grep -r SECRET ..`, `grep -rn SECRET ~/Claude`, `rg SECRET ..`, `find .. -name '*.txt' -exec cat {} +`, `cd .. && rg SECRET`, `tar cf x.tar ../Personal`, `tar -C ~/Claude -cf x.tar Personal`, `git -C .. show HEAD:a; git -C ../Personal log`,
		`Get-ChildItem .. -Recurse -Filter *.txt | Get-Content`, `Get-ChildItem $HOME -Recurse | Select-String x`, `ls -R ..`, `dir /s C:\Users\Mario\Claude`, `cd sub && cat ../../Personal/a`, `zip -qr p.zip ../Personal`, `dd if=../Personal/notes.txt`, `perl -pi -e s/a/b/ ../Personal/notes.txt`, `truncate -s 0 ../Personal/a`,
		`dir ..\Personal\ /s`, `cat < ../Personal/a`, `robocopy ..\Personal .\copy /E`, `cp -r .. /tmp/x`, `rm -rf ../Personal`, "cat \\\n  ../Personal/a", `$p = "$HOME\Claude"; Get-Content "$p\Personal\a"`, `BASE=~/Claude; ls $BASE/Personal`, `F=..; cat $F/Personal/a`, `D=../Personal && cat "$D/a"`, `for d in ../*; do cat $d/a; done`} {
		check(true, std, c)
	}
	for _, c := range []string{`cat ~/Claude/Mario\ Rossi/a`, `cat /c/Users/Mario/Claude/Mario\ Rossi/a`, `cat ~/Claude/"Mario Rossi"/a`, `cat "/c/Users/Mario/Claude/Mario Rossi/a"`, `cat ../Mario\ Rossi/a`, "gc ..\\Mario` Rossi\\a", `bash -c 'cat ../Mario\ Rossi/a'`} {
		check(true, rossi, c)
	}
	for _, c := range []string{`type \\nas\projects\personal\a.txt`, `cat //nas/projects/personal/a.txt`} {
		check(true, nas, c)
	}
	for _, c := range []string{`type D:\a.txt`, `cat /d/a.txt`, `dir D:\`, `cat "D:/x y/a"`} {
		check(true, drive, c)
	}
	// Harmless.
	for _, c := range []string{`ls`, `ls ..`, `cd .. && ls`, `ls ~`, `cat mine.txt`, `git status`, `git commit -m "add Personal page"`, `npm run build -- --base=../`, `cp -r src dist`, `rm -rf node_modules`, `find . -name '*.txt'`, `grep -rn "Personal" src`, `cat src/Personal/a`, `python3 -c "print(1+1)"`,
		`node -e "import('../lib/x.js')"`, `ls ~/Claude/Work2/a`, `cd ~/Claude/Work && git log`, `cat ../Work/a`, `cat "C:\Users\Mario\Claude\Work\my file.txt"`, `git push origin personal`, `mkdir Personal`, `sed 's/.*//' a`, `curl https://example.com/~/Claude/x`, `echo "don't"`, `gh pr create --title "x" --body "y"`, `ls ../*.md`, `tar cf x.tar src`, `git clone https://github.com/x/personal`,
		`docker run -v "$PWD:/app" x`, `cat a | sort -r`, `ls -ltr ..`, `cmd /c dir /s`, `find / -name x`, `git log --oneline -- ../Work/a`, `echo "50% off, 20%"`, `Get-ChildItem -Recurse | Select-String x`, `node ../Work/x.js`, `cat ../Workshop/a`, `printf '%s\n' a b`} {
		check(false, std, c)
	}
	for _, c := range []string{`git commit -m "add: new page"`, `echo "world: x"`, `git commit -m "fixed: y"`} {
		check(false, drive, c)
	}
	// Names that begin like another account's, with a space.
	mario := []string{home + `\Claude\Mario`}
	work := []string{home + `\Claude\Mario Work`}
	for c, want := range map[string]bool{`cat "C:\Users\Mario\Claude\Mario Work\a"`: false, `cd "C:\Users\Mario\Claude\Mario Work\src" && ls ../lib`: false, `Get-ChildItem -Recurse "C:\Users\Mario\Claude\Mario Work"`: false, `ls "C:/Users/Mario/Claude/Mario Work"`: false, `cat ~/Claude/Mario\ Work/a`: false, `cat "C:\Users\Mario\Claude\Mario\a"`: true, `cat ../Mario/a`: true, `cp "C:\Users\Mario\Claude\Mario Work\a" "C:\Users\Mario\Claude\Mario\b"`: true} {
		if got := run(mario, work, work[0], "Bash", map[string]any{"command": c}); got != want {
			t.Errorf("Mario / Mario Work: stopped=%v, wanted %v: %s", got, want, c)
		}
	}
	for f, want := range map[string]bool{work[0] + `\a`: false, mario[0] + `\a`: true, `..\Mario\a`: true, `..\Mario Work\a`: false} {
		if got := run(mario, work, work[0], "Read", map[string]any{"file_path": f}); got != want {
			t.Errorf("Mario / Mario Work: stopped=%v, wanted %v: Read %s", got, want, f)
		}
	}
	// Other tools.
	for _, x := range []struct {
		tool  string
		input map[string]any
		want  bool
	}{
		{"mcp__git__git_log", map[string]any{"repo_path": home + `\Claude\Personal`}, true},
		{"mcp__filesystem__read_multiple_files", map[string]any{"paths": []any{home + `\Claude\Work\a`, home + `\Claude\Personal\a`}}, true},
		{"mcp__filesystem__move_file", map[string]any{"source": "a", "destination": home + `\Claude\Personal\a`}, true},
		{"mcp__x__open", map[string]any{"uri": "file:///C:/Users/Mario/Claude/Personal/a"}, true},
		{"mcp__shell__run", map[string]any{"command": []any{"cat", "../Personal/a"}}, true},
		{"Write", map[string]any{"file_path": "a.md", "content": "see\n" + home + `\Claude\Personal`}, false},
		{"Edit", map[string]any{"file_path": "a.js", "old_string": "x", "new_string": "import '../Personal/Card'"}, false},
		{"Grep", map[string]any{"pattern": "../Personal/", "path": "src"}, false},
		{"Glob", map[string]any{"pattern": "**/*.ts"}, false},
		{"Glob", map[string]any{"pattern": "../Personal/**/*.ts"}, true},
	} {
		if got := run(std, mine, cwd, x.tool, x.input); got != x.want {
			t.Errorf("stopped=%v, wanted %v: %s %v", got, x.want, x.tool, x.input)
		}
	}
	if !run(std, mine, std[0]+`\sub`, "Bash", map[string]any{"command": "cat a"}) {
		t.Error("session in the other account's folder not stopped")
	}
}
