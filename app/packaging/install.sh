#!/bin/sh
# Installs for the current user only, without sudo. On Ubuntu and Debian prefer the .deb package.
set -eu
cd "$(dirname "$0")"
no() { echo "$1"; exit 1; }
[ ! -e /usr/bin/accountfence ] || no "AccountFence is already installed with the .deb package: update that one, or this copy would hide it."
command -v bwrap >/dev/null || no "Install bubblewrap first (dnf, pacman, zypper... install bubblewrap), then run this again."
bwrap --dev-bind / / --tmpfs /tmp --remount-ro /tmp true || no "The sandbox does not start here. On Ubuntu and Debian install the .deb package. Elsewhere see bubblewrap's error above."
mkdir -p "$HOME/.local/bin" "$HOME/.local/share/applications" "$HOME/.local/share/icons/hicolor/scalable/apps"
install -m 755 accountfence "$HOME/.local/bin/accountfence"
ln -sf accountfence "$HOME/.local/bin/accountfence-vscode"
sed "s|^Exec=.*|Exec=\"$HOME/.local/bin/accountfence\"|" accountfence.desktop > "$HOME/.local/share/applications/accountfence.desktop"
install -m 644 accountfence.svg "$HOME/.local/share/icons/hicolor/scalable/apps/"
echo "Done. Open AccountFence from the menu, or run: ~/.local/bin/accountfence"
