#!/bin/bash
# Installs AccountFence for the current user, without sudo:  bash install-mac.sh
set -euo pipefail
cd "$(dirname "$0")"
[ "$(uname -s)" = Darwin ] || { echo "This package is for macOS."; exit 1; }
[ -d AccountFence.app ] || { echo "AccountFence.app is not next to this script: extract the archive again."; exit 1; }
[ ! -d /Applications/AccountFence.app ] || { echo "AccountFence is already in Applications: update that one with the .dmg, or there would be two."; exit 1; }
app="$HOME/Applications/AccountFence.app"
mkdir -p "$HOME/Applications" "$HOME/.local/bin"
# The old copy goes away only when the new one is complete: open sessions still use it.
new="$(mktemp -d "$HOME/Applications/.accountfence.XXXXXX")"
trap 'rm -rf "$new"' EXIT
ditto AccountFence.app "$new/AccountFence.app"
# Without the "downloaded" mark macOS does not block it: the app does not have Apple's paid signature.
xattr -dr com.apple.quarantine "$new/AccountFence.app"
rm -rf "$app"
mv "$new/AccountFence.app" "$app"
ln -sf "$app/Contents/MacOS/accountfence" "$HOME/.local/bin/accountfence"
echo "Done. Open AccountFence from Spotlight or from the Applications folder in your home."
echo "In the terminal: ~/.local/bin/accountfence"
