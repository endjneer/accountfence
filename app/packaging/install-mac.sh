#!/bin/bash
# Installs AccountFence for the current user, without sudo:  bash install-mac.sh
set -euo pipefail
cd "$(dirname "$0")"
[ "$(uname -s)" = Darwin ] || { echo "This package is for macOS."; exit 1; }
app="$HOME/Applications/AccountFence.app"
mkdir -p "$HOME/Applications" "$HOME/.local/bin"
rm -rf "$app"
ditto AccountFence.app "$app"
# Without the "downloaded" mark macOS does not block it: the app does not have Apple's paid signature.
xattr -dr com.apple.quarantine "$app"
ln -sf "$app/Contents/MacOS/accountfence" "$HOME/.local/bin/accountfence"
echo "Done. Open AccountFence from Spotlight or from the Applications folder in your home."
echo "In the terminal: ~/.local/bin/accountfence"
