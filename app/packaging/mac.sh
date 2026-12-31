#!/bin/bash
# Builds the Mac packages in app/dist, both with the same app for Apple silicon and Intel:
#   AccountFence-VERSION.dmg          to drag into Applications
#   accountfence-VERSION-mac.tar.gz   to install from the terminal
# Runs only on macOS (needs go and Apple's command line tools):  bash mac.sh VERSION
set -euo pipefail
cd "$(dirname "$0")/.."
[ "$(uname -s)" = Darwin ] || { echo "The Mac packages can only be built on macOS."; exit 1; }
V="${1:-0.0.0}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
disk="$work/disk"
app="$disk/AccountFence.app"
mkdir -p dist "$app/Contents/MacOS" "$app/Contents/Resources"
for arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$V" -o "$work/go-$arch" .
  # The page needs the WebKit of 13.1, and Go supports nothing older than 13. Same number in Info.plist.
  swiftc -O -target "${arch/amd64/x86_64}-apple-macos13.1" -o "$work/swift-$arch" packaging/AccountFenceApp.swift
done
lipo -create -output "$app/Contents/MacOS/accountfence" "$work/go-amd64" "$work/go-arm64"
# The names differ by more than letter case, which the Mac disk ignores.
lipo -create -output "$app/Contents/MacOS/AccountFenceApp" "$work/swift-amd64" "$work/swift-arm64"
ln -s accountfence "$app/Contents/MacOS/accountfence-vscode"
sed "s/VERSION/$V/" packaging/Info.plist > "$app/Contents/Info.plist"
cp packaging/icon.icns "$app/Contents/Resources/icon.icns"
cp ../LICENSE "$app/Contents/Resources/LICENSE.txt"
cp font/OFL.txt "$app/Contents/Resources/OFL.txt"
# A signature without a certificate: Apple silicon refuses programs with none at all. It does not
# spare the user the warning at the first start, which only Apple's paid notarization removes.
codesign --force --sign - "$app/Contents/MacOS/accountfence"
codesign --force --sign - "$app"
codesign --verify --strict "$app"

m="$work/accountfence-$V-mac"
mkdir "$m"
ditto "$app" "$m/AccountFence.app"
cp packaging/install-mac.sh ../README.md ../README.it.md ../LICENSE "$m/"
COPYFILE_DISABLE=1 tar -C "$work" -czf "dist/$(basename "$m").tar.gz" "$(basename "$m")"

ln -s /Applications "$disk/Applications"
cp packaging/first-start.txt "$disk/First start - Primo avvio.txt"
hdiutil create -quiet -ov -volname "AccountFence $V" -srcfolder "$disk" -fs HFS+ -format UDZO "dist/AccountFence-$V.dmg"
ls -lh dist
