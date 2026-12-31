#!/bin/sh
# Installs for the current user only, without sudo. On Ubuntu and Debian prefer the .deb package.
set -eu
cd "$(dirname "$0")"
command -v bwrap >/dev/null || echo "Warning: install bubblewrap too (dnf, pacman, zypper... install bubblewrap)."
mkdir -p "$HOME/.local/bin" "$HOME/.local/share/applications" "$HOME/.local/share/icons/hicolor/scalable/apps"
install -m 755 accountfence "$HOME/.local/bin/accountfence"
ln -sf accountfence "$HOME/.local/bin/accountfence-vscode"
sed "s|^Exec=.*|Exec=\"$HOME/.local/bin/accountfence\"|" accountfence.desktop > "$HOME/.local/share/applications/accountfence.desktop"
install -m 644 accountfence.svg "$HOME/.local/share/icons/hicolor/scalable/apps/"
echo "Done. Open AccountFence from the menu, or run: ~/.local/bin/accountfence"
