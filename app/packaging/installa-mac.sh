#!/bin/bash
# Installa AccountFence per l'utente corrente, senza sudo:  bash installa-mac.sh
set -euo pipefail
cd "$(dirname "$0")"
[ "$(uname -s)" = Darwin ] || { echo "Questo pacchetto è per Mac."; exit 1; }
case "$(uname -m)" in arm64) arch=arm64 ;; *) arch=amd64 ;; esac
app="$HOME/Applications/AccountFence.app"
bin="$app/Contents/MacOS/accountfence"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$HOME/.local/bin"
# File nuovi, firmati solo su questo Mac: l'app non ha la firma a pagamento di Apple.
cat Info.plist > "$app/Contents/Info.plist"
cat icona.icns > "$app/Contents/Resources/icona.icns"
rm -f "$bin"
cat "accountfence-$arch" > "$bin"
chmod 755 "$bin"
ln -sf accountfence "$app/Contents/MacOS/accountfence-vscode"
codesign --force --sign - "$app"
ln -sf "$bin" "$HOME/.local/bin/accountfence"
echo "Fatto. Apri AccountFence da Applicazioni (quella della tua home) o da Spotlight."
echo "Nel terminale: ~/.local/bin/accountfence"
