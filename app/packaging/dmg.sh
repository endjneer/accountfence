#!/bin/bash
# Builds app/dist/AccountFence-VERSION.dmg: the app for both kinds of Mac, to drag into Applications.
# Runs only on macOS (needs go and Apple's command line tools):  bash dmg.sh VERSION
set -euo pipefail
cd "$(dirname "$0")/.."
[ "$(uname -s)" = Darwin ] || { echo "The .dmg can only be built on macOS."; exit 1; }
V="${1:-0.0.0}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
disk="$work/disk"
app="$disk/AccountFence.app"
mkdir -p dist "$app/Contents/MacOS" "$app/Contents/Resources"
for arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$V" -o "$work/$arch" .
done
lipo -create -output "$app/Contents/MacOS/accountfence" "$work/amd64" "$work/arm64"
ln -s accountfence "$app/Contents/MacOS/accountfence-vscode"
sed "s/VERSION/$V/" packaging/Info.plist > "$app/Contents/Info.plist"
cp packaging/icon.icns "$app/Contents/Resources/icon.icns"
cp ../LICENSE "$app/Contents/Resources/LICENSE.txt"
cp font/OFL.txt "$app/Contents/Resources/OFL.txt"
# A signature without a certificate: Apple silicon refuses programs with none at all. It does not
# spare the user the warning at the first start, which only Apple's paid notarization removes.
codesign --force --sign - "$app"
codesign --verify --strict "$app"
ln -s /Applications "$disk/Applications"
cp packaging/first-start.txt "$disk/First start - Primo avvio.txt"
hdiutil create -quiet -ov -volname "AccountFence $V" -srcfolder "$disk" -fs HFS+ -format UDZO "dist/AccountFence-$V.dmg"
ls -lh "dist/AccountFence-$V.dmg"
