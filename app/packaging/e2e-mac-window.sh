#!/bin/bash
# Checks the Mac app installed in /Applications, after e2e.sh: the window loads the page, the menu bar
# icon lists the accounts, quitting stops the server. Leaves pictures of the screen in dist. Only for GitHub Actions.
set -uo pipefail
[ -n "${CI:-}" ] || { echo "Only for GitHub Actions."; exit 1; }
cd "$(dirname "$0")/.."
M=/Applications/AccountFence.app/Contents/MacOS
no() { echo "✗ $1"; ps ax | grep -i [a]ccountfence; screencapture -x dist/screen.png; exit 1; }
wait_for() { for _ in $(seq 1 40); do "$@" && return 0; sleep .5; done; return 1; }
serving() { pgrep -f "$M/accountfence window" >/dev/null; }
stopped() { ! serving; }
# The page keeps a connection open once its script has signed in to the server.
loaded() { lsof -nP -a -p "$(pgrep -f "$M/accountfence window" | head -1)" -iTCP -sTCP:ESTABLISHED 2>/dev/null | grep -q 127.0.0.1; }
"$M/accountfence" # without arguments it opens the app, not the browser
wait_for serving || no "the app does not start its server"
wait_for loaded || no "the window does not load the page"
echo "✓ the window loads the page"
sleep 6
pgrep -x AccountFenceApp >/dev/null || no "the app has stopped"
loaded || no "the page did not stay connected"
screencapture -x dist/screen.png
# The icon in the menu bar: its menu must list the accounts created by e2e.sh. The click returns
# only when the menu closes, so it runs in the background.
of='of (first process whose bundle identifier is "app.accountfence")'
ui() { osascript -e "tell application \"System Events\" to $1" 2>&1; }
echo "menu bars: $(ui "count menu bars $of")"
ui "click menu bar item 1 of menu bar 2 $of" > dist/click.txt &
sleep 3
screencapture -x dist/menu.png
items="$(ui "get name of menu items of menu 1 of menu bar item 1 of menu bar 2 $of")"
echo "menu: $items"; cat dist/click.txt
case "$items" in *Work*Home*"Open AccountFence"*"Quit AccountFence"*) echo "✓ the menu bar icon lists the accounts" ;; *) no "the menu bar icon does not list the accounts" ;; esac
# Choosing an account opens a terminal through this file.
ui "click menu item \"Home\" of menu 1 of menu bar item 1 of menu bar 2 $of" >/dev/null &
launched() { grep -qs "home" "$HOME"/.config/accountfence/launch/*.command; }
wait_for launched || no "choosing an account in the menu does not start Claude"
echo "✓ choosing an account in the menu starts Claude"
# The settings show "Open at login" only once the app has answered the page.
ui "click menu item \"Settings…\" of menu 1 of menu bar item \"AccountFence\" of menu bar 1 $of" >/dev/null
sleep 3
screencapture -x dist/settings.png
settings() { ui "get entire contents of window 1 $of" | grep -q "Open at login"; }
settings || settings || no "the settings do not offer to open at login"
echo "✓ the settings and the app talk to each other"
# With VS Code connected, each account also has "Open in VS Code".
mkdir -p "$HOME/Library/Application Support/Code/User"
"$M/accountfence" vscode connect || no "vscode connect"
sleep 2
ui "click menu bar item 1 of menu bar 2 $of" >/dev/null &
sleep 3
ui "click menu item \"Work\" of menu 1 of menu bar item 1 of menu bar 2 $of" >/dev/null &
sleep 2
screencapture -x dist/menu-vscode.png
items="$(ui "get name of menu items of menu 1 of menu item \"Work\" of menu 1 of menu bar item 1 of menu bar 2 $of")"
case "$items" in *"Open Claude"*"Open in VS Code"*) echo "✓ the menu offers VS Code: $items" ;; *) no "the menu does not offer VS Code: $items" ;; esac
ui "key code 53" >/dev/null; ui "key code 53" >/dev/null # Esc, for the submenu and the menu
osascript -e 'quit app "AccountFence"'
wait_for stopped || no "the server stays after quitting"
echo "✓ quitting stops the server"
