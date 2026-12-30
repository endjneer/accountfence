#!/bin/bash
# Separa due account Claude Code su macOS usando due utenti (vedi macos/README.md).
#
#   sudo bash macos/install.sh
#
# L'utente principale ha accesso pieno alle cartelle del secondo; il suo Claude no.
# Si può rilanciare: rimette anche a posto i permessi dei file spostati fra i due utenti.
# Compatibile con il bash 3.2 di macOS.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=config.env
source "$HERE/config.env"
# shellcheck disable=SC1091
[ ! -f "$HERE/config.local.env" ] || source "$HERE/config.local.env"
# Cartella che Claude Code somma a managed-settings.json: eventuali regole aziendali restano valide.
# I comandi eseguiti come l'altro utente non partono da una cartella che lui non può leggere.
cd /
MANAGED_DIR="/Library/Application Support/ClaudeCode/managed-settings.d"

[ "$(uname -s)" = Darwin ] || { echo "Questo script è per macOS. Su WSL usa install.sh nella cartella principale."; exit 1; }
[ "$(id -u)" -eq 0 ] || { echo "Va lanciato con sudo."; exit 1; }
MAIN_USER="${MAIN_USER:-${SUDO_USER:-}}"
[ -n "$MAIN_USER" ] && [ "$MAIN_USER" != root ] || { echo "Imposta MAIN_USER in macos/config.local.env."; exit 1; }
for v in MAIN_EMAIL ISOLATED_USER ISOLATED_EMAIL; do
  [ -n "${!v:-}" ] || { echo "Manca $v: copia config.env in config.local.env e compilalo."; exit 1; }
done
[ "$MAIN_USER" != "$ISOLATED_USER" ] || { echo "I due utenti devono essere diversi: lancia lo script dal principale."; exit 1; }

step() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
home_of() { { dscl . -read "/Users/$1" NFSHomeDirectory 2>/dev/null || true; } | sed -n 's/^NFSHomeDirectory: //p'; }
# Nelle home si scrive sempre come il loro proprietario, mai come root: un link messo lì dentro
# porterebbe root a modificare file di sistema.
come() { local u="$1"; shift; sudo -u "$u" -H "$@"; }
check_home() {
  # Il percorso finisce nel profilo della sandbox e nei permessi: solo /Users/nome, senza sorprese.
  [[ "$1" =~ ^/Users/[A-Za-z0-9._-]+$ ]] || { echo "Home non gestita: '$1' (attesa /Users/nome)"; exit 1; }
}

id "$MAIN_USER" >/dev/null 2>&1 || { echo "L'utente $MAIN_USER non esiste."; exit 1; }
MAIN_HOME="$(home_of "$MAIN_USER")"
check_home "$MAIN_HOME"

step "Utente $ISOLATED_USER"
if id "$ISOLATED_USER" >/dev/null 2>&1; then
  echo "  esiste già"
else
  echo "  scegli la password del nuovo utente:"
  sysadminctl -addUser "$ISOLATED_USER" -fullName "$ISOLATED_USER" -password - || true
  id "$ISOLATED_USER" >/dev/null 2>&1 || {
    echo "Creazione non riuscita. Crealo da Impostazioni di Sistema → Utenti e gruppi (tipo Standard) e rilancia."; exit 1; }
  echo "  creato, senza diritti di amministratore"
fi
ISO_HOME="$(home_of "$ISOLATED_USER")"
check_home "$ISO_HOME"
[ -d "$ISO_HOME" ] || createhomedir -c -u "$ISOLATED_USER" >/dev/null
[ -d "$ISO_HOME" ] || { echo "Manca $ISO_HOME: entra una volta come $ISOLATED_USER e rilancia."; exit 1; }
if dseditgroup -o checkmember -m "$ISOLATED_USER" admin >/dev/null 2>&1; then
  echo "  ATTENZIONE: $ISOLATED_USER è amministratore e con sudo può leggere tutto. Meglio renderlo Standard."
fi
# Su macOS tutti gli utenti sono nel gruppo staff: 750 non basterebbe.
chmod 700 "$MAIN_HOME" "$ISO_HOME"
echo "  $MAIN_HOME e $ISO_HOME chiuse agli altri utenti (700)"

step "Accesso di $MAIN_USER alle cartelle di $ISOLATED_USER"
# Restano private le cartelle con credenziali e cronologia. Vanno create prima delle ACL, altrimenti
# erediterebbero l'accesso. Library appartiene al sistema e non si tocca.
come "$ISOLATED_USER" mkdir -p -m 700 "$ISO_HOME/.claude" "$ISO_HOME/.ssh" "$ISO_HOME/.gnupg"
# writesecurity serve per chmod sui file creati dall'altro utente (per esempio chmod +x).
rights="read,write,execute,append,delete,readattr,writeattr,readextattr,writeextattr,readsecurity,writesecurity"
inherit="$rights,delete_child,file_inherit,directory_inherit"
warn=0
# Entrambi gli utenti: così anche i file creati dal principale restano usabili dal secondo.
for u in "$MAIN_USER" "$ISOLATED_USER"; do
  # Prima si toglie la stessa regola, per non accumularne copie a ogni rilancio.
  chmod -a "user:$u allow $inherit" "$ISO_HOME" 2>/dev/null || true
  chmod +a "user:$u allow $inherit" "$ISO_HOME"
done
# Ogni utente sistema i file di cui è proprietario; prima il secondo, che dà accesso al principale.
for owner in "$ISOLATED_USER" "$MAIN_USER"; do
  while IFS= read -r -d '' item; do
    case "$(basename "$item")" in Library|.claude|.claude.json*|.ssh|.gnupg|.Trash|.CFUserTextEncoding) continue ;; esac
    for u in "$MAIN_USER" "$ISOLATED_USER"; do
      come "$owner" find "$item" -type d -user "$owner" -exec chmod -h -a "user:$u allow $inherit" {} + 2>/dev/null </dev/null || true
      come "$owner" find "$item" -type f -user "$owner" -exec chmod -h -a "user:$u allow $rights" {} + 2>/dev/null </dev/null || true
      come "$owner" find "$item" -type d -user "$owner" -exec chmod -h +a "user:$u allow $inherit" {} + </dev/null || warn=1
      come "$owner" find "$item" -type f -user "$owner" -exec chmod -h +a "user:$u allow $rights" {} + </dev/null || warn=1
    done
  done < <(find "$ISO_HOME" -mindepth 1 -maxdepth 1 ! -type l -print0)
done
echo "  lettura e scrittura, anche sui file futuri (escluse Library, .claude, .ssh, .gnupg)"
[ "$warn" -eq 0 ] || echo "  ATTENZIONE: alcuni file sono stati saltati. Dai a Terminale l'Accesso completo al disco (Privacy e sicurezza) e rilancia."

step "Git nelle cartelle di $ISOLATED_USER"
# Git rifiuta i repo di un altro proprietario ("dubious ownership"), qualunque siano i permessi.
# Senza gli strumenti di Xcode /usr/bin/git aprirebbe una finestra di installazione.
if xcode-select -p >/dev/null 2>&1; then
  for u in "$MAIN_USER" "$ISOLATED_USER"; do
    come "$u" git config --global --get-all safe.directory 2>/dev/null | grep -qxF "$ISO_HOME/*" \
      || come "$u" git config --global --add safe.directory "$ISO_HOME/*"
  done
  echo "  repo accettati per entrambi gli utenti (serve git 2.46 o successivo)"
else
  echo "  git non è installato: dopo averlo installato rilancia questo script"
fi

step "Guardia account e isolamento di Claude"
mkdir -p /usr/local/bin "$MANAGED_DIR"
for f in claude-account-check claude-isolato claude-separazione-verifica; do
  install -m 755 -o root -g wheel "$HERE/$f" "/usr/local/bin/$f"
done
printf '%s %s principale %s\n%s %s isolato %s\n' "$MAIN_USER" "$MAIN_EMAIL" "$MAIN_HOME" \
  "$ISOLATED_USER" "$ISOLATED_EMAIL" "$ISO_HOME" > /etc/claude-accounts
chmod 644 /etc/claude-accounts
install -m 644 -o root -g wheel "$HERE/../linux/managed-settings.json" "$MANAGED_DIR/50-claude-separazione.json"
for u in "$MAIN_USER" "$ISOLATED_USER"; do
  rc="$(home_of "$u")/.zshrc"
  if ! come "$u" grep -qs '>>> claude-separazione-account >>>' "$rc"; then
    come "$u" tee -a "$rc" < "$HERE/zshrc-claude.sh" >/dev/null
  fi
done
echo "  installati in /usr/local/bin, /etc/claude-accounts, $MANAGED_DIR e ~/.zshrc"

step "Claude Code per $ISOLATED_USER"
if [ -e "$ISO_HOME/.local/bin/claude" ] || [ -x /opt/homebrew/bin/claude ] || [ -x /usr/local/bin/claude ]; then
  echo "  già disponibile"
else
  echo "  da installare, nel terminale di $ISOLATED_USER:  curl -fsSL https://claude.ai/install.sh | bash"
fi

step "Regole per il Claude di $ISOLATED_USER"
settings="$ISO_HOME/.claude/settings.json"
rules=""
for org in $DENY_GITHUB_ORGS; do rules="$rules${rules:+, }\"Bash(*$org*)\""; done
if [ -z "$rules" ]; then
  echo "  nessuna"
elif come "$ISOLATED_USER" grep -qsF "$rules" "$settings"; then
  echo "  già presenti"
elif [ -e "$settings" ] || [ -L "$settings" ]; then
  echo "  $settings esiste già e non viene toccato. Controlla che in permissions.deny ci sia: $rules"
else
  printf '{\n  "permissions": {\n    "deny": [%s]\n  }\n}\n' "$rules" | come "$ISOLATED_USER" tee "$settings" >/dev/null
  echo "  organizzazioni GitHub vietate: $DENY_GITHUB_ORGS"
fi

step "Istruzioni per i due Claude"
note() { # utente, sua home, home dell'altro
  local f="$2/.claude/CLAUDE.md"
  come "$1" grep -qs '# Isolamento fra account Claude' "$f" && return 0
  come "$1" mkdir -p "$2/.claude"
  {
    echo
    echo "# Isolamento fra account Claude"
    echo "$3 appartiene a un altro account Claude e non è accessibile da qui, per scelta."
    echo "Gli errori di permesso su quella cartella sono attesi: non cercare di aggirarli e non proporre di toglierli."
  } | come "$1" tee -a "$f" >/dev/null
}
note "$MAIN_USER" "$MAIN_HOME" "$ISO_HOME"
note "$ISOLATED_USER" "$ISO_HOME" "$MAIN_HOME"
echo "  presenti in ~/.claude/CLAUDE.md di entrambi"

cat <<FINE

Fatto. Adesso:
  1. Chiudi le sessioni Claude aperte e apri un terminale nuovo.
  2. Come $MAIN_USER:  claude auth login --email $MAIN_EMAIL
  3. Entra in macOS come $ISOLATED_USER (cambio rapido utente) e nel suo terminale:
                claude auth login --email $ISOLATED_EMAIL
  4. In ciascun utente:  claude-separazione-verifica
  5. Se usi VS Code, aggiungi alle sue impostazioni, per $MAIN_USER:
                "claudeCode.claudeProcessWrapper": "/usr/local/bin/claude-isolato"
FINE
