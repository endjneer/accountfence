#!/bin/sh
# Installa per il solo utente corrente, senza sudo. Per Ubuntu e Debian è meglio il pacchetto .deb.
set -eu
cd "$(dirname "$0")"
command -v bwrap >/dev/null || echo "Attenzione: installa anche bubblewrap (dnf, pacman, zypper... install bubblewrap)."
mkdir -p "$HOME/.local/bin" "$HOME/.local/share/applications" "$HOME/.local/share/icons/hicolor/scalable/apps"
install -m 755 accountfence "$HOME/.local/bin/accountfence"
ln -sf accountfence "$HOME/.local/bin/accountfence-vscode"
sed "s|^Exec=.*|Exec=\"$HOME/.local/bin/accountfence\"|" accountfence.desktop > "$HOME/.local/share/applications/accountfence.desktop"
install -m 644 accountfence.svg "$HOME/.local/share/icons/hicolor/scalable/apps/"
echo "Fatto. Apri AccountFence dal menu, oppure: ~/.local/bin/accountfence"
