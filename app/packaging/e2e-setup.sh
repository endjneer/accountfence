#!/bin/bash
# Installs, updates and removes the Windows Setup as users do, with the programs open: run by GitHub Actions.
# It uses the home folder: do not run it on your own computer.
set -uo pipefail
[ -n "${CI:-}" ] || { echo "Only for GitHub Actions."; exit 1; }
cd "$(dirname "$0")/.."
export PATH="$PATH:/c/Program Files (x86)/NSIS" CGO_ENABLED=0 ACCOUNTFENCE_LANG=en
export MSYS_NO_PATHCONV=1 # /S is an option, not a folder
w="$(cygpath -m "$RUNNER_TEMP")/setup"; I="$(cygpath -m "$LOCALAPPDATA")/Programs/AccountFence"; code="$APPDATA/Code/User/settings.json"; failed=0
is() { [ "$2" = "$3" ] && echo "✓ $1" || { echo "✗ $1: $2"; failed=1; }; }
for v in 1.0.0 2.0.0; do
  mkdir -p "$w/$v"
  go build -trimpath -ldflags "-s -w -X main.version=$v" -o "$w/$v/accountfence.exe" . || exit 1
  go build -trimpath -ldflags "-s -w -X main.version=$v -H windowsgui" -o "$w/$v/AccountFenceApp.exe" . || exit 1
  cp "$w/$v/accountfence.exe" "$w/$v/accountfence-vscode.exe"; cp font/OFL.txt "$w/$v/OFL.txt"; cp ../LICENSE "$w/$v/LICENSE.txt"
  makensis -V2 -INPUTCHARSET UTF8 "-DVERSION=$v" "-DSRC=$w/$v" "-DOUT=$w/Setup-$v.exe" packaging/windows.nsi || exit 1
done
installed() { # the version found, if the three programs are all of that version
  local v; v="$("$I/accountfence.exe" version | tr -d '\r')"
  for f in accountfence AccountFenceApp accountfence-vscode; do cmp -s "$I/$f.exe" "$w/$v/$f.exe" || v="$v, but $f.exe is another"; done; echo "$v"
}
open_all() { "$I/accountfence.exe" window --no-browser >/dev/null 2>&1 & "$I/AccountFenceApp.exe" window --no-browser >/dev/null 2>&1 & sleep 4; }
close_all() { taskkill /F /IM accountfence.exe >/dev/null 2>&1; taskkill /F /IM AccountFenceApp.exe >/dev/null 2>&1; sleep 2; }
uninstall() { "$I/uninstall.exe" /S "_?=$(cygpath -w "$I")"; } # without the last one it goes on by itself, and nobody knows how it ended

"$w/Setup-1.0.0.exe" /S; is "install" "$? $(installed)" "0 1.0.0"
mkdir -p "$(dirname "$code")"; echo '{"a": 1}' > "$code"
"$I/accountfence.exe" vscode connect >/dev/null; is "VS Code connected" "$(grep -c accountfence-vscode "$code")" 1
open_all
"$w/Setup-2.0.0.exe" /S; is "update with the programs open" "$? $(installed)" "0 2.0.0"
close_all
for f in accountfence AccountFenceApp accountfence-vscode; do # only one is open: nothing is removed
  case $f in # the last one lives as long as a session of VS Code: here it is enough to hold its file
    *-vscode) powershell -NoProfile -Command "\$f = [IO.File]::Open('$I/$f.exe', 'Open', 'Read', 'Read'); Start-Sleep 30" & ;;
    *) "$I/$f.exe" window --no-browser >/dev/null 2>&1 & ;;
  esac
  pid=$!
  for _ in $(seq 60); do (: >> "$I/$f.exe") 2>/dev/null || break; sleep .5; done # until nobody else can write in it
  uninstall; is "nothing is removed with $f open" "$? $(installed) $(grep -c accountfence-vscode "$code")" "2 2.0.0 1"
  close_all; kill "$pid" 2>/dev/null; wait "$pid" 2>/dev/null
done
uninstall; is "uninstall" "$? $(ls "$I" | tr '\n' ' ')$(tr -d ' \r\n' < "$code")" '0 uninstall.exe {"a":1}'
exit $failed
