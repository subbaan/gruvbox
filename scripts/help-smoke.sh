#!/usr/bin/env bash
# Presses F1 in the real app: at first, again to close, in Perform, in the BPM
# field, and after a slider was clicked and an empty spot after it. Fyne gives
# the keyboard to whatever was clicked, which the test driver does not do.
# Silent (--no-audio). Run it under Xvfb, like the other smoke scripts.
set -euo pipefail
project_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
out="$project_root/artifacts"
data="$(mktemp -d /tmp/gruvbox-help-smoke.XXXXXX)"
mkdir -p "$out" "$data/home"
export HOME="$data/home" XDG_CONFIG_HOME="$data/config" XDG_CACHE_HOME="$data/cache"
unset WAYLAND_DISPLAY DBUS_SESSION_BUS_ADDRESS
"${GRUVBOX_BIN:-$project_root/gruvbox}" --no-audio --theme-dir "$data/themes" > "$out/help-smoke.log" 2>&1 &
gui_pid=$!
trap 'kill "$gui_pid" 2>/dev/null || true; wait 2>/dev/null || true' EXIT
window=""
for _ in {1..100}; do
    window="$(xdotool search --name '^Gruvbox 3' 2>/dev/null | head -1 || true)"
    [[ -n "$window" ]] && break
    kill -0 "$gui_pid" 2>/dev/null || { cat "$out/help-smoke.log"; exit 1; }
    sleep .2
done
[[ -n "$window" ]]
sleep 1.5
failed=""
help_window() { xdotool search --onlyvisible --name '^Help$' 2>/dev/null | head -1 || true; }
click() { xdotool mousemove --window "$window" "$1" "$2" click 1; sleep .4; }
# expect open|closed WHAT
expect() {
    local now=closed
    for _ in {1..15}; do
        now=closed; [[ -n "$(help_window)" ]] && now=open
        [[ "$now" == "$1" ]] && break
        sleep .1
    done
    if [[ "$now" == "$1" ]]; then echo "$2: ok"; else echo "$2: help is $now"; failed=1; fi
}
f1() { xdotool windowfocus "$window"; sleep .2; xdotool key F1; }
f1; expect open "F1 at the start"
sleep .5
import -window "$(help_window)" "$out/help-start.png"
xdotool windowfocus "$(help_window)"; sleep .2
xdotool type grab; sleep .4
import -window "$(help_window)" "$out/help-search.png"
xdotool key Escape; sleep .2; expect open "Escape clears the search"
xdotool key F1; expect closed "F1 in the help window"
xdotool windowfocus "$window"; sleep .2
click 282 125 # Perform
f1; expect open "F1 in Perform"
sleep .5
import -window "$(help_window)" "$out/help-perform.png"
f1; expect closed "F1 in the main window again"
click 35 125 # Steps
click 295 28 # BPM
f1; expect open "F1 in the BPM field"
f1; expect closed "and again"
click 440 28 # the Swing slider, which keeps the keyboard
click 1100 754 # the status line
f1; expect open "F1 after a slider and an empty spot"
f1; expect closed "and again"
click 1292 35 # ? in the top bar
expect open "the ? button"
[[ -z "$failed" ]] || exit 1
echo "help smoke test passed"
