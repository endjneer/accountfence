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
echo '{"oauthAccount":{"emailAddress":"other@example.com"}}' > "$data/work/.claude.json"
contains "wrong account stopped" "$("$P" open work -p hello </dev/null 2>&1)" "signed in as other@example.com"
# The guard inside Claude, skipping the check at start.
f="$(ls "$HOME/.config/accountfence/claude-work.json" "$(cygpath -u "${LOCALAPPDATA:-/}" 2>/dev/null)/AccountFence/conf/claude-work.json" 2>/dev/null | head -1)"
[ "$win" = 1 ] && f="$(cygpath -m "$f")"
# The file was last written by the VS Code wrapper: the hooks must call the real program.
grep -q 'accountfence-vscode' "$f" && no "VS Code hooks call the wrong program" || ok "VS Code hooks are right"
contains "message blocked by the hook" "$(ACCOUNTFENCE_ID=work CLAUDE_CONFIG_DIR="$([ "$win" = 1 ] && cygpath -m "$data/work" || echo "$data/work")" claude --settings "$f" --debug-file "$H/debug.txt" -p hello </dev/null 2>&1)" "other@example.com"
[ "$failed" = 0 ] || { echo "--- diagnosis"; cat "$f"; grep -iE "hook|settings" "$HOME/debug.txt" | cut -c1-400 | head -40; }
if [ "$win" = 1 ]; then
  export ACCOUNTFENCE_ID=work
  echo "{\"cwd\":\"C:/\",\"tool_input\":{\"command\":\"cat ~/test-home/f\"}}" | "$P" filter 2>/dev/null && no "command not stopped" || ok "command on another account's file stopped"
fi
exit $failed
