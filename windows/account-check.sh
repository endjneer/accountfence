#!/usr/bin/env bash
# Controlla che il Claude Code di Windows sia collegato all'account previsto.
# Gira con il bash di Git for Windows (niente PowerShell, nessuna execution policy da toccare).
#   hook    esce 2 con un messaggio se l'account è sbagliato (hook SessionStart/UserPromptSubmit)
#   status  stampa una riga per la status line
# L'email attesa viene scritta qui da install-windows.sh.

mode="${1:-hook}"
expected="__WIN_EMAIL__"
cfg="${CLAUDE_CONFIG_DIR:-$HOME}/.claude.json"

actual="$(tr -d '\r\n' < "$cfg" 2>/dev/null | sed -E 's/.*"oauthAccount"//' \
  | grep -o '"emailAddress": *"[^"]*"' | head -1 | sed -E 's/.*"([^"]*)"$/\1/')"

if [ "$actual" = "$expected" ]; then
  [ "$mode" = status ] && echo "👤 $actual"
  exit 0
fi

shown="${actual:-nessun account}"
if [ "$mode" = status ]; then
  printf '\033[1;31m⛔ ACCOUNT SBAGLIATO: %s (atteso %s)\033[0m\n' "$shown" "$expected"
  exit 0
fi
{
  echo "⛔ Claude Code è collegato a: $shown"
  echo "   Qui va usato: $expected"
  echo "   Rimedio: claude auth logout, poi claude auth login --email $expected"
  echo "   Apri il link di login nel profilo Chrome di $expected, non in un altro."
} >&2
exit 2
