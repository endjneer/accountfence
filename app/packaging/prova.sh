#!/bin/bash
# Prova completa con Claude Code vero ma senza login: usata da GitHub Actions su Mac, Linux, Windows.
#   bash prova.sh PROGRAMMA INTERMEDIARIO_VSCODE
# Crea profili nella home dell'utente: non lanciarla sul tuo computer.
set -uo pipefail
[ -n "${CI:-}" ] || { echo "Solo per GitHub Actions."; exit 1; }
P="$1"; V="$2"; ko=0
unset ANTHROPIC_API_KEY
export ACCOUNTFENCE_LANG=it
ok() { echo "✓ $1"; }
no() { echo "✗ $1"; ko=1; }
contiene() { case "$2" in *"$3"*) ok "$1" ;; *) no "$1: $2" ;; esac; }
case "$(uname -s)" in
  MINGW*|MSYS*) win=1; H="$(cygpath -m "$HOME")"; dati="$(cygpath -u "$LOCALAPPDATA")/AccountFence/profili" ;;
  *) win=0; H="$HOME"; dati="$HOME/.local/share/accountfence/profili" ;;
esac
"$P" aggiungi --nome Lavoro --email lavoro@esempio.it --cartella "$H/Prova Lavoro" || no "crea Lavoro"
"$P" aggiungi --nome Casa --email casa@esempio.it --cartella "$H/prova-casa" || no "crea Casa"
echo SEGRETO > "$HOME/prova-casa/f"
mkdir -p "$HOME/.claude"; echo SEGRETO > "$HOME/.claude/altro-account"
for p in lavoro casa; do echo "{\"oauthAccount\":{\"emailAddress\":\"$p@esempio.it\"}}" > "$dati/$p/.claude.json"; done
"$P" verifica || no "verifica"
cd "$HOME/Prova Lavoro" || exit 1
# "Not logged in" vuol dire che guardia e isolamento hanno lasciato passare il messaggio.
contiene "Claude parte con l'account giusto" "$("$P" apri lavoro -p ciao </dev/null 2>&1)" "Not logged in"
contiene "VS Code usa il profilo della cartella" "$("$V" "$(command -v claude)" -p ciao </dev/null 2>&1)" "Not logged in"
contiene "profilo sbagliato fermato" "$("$P" apri casa -p ciao </dev/null 2>&1)" "è del profilo Lavoro"
contiene "comandi in inglese" "$(ACCOUNTFENCE_LANG=en "$P" open casa -p ciao </dev/null 2>&1)" "belongs to the profile Lavoro"
contiene "status line" "$(ACCOUNTFENCE_ID=lavoro "$P" stato)" "lavoro@esempio.it"
echo '{"oauthAccount":{"emailAddress":"altro@esempio.it"}}' > "$dati/lavoro/.claude.json"
contiene "account sbagliato fermato" "$("$P" apri lavoro -p ciao </dev/null 2>&1)" "collegato a altro@esempio.it"
# La guardia dentro Claude, saltando il controllo all'avvio.
f="$(ls "$HOME/.config/accountfence/claude-lavoro.json" "$(cygpath -u "${LOCALAPPDATA:-/}" 2>/dev/null)/AccountFence/conf/claude-lavoro.json" 2>/dev/null | head -1)"
[ "$win" = 1 ] && f="$(cygpath -m "$f")"
# Il file l'ha scritto per ultimo l'intermediario di VS Code: gli hook devono chiamare il programma vero.
grep -q 'accountfence-vscode' "$f" && no "hook di VS Code verso il programma sbagliato" || ok "hook di VS Code corretti"
contiene "messaggio bloccato dall'hook" "$(ACCOUNTFENCE_ID=lavoro CLAUDE_CONFIG_DIR="$([ "$win" = 1 ] && cygpath -m "$dati/lavoro" || echo "$dati/lavoro")" claude --settings "$f" --debug-file "$H/debug.txt" -p ciao </dev/null 2>&1)" "altro@esempio.it"
[ "$ko" = 0 ] || { echo "--- diagnosi"; cat "$f"; grep -iE "hook|settings" "$HOME/debug.txt" | cut -c1-400 | head -40; }
if [ "$win" = 1 ]; then
  export ACCOUNTFENCE_ID=lavoro
  echo "{\"cwd\":\"C:/\",\"tool_input\":{\"command\":\"cat ~/prova-casa/f\"}}" | "$P" filtro 2>/dev/null && no "comando non fermato" || ok "comando su file altrui fermato"
fi
exit $ko
