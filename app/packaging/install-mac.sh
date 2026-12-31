#!/bin/bash
# Installs AccountFence for the current user, without sudo:  bash install-mac.sh
set -euo pipefail
cd "$(dirname "$0")"
[ "$(uname -s)" = Darwin ] || { echo "This package is for macOS."; exit 1; }
case "$(uname -m)" in arm64) arch=arm64 ;; *) arch=amd64 ;; esac
app="$HOME/Applications/AccountFence.app"
bin="$app/Contents/MacOS/accountfence"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$HOME/.local/bin"
# New files, signed on this Mac only: the app does not have Apple's paid signature.
cat Info.plist > "$app/Contents/Info.plist"
cat icon.icns > "$app/Contents/Resources/icon.icns"
rm -f "$bin"
cat "accountfence-$arch" > "$bin"
chmod 755 "$bin"
ln -sf accountfence "$app/Contents/MacOS/accountfence-vscode"
codesign --force --sign - "$app"
ln -sf "$bin" "$HOME/.local/bin/accountfence"
echo "Done. Open AccountFence from Spotlight or from the Applications folder in your home."
echo "In the terminal: ~/.local/bin/accountfence"
