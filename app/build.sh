#!/bin/bash
# Writes to app/dist: .deb and .tar.gz for Linux (amd64, arm64), .tar.gz for macOS, Setup for Windows.
# Needs go, dpkg-deb and makensis (apt install nsis).
set -euo pipefail
cd "$(dirname "$0")"
# The real version is chosen at release time (Release workflow); without one this is a local build.
V="${1:-0.0.0}"
export CGO_ENABLED=0
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p dist
build() { GOOS="$1" GOARCH="$2" go build -trimpath -ldflags "-s -w -X main.version=$V $4" -o "$3" .; }

go test .
for arch in amd64 arm64; do
  t="$work/accountfence-$V-linux-$arch"
  mkdir -p "$t"
  build linux "$arch" "$t/accountfence" ""
  cp packaging/accountfence.desktop packaging/accountfence.svg packaging/install.sh ../README.md ../README.it.md ../LICENSE font/OFL.txt "$t/"
  chmod 755 "$t/install.sh"
  tar -C "$work" --owner=0 --group=0 -czf "dist/$(basename "$t").tar.gz" "$(basename "$t")"

  d="$work/deb-$arch"
  install -D -m 755 "$t/accountfence" "$d/usr/bin/accountfence"
  ln -s accountfence "$d/usr/bin/accountfence-vscode"
  install -D -m 644 packaging/accountfence.desktop "$d/usr/share/applications/accountfence.desktop"
  install -D -m 644 packaging/accountfence.svg "$d/usr/share/icons/hicolor/scalable/apps/accountfence.svg"
  install -D -m 644 ../LICENSE "$d/usr/share/doc/accountfence/copyright"
  install -D -m 644 font/OFL.txt "$d/usr/share/doc/accountfence/OFL.txt"
  install -D -m 644 packaging/apparmor "$d/usr/share/accountfence/apparmor"
  install -D -m 755 packaging/postinst "$d/DEBIAN/postinst"
  install -D -m 755 packaging/prerm "$d/DEBIAN/prerm"
  cat > "$d/DEBIAN/control" <<END
Package: accountfence
Version: $V
Architecture: $arch
Maintainer: AccountFence <contact@accountfence.dev>
Depends: bubblewrap
Section: devel
Priority: optional
Description: Several Claude Code accounts on one computer, kept apart
 Each profile has its own login, history and folders, hidden from the others.
END
  dpkg-deb --root-owner-group -b "$d" "dist/accountfence_${V}_$arch.deb" >/dev/null
done

m="$work/accountfence-$V-mac"
mkdir -p "$m"
for arch in amd64 arm64; do build darwin "$arch" "$m/accountfence-$arch" ""; done
sed "s/VERSION/$V/" packaging/Info.plist > "$m/Info.plist"
cp packaging/icon.icns packaging/install-mac.sh ../README.md ../README.it.md ../LICENSE font/OFL.txt "$m/"
tar -C "$work" --owner=0 --group=0 -czf "dist/$(basename "$m").tar.gz" "$(basename "$m")"

w="$work/win"
mkdir -p "$w"
build windows amd64 "$w/accountfence.exe" ""
# Same program without the black console window. The names differ by more than letter case.
build windows amd64 "$w/AccountFenceApp.exe" "-H windowsgui"
cp "$w/accountfence.exe" "$w/accountfence-vscode.exe"
cp font/OFL.txt "$w/OFL.txt"; cp ../LICENSE "$w/LICENSE.txt"
makensis -V2 -INPUTCHARSET UTF8 "-DVERSION=$V" "-DSRC=$w" "-DOUT=$PWD/dist/AccountFence-$V-Setup.exe" packaging/windows.nsi
ls -lh dist
