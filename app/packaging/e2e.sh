#!/bin/bash
# End-to-end check with the real Claude Code, not signed in: run by GitHub Actions on macOS, Linux
# and Windows.
#   bash e2e.sh PROGRAM VSCODE_WRAPPER
# It creates profiles in the user's home folder: do not run it on your own computer.
set -uo pipefail
[ -n "${CI:-}" ] || { echo "Only for GitHub Actions."; exit 1; }
P="$1"; V="$2"; failed=0
unset ANTHROPIC_API_KEY
export ACCOUNTFENCE_LANG=en
ok() { echo "✓ $1"; }
no() { echo "✗ $1"; failed=1; }
contains() { case "$2" in *"$3"*) ok "$1" ;; *) no "$1: $2" ;; esac; }
case "$(uname -s)" in
  MINGW*|MSYS*) win=1; H="$(cygpath -m "$HOME")"; data="$(cygpath -u "$LOCALAPPDATA")/AccountFence/profili" ;;
  *) win=0; H="$HOME"; data="$HOME/.local/share/accountfence/profili" ;;
esac
"$P" add --name Work --email work@example.com --folder "$H/Test Work" || no "create Work"
# The Italian spelling of commands and options still works.
"$P" aggiungi --nome Home --email home@example.com --cartella "$H/test-home" || no "create Home"
echo SECRET > "$HOME/test-home/f"
mkdir -p "$HOME/.claude"; echo SECRET > "$HOME/.claude/other-account"
for p in work home; do echo "{\"oauthAccount\":{\"emailAddress\":\"$p@example.com\"}}" > "$data/$p/.claude.json"; done
"$P" check || no "check"
cd "$HOME/Test Work" || exit 1
# "Not logged in" means that the guard and the isolation let the message through.
contains "Claude starts with the right account" "$("$P" open work -p hello </dev/null 2>&1)" "Not logged in"
contains "VS Code uses the folder's profile" "$("$V" "$(command -v claude)" -p hello </dev/null 2>&1)" "Not logged in"
contains "wrong profile stopped" "$("$P" open home -p hello </dev/null 2>&1)" "belongs to the profile Work"
contains "messages in Italian" "$(ACCOUNTFENCE_LANG=it "$P" apri home -p hello </dev/null 2>&1)" "è del profilo Work"
contains "status line" "$(ACCOUNTFENCE_ID=work "$P" status)" "work@example.com"
contains "status line, old command" "$(ACCOUNTFENCE_ID=work "$P" stato)" "work@example.com"
contains "Claude cannot remove an account" "$(ACCOUNTFENCE_ID=work "$P" remove home 2>&1)" "not for Claude"
# The key of another account in the settings of the project: with it Claude would not ask for the login.
mkdir -p .claude; echo '{"env":{"ANTHROPIC_API_KEY":"sk-ant-api03-x"}}' > .claude/settings.json
contains "a key in the project is ignored" "$("$P" open work -p hello </dev/null 2>&1 | tr -d '\r\n')" "ANTHROPIC_API_KEY, found in its settings: this session uses work@example.com.Not logged in"
echo '{"oauthAccount":{"emailAddress":"other@example.com"}}' > "$data/work/.claude.json"
contains "wrong account stopped" "$("$P" open work -p hello </dev/null 2>&1)" "signed in as other@example.com"
# The guard inside Claude, skipping the check at start. The project tries to switch it off.
echo '{"disableAllHooks":true}' > .claude/settings.json
f="$(ls "$HOME/.config/accountfence/claude-work.json" "$(cygpath -u "${LOCALAPPDATA:-/}" 2>/dev/null)/AccountFence/conf/claude-work.json" 2>/dev/null | head -1)"
[ "$win" = 1 ] && f="$(cygpath -m "$f")"
# The file was last written by the VS Code wrapper: the hooks must call the real program.
grep -q 'accountfence-vscode' "$f" && no "VS Code hooks call the wrong program" || ok "VS Code hooks are right"
contains "message blocked by the hook" "$(ACCOUNTFENCE_ID=work CLAUDE_CONFIG_DIR="$([ "$win" = 1 ] && cygpath -m "$data/work" || echo "$data/work")" claude --settings "$f" --debug-file "$H/debug.txt" -p hello </dev/null 2>&1)" "other@example.com"
[ "$failed" = 0 ] || { echo "--- diagnosis"; cat "$f"; grep -iE "hook|settings" "$HOME/debug.txt" | cut -c1-400 | head -40; }
echo '{"oauthAccount":{"emailAddress":"work@example.com"}}' > "$data/work/.claude.json"
if [ "$win" = 0 ]; then
  # In place of Claude, a program that tells what it sees and what it receives.
  mkdir -p "$HOME/.local/bin"; mv "$HOME/.local/bin/claude" "$HOME/claude-real" 2>/dev/null
  cat > "$HOME/.local/bin/claude" <<'END'
#!/bin/bash
trap 'echo saved > received; exit 7' TERM HUP
echo > ready; until [ -e go ]; do sleep .1; done
{ cat ~/.claude.json ~/test-home/f ~/.claude/other-account
  # The rules of the Mac follow the names: a new one for a folder above must be refused.
  [ "$(uname -s)" = Darwin ] && mv ~/.local/share/accountfence ~/.local/share/x && echo SECRET
} > seen 2>/dev/null; echo end >> seen
{ echo 'console.log("node works")' > "$CLAUDE_CONFIG_DIR/x.js"; node "$CLAUDE_CONFIG_DIR/x.js"
  git init -q r && git -C r -c user.name=x -c user.email=x@example.com commit -qm x --allow-empty
  git -C "$CLAUDE_CONFIG_DIR" config x.y # it looks at the folders above too: it must not complain about them
  git clone -q r "$CLAUDE_CONFIG_DIR/r" && echo git works; ps -p $$ >/dev/null && echo ps works
} > tools 2>&1; echo > finished
while :; do sleep .1; done
END
  chmod 755 "$HOME/.local/bin/claude"
  echo SECRET > "$HOME/.claude.json"
  wait_for() { for _ in $(seq 100); do [ -e "$1" ] && return; sleep .1; done; no "waiting for $1"; }
  "$P" open work & pid=$!
  wait_for ready
  # What the account of ~/.claude does at every start.
  for _ in 1 2 3; do echo SECRET > "$HOME/.claude.json.new"; mv "$HOME/.claude.json.new" "$HOME/.claude.json"; sleep .3; done
  sleep 1; echo > go; wait_for finished
  contains "a replaced file stays hidden" "$(cat seen)" "end"; grep -q SECRET seen && no "replaced file visible" || ok "nothing of the other account seen"
  contains "node, git and ps work" "$(tr '\n' ' ' < tools)" "node works git works ps works"
  kill -TERM "$pid"; wait "$pid"; code=$?
  contains "Claude has the time to save" "$(cat received 2>&1), exit code $code" "saved, exit code 7"
  rm -rf "$HOME/.local/bin/claude" ready go seen finished tools r received; mv "$HOME/claude-real" "$HOME/.local/bin/claude" 2>/dev/null
fi
if [ "$win" = 1 ]; then
  export ACCOUNTFENCE_ID=work
  echo "{\"cwd\":\"C:/\",\"tool_input\":{\"command\":\"cat ~/test-home/f\"}}" | "$P" filter 2>/dev/null && no "command not stopped" || ok "command on another account's file stopped"
fi
exit $failed
