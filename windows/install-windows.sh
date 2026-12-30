#!/bin/bash
# Parte Windows: guardia account nel Claude Code di Windows e profili di Windows Terminal.
# Si lancia da WSL come utente principale, senza sudo (serve l'accesso a C:):
#   bash windows/install-windows.sh
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../config.env
source "$HERE/../config.env"
# shellcheck disable=SC1091
[ ! -f "$HERE/../config.local.env" ] || source "$HERE/../config.local.env"
MAIN_USER="${MAIN_USER:-$(id -un)}"
for v in ISOLATED_USER WIN_USER WIN_EMAIL; do
  [ -n "${!v:-}" ] || { echo "Manca $v: copia config.env in config.local.env e compilalo."; exit 1; }
done

WIN_HOME="/mnt/c/Users/$WIN_USER"
[ -d "$WIN_HOME" ] || { echo "Non trovo $WIN_HOME (lancialo come $MAIN_USER, non come $ISOLATED_USER)."; exit 1; }

echo "== Guardia account nel Claude Code di Windows"
mkdir -p "$WIN_HOME/.claude"
GIT_BASH="C:/Program Files/Git/bin/bash.exe"
[ -f "/mnt/c/Program Files/Git/bin/bash.exe" ] || { echo "Serve Git for Windows ($GIT_BASH)."; exit 1; }
sed "s/__WIN_EMAIL__/$WIN_EMAIL/" "$HERE/account-check.sh" > "$WIN_HOME/.claude/account-check.sh"
python3 -I - "$WIN_HOME/.claude/settings.json" "$GIT_BASH" "C:/Users/$WIN_USER/.claude/account-check.sh" <<'EOF'
import json, os, shutil, sys

path, bash, script = sys.argv[1:]
# Percorsi completi con barre in avanti: il comando funziona sia se gli hook girano in cmd
# sia in Git Bash, e non finisce per errore nel bash di WSL.
cmd = f'"{bash}" "{script}"'
data = {}
if os.path.exists(path):
    data = json.load(open(path, encoding="utf-8"))
    if not os.path.exists(path + ".bak-separazione"):
        shutil.copy2(path, path + ".bak-separazione")
hooks = data.setdefault("hooks", {})
for event in ("SessionStart", "UserPromptSubmit"):
    groups = hooks.setdefault(event, [])
    if not any(h.get("command", "").startswith(cmd) for g in groups for h in g.get("hooks", [])):
        groups.append({"hooks": [{"type": "command", "command": f"{cmd} hook"}]})
data["statusLine"] = {"type": "command", "command": f"{cmd} status"}
with open(path, "w", encoding="utf-8") as f:
    json.dump(data, f, indent=2, ensure_ascii=False)
    f.write("\n")
print(f"  hook e status line in {path}")
EOF

echo "== Profili di Windows Terminal"
frag="$WIN_HOME/AppData/Local/Microsoft/Windows Terminal/Fragments/claude-separazione"
mkdir -p "$frag"
python3 -I - "$frag/profili.json" "$WSL_DISTRO" "$MAIN_USER" "$ISOLATED_USER" <<'EOF'
import json, sys, uuid

path, distro, main_user, iso_user = sys.argv[1:]

def profile(user, color):
    return {
        # guid stabile: rilanciando lo script il profilo non si duplica.
        "guid": "{%s}" % uuid.uuid5(uuid.NAMESPACE_URL, f"claude-separazione/{distro}/{user}"),
        "name": f"{user} (WSL)",
        "commandline": f"wsl.exe -d {distro} -u {user} --cd ~",
        "tabColor": color,
        "tabTitle": user,
        "suppressApplicationTitle": True,
    }

json.dump({"profiles": [profile(main_user, "#2563EB"), profile(iso_user, "#C2410C")]},
          open(path, "w", encoding="utf-8"), indent=2)
print(f"  {path}")
EOF
echo "  riapri Windows Terminal: trovi i profili '$MAIN_USER (WSL)' (blu) e '$ISOLATED_USER (WSL)' (arancione)"
