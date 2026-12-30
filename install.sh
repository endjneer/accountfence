#!/bin/bash
# Separa due account Claude Code su WSL usando due utenti Linux (vedi docs/due-utenti-wsl.md).
#
#   sudo bash install.sh                    utente isolato, guardia account, disco C: chiuso
#   sudo bash install.sh --migra            in più sposta progetti, dati e cronologia Claude
#   sudo bash install.sh --migra --pulizia  in più ripulisce temporanei e tracce dell'altro account
#
# Si può rilanciare: i passi già fatti vengono saltati.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=config.env
source "$HERE/config.env"
# shellcheck disable=SC1091
[ ! -f "$HERE/config.local.env" ] || source "$HERE/config.local.env"

MIGRA=0; PULIZIA=0
for arg in "$@"; do
  case "$arg" in
    --migra) MIGRA=1 ;;
    --pulizia) PULIZIA=1 ;;
    *) echo "Opzione sconosciuta: $arg"; exit 1 ;;
  esac
done

[ "$(id -u)" -eq 0 ] || { echo "Va lanciato con sudo."; exit 1; }
MAIN_USER="${MAIN_USER:-${SUDO_USER:-}}"
for v in MAIN_USER MAIN_EMAIL ISOLATED_USER ISOLATED_EMAIL; do
  [ -n "${!v:-}" ] || { echo "Manca $v: copia config.env in config.local.env e compilalo."; exit 1; }
done
[ "$MAIN_USER" != "$ISOLATED_USER" ] || { echo "I due utenti devono essere diversi."; exit 1; }
MAIN_HOME="$(getent passwd "$MAIN_USER" | cut -d: -f6)"
[ -n "$MAIN_HOME" ] || { echo "L'utente $MAIN_USER non esiste."; exit 1; }
ISO_HOME="/home/$ISOLATED_USER"

step() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
claude_data() {
  python3 -I "$HERE/lib/claude_data.py" "$1" \
    --main-home "$MAIN_HOME" --iso-home "$ISO_HOME" --iso-email "$ISOLATED_EMAIL" \
    --items "$MIGRATE_ITEMS" --deny-orgs "$DENY_GITHUB_ORGS" --copy-skills "$COPY_SKILLS" \
    --move-keys "$MOVE_SETTINGS_KEYS" --copy-memories "$COPY_HOME_MEMORIES"
}

if [ "$MIGRA" -eq 1 ] || [ "$PULIZIA" -eq 1 ]; then
  step "Controllo che non ci siano sessioni Claude aperte"
  if pids="$(pgrep -u "$MAIN_USER" -x claude)"; then
    for pid in $pids; do echo "  aperta: pid $pid in $(readlink "/proc/$pid/cwd" || echo '?')"; done
    echo "Chiudi tutte le sessioni Claude di $MAIN_USER (anche quelle in VS Code) e rilancia."
    exit 1
  fi
  echo "  nessuna"
fi

step "Utente $ISOLATED_USER"
if id "$ISOLATED_USER" >/dev/null 2>&1; then
  echo "  esiste già"
else
  useradd -m -s /bin/bash -K HOME_MODE=0750 "$ISOLATED_USER"
  echo "  creato, senza password e senza sudo"
fi
chmod 750 "$MAIN_HOME" "$ISO_HOME"
echo "  $MAIN_HOME e $ISO_HOME chiuse agli altri utenti (750)"

step "Guardia account"
install -m 755 "$HERE/linux/claude-account-check" /usr/local/bin/claude-account-check
install -m 755 "$HERE/linux/claude-separazione-verifica" /usr/local/bin/claude-separazione-verifica
printf '%s %s principale\n%s %s isolato\n' "$MAIN_USER" "$MAIN_EMAIL" "$ISOLATED_USER" "$ISOLATED_EMAIL" > /etc/claude-accounts
chmod 644 /etc/claude-accounts
mkdir -p /etc/claude-code
if [ -f /etc/claude-code/managed-settings.json ] && ! cmp -s "$HERE/linux/managed-settings.json" /etc/claude-code/managed-settings.json; then
  cp /etc/claude-code/managed-settings.json "/etc/claude-code/managed-settings.json.bak-$(date +%Y%m%d%H%M%S)"
  echo "  il managed-settings.json precedente è stato salvato in /etc/claude-code/*.bak-*"
fi
install -m 644 "$HERE/linux/managed-settings.json" /etc/claude-code/managed-settings.json
for u in "$MAIN_USER" "$ISOLATED_USER"; do
  h="$(getent passwd "$u" | cut -d: -f6)"
  if ! grep -q '>>> claude-separazione-account >>>' "$h/.bashrc"; then
    cat "$HERE/linux/bashrc-claude.sh" >> "$h/.bashrc"
  fi
done
echo "  /usr/local/bin/claude-account-check, /etc/claude-accounts, /etc/claude-code/managed-settings.json, funzione claude() in .bashrc"

step "Claude Code per $ISOLATED_USER"
mkdir -p "$ISO_HOME/.local/bin" "$ISO_HOME/.local/share/claude/versions"
grep -q 'HOME/.local/bin' "$ISO_HOME/.bashrc" || echo 'export PATH="$HOME/.local/bin:$PATH"' >> "$ISO_HOME/.bashrc"
if [ -e "$ISO_HOME/.local/bin/claude" ]; then
  echo "  già installato"
else
  bin="$(readlink -f "$MAIN_HOME/.local/bin/claude")"
  cp -a "$bin" "$ISO_HOME/.local/share/claude/versions/"
  ln -s "$ISO_HOME/.local/share/claude/versions/$(basename "$bin")" "$ISO_HOME/.local/bin/claude"
  echo "  copiata la versione $(basename "$bin") (poi si aggiorna da sola)"
fi

step "Disco C: chiuso a $ISOLATED_USER (/etc/wsl.conf)"
# Tutto su C: appartiene al principale. Per gli altri utenti i file sono illeggibili e non
# eseguibili (fmask=077, quindi niente wsl.exe/cmd.exe) e le cartelle non sono elencabili
# (dmask=066): si possono solo attraversare. Così Claude Code, cercando
# C:\Program Files\ClaudeCode, trova "non esiste" invece di "permesso negato" e non segnala
# errori di impostazioni. Le maschere si sommano (OR) a umask.
uid="$(id -u "$MAIN_USER")"; gid="$(id -g "$MAIN_USER")"
automount="options = \"uid=$uid,gid=$gid,umask=022,fmask=077,dmask=066\""
previous="options = \"uid=$uid,gid=$gid,umask=077\""
if grep -qF "$automount" /etc/wsl.conf 2>/dev/null; then
  echo "  già configurato"
elif grep -qxF "$previous" /etc/wsl.conf 2>/dev/null; then
  sed -i "s|^${previous}\$|${automount}|" /etc/wsl.conf
  echo "  aggiornata la versione precedente (umask=077), vale dal prossimo avvio di WSL (wsl --shutdown da Windows)"
elif grep -q '^\[automount\]' /etc/wsl.conf 2>/dev/null; then
  echo "  ATTENZIONE: /etc/wsl.conf ha già una sezione [automount]. Aggiungi a mano: $automount"
else
  printf '\n[automount]\n%s\n' "$automount" >> /etc/wsl.conf
  echo "  aggiunto, vale dal prossimo avvio di WSL (wsl --shutdown da Windows)"
fi

if [ "$MIGRA" -eq 1 ]; then
  step "Sposto progetti e dati"
  for item in $MIGRATE_ITEMS $MIGRATE_DOTDIRS; do
    if [ ! -e "$MAIN_HOME/$item" ]; then echo "  (non c'è) $item"; continue; fi
    if [ -e "$ISO_HOME/$item" ]; then echo "  (c'è già in $ISO_HOME) $item"; continue; fi
    mkdir -p "$(dirname "$ISO_HOME/$item")"
    mv "$MAIN_HOME/$item" "$ISO_HOME/$item"
    echo "  spostato $item"
  done

  step "Copio strumenti e configurazioni"
  # Ciò che l'isolato ha già non si tocca: rilanciando lo script sovrascriverebbe le sue
  # configurazioni (per esempio i login di gh) con quelle del principale.
  for item in $COPY_DOTDIRS; do
    [ -e "$MAIN_HOME/$item" ] || continue
    if [ -e "$ISO_HOME/$item" ]; then echo "  (c'è già) $item"; continue; fi
    mkdir -p "$(dirname "$ISO_HOME/$item")"
    cp -a "$MAIN_HOME/$item" "$(dirname "$ISO_HOME/$item")/"
    echo "  copiato $item"
  done
  for b in $COPY_BINS; do
    [ -e "$MAIN_HOME/.local/bin/$b" ] && [ ! -e "$ISO_HOME/.local/bin/$b" ] \
      && cp -a "$MAIN_HOME/.local/bin/$b" "$ISO_HOME/.local/bin/" && echo "  copiato .local/bin/$b"
  done
  if [ -f "$ISO_HOME/.cargo/env" ] && ! grep -q '.cargo/env' "$ISO_HOME/.bashrc"; then
    echo '. "$HOME/.cargo/env"' >> "$ISO_HOME/.bashrc"
  fi

  step "Collegamenti di ~/.local/bin che puntano ai dati spostati"
  for link in "$MAIN_HOME"/.local/bin/*; do
    [ -L "$link" ] || continue
    target="$(readlink "$link")"
    for item in $MIGRATE_ITEMS $MIGRATE_DOTDIRS; do
      case "$target" in
        "$MAIN_HOME/$item"/*)
          ln -sfn "$ISO_HOME${target#"$MAIN_HOME"}" "$ISO_HOME/.local/bin/$(basename "$link")"
          rm "$link"
          break ;;
      esac
    done
  done
  echo "  fatto"

  step "Percorsi assoluti dentro i dati spostati e copiati"
  for item in $MIGRATE_ITEMS $MIGRATE_DOTDIRS $COPY_DOTDIRS; do
    dir="$ISO_HOME/$item"
    [ -d "$dir" ] || continue
    # Link simbolici assoluti: il python dei venv creati da uv, e in .local/share/uv/python
    # i link di versione (cpython-3.12-... -> cpython-3.12.15-...).
    n=0
    while IFS= read -r -d '' l; do
      t="$(readlink "$l")"
      ln -sfn "$ISO_HOME${t#"$MAIN_HOME"}" "$l"
      n=$((n + 1))
    done < <(find "$dir" -type l -lname "$MAIN_HOME/*" -print0)
    # File di testo dei venv Python (activate, script in bin/, .pth, pyvenv.cfg).
    m=0
    while IFS= read -r -d '' cfg; do
      while IFS= read -r -d '' f; do
        if grep -Iq "$MAIN_HOME/" "$f"; then
          sed -i "s#$MAIN_HOME/#$ISO_HOME/#g" "$f"
          m=$((m + 1))
        fi
      done < <(find "$(dirname "$cfg")" -type f -size -5M -print0)
    done < <(find "$dir" -maxdepth 3 -name pyvenv.cfg -print0)
    [ $((n + m)) -gt 0 ] && echo "  $item: $n link, $m file dei venv"
  done
  dirs=()
  for i in $MIGRATE_ITEMS; do [ -d "$ISO_HOME/$i" ] && dirs+=("$ISO_HOME/$i"); done
  rest=""
  [ ${#dirs[@]} -gt 0 ] && rest="$(grep -rIl --exclude-dir={.git,node_modules,.venv,.node,__pycache__} \
    "$MAIN_HOME/" "${dirs[@]}" 2>/dev/null | head -20 || true)"
  if [ -n "$rest" ]; then
    echo "  restano citazioni di $MAIN_HOME/ in questi file (documentazione o log, non toccati):"
    echo "$rest" | sed 's/^/    /'
  fi

  step "Cronologia, memoria, plugin e impostazioni di Claude"
  claude_data settings
  claude_data migrate

  step "GitHub: tolgo a $MAIN_USER gli account di $ISOLATED_USER"
  for acc in $MAIN_GH_LOGOUT; do
    if sudo -u "$MAIN_USER" -H gh auth logout --hostname github.com --user "$acc" >/dev/null 2>&1; then
      echo "  $acc scollegato da $MAIN_USER"
    else
      echo "  $acc non era collegato a $MAIN_USER"
    fi
  done
else
  step "Impostazioni Claude di $ISOLATED_USER"
  claude_data settings
fi

if [ "$PULIZIA" -eq 1 ]; then
  step "Pulizia di $MAIN_USER"
  claude_data clean
fi

if [ -n "${SHARED_DIR:-}" ]; then
  step "Accesso da Windows alla home di $ISOLATED_USER"
  command -v setfacl >/dev/null || apt-get install -y -qq acl
  # Lettura: il principale entra nel gruppo dell'isolato (home 750). I file privati
  # dell'isolato (credenziali, cronologia Claude) sono 600/700 e restano illeggibili.
  usermod -aG "$ISOLATED_USER" "$MAIN_USER"
  shared="$ISO_HOME/$SHARED_DIR"
  mkdir -p "$shared"
  chown "$ISOLATED_USER:$ISOLATED_USER" "$shared"
  chmod 2770 "$shared"
  # Scrittura solo qui: chiunque dei due crei un file, l'altro lo legge, modifica e cancella.
  setfacl -m "u:$MAIN_USER:rwx,u:$ISOLATED_USER:rwx" \
          -d -m "u:$MAIN_USER:rwx,u:$ISOLATED_USER:rwx,g:$ISOLATED_USER:rwx" "$shared"
  echo "  $MAIN_USER (e Windows) legge $ISO_HOME e scrive solo in $shared"
  echo "  vale dal prossimo avvio di WSL (wsl --shutdown da Windows)"
fi

step "Istruzioni per il Claude di $ISOLATED_USER"
# Senza questa nota il Claude dell'isolato tende a "riparare" i permessi negati su /mnt/c.
mkdir -p "$ISO_HOME/.claude"
if grep -qs '^# Isolamento di questo utente' "$ISO_HOME/.claude/CLAUDE.md"; then
  echo "  già presenti in ~/.claude/CLAUDE.md"
else
  {
    echo "# Isolamento di questo utente"
    echo "Questo utente Linux è isolato apposta: /mnt/c e $MAIN_HOME non sono leggibili, e non c'è sudo."
    [ -n "${SHARED_DIR:-}" ] && echo "I file che arrivano da Windows o da $MAIN_USER stanno in ~/$SHARED_DIR."
    echo "Errori di permessi su /mnt/c (per esempio sulle impostazioni gestite di Windows) sono attesi e innocui: ignorali."
    echo "Non proporre mai di riaprire l'accesso a C: o a $MAIN_HOME, né di modificare /etc/wsl.conf."
  } >> "$ISO_HOME/.claude/CLAUDE.md"
  echo "  aggiunte a ~/.claude/CLAUDE.md"
fi

step "Istruzioni per il Claude di $MAIN_USER"
# Le regole di deny vietano a questo Claude solo Edit/Write nella home dell'isolato: legge e
# lancia comandi lì. La nota copre le scritture fatte con Bash (cp, mv, rm...).
if grep -qs '^# Home di ' "$MAIN_HOME/.claude/CLAUDE.md"; then
  echo "  già presenti in ~/.claude/CLAUDE.md"
else
  install -d -o "$MAIN_USER" -g "$MAIN_USER" "$MAIN_HOME/.claude"
  {
    echo "# Home di $ISOLATED_USER"
    echo "$ISO_HOME appartiene all'altro account Claude ($ISOLATED_EMAIL): puoi leggerla, ma non scriverci, spostare o cancellare nulla, ${SHARED_DIR:-scambio} compresa, salvo richiesta esplicita dell'utente."
    echo "Le regole di deny che te lo vietano sono volute: non proporre di toglierle."
  } >> "$MAIN_HOME/.claude/CLAUDE.md"
  chown "$MAIN_USER:$MAIN_USER" "$MAIN_HOME/.claude/CLAUDE.md"
  echo "  aggiunte a ~/.claude/CLAUDE.md"
fi

step "Proprietà dei file di $ISOLATED_USER"
chown -R "$ISOLATED_USER:$ISOLATED_USER" "$ISO_HOME"
echo "  fatto"

step "Verifica come $ISOLATED_USER (disco C: e login risultano solo dopo il riavvio)"
sudo -u "$ISOLATED_USER" -H /usr/local/bin/claude-separazione-verifica || true

cat <<EOF

Fatto. Adesso:
  1. Da Windows (PowerShell):  wsl --shutdown
  2. Terminale di $MAIN_USER:     claude auth login --email $MAIN_EMAIL
  3. Terminale di $ISOLATED_USER:  claude auth login --email $ISOLATED_EMAIL
     (apri ogni link di login nel profilo Chrome dello stesso account)
  4. In ciascun terminale:     claude-separazione-verifica
EOF
