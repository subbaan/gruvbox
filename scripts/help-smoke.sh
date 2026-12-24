#!/usr/bin/env bash
# Presses F1 in the real app: at first, again to close, in Perform, in the BPM
# field and after a slider was clicked. Then Space, after a slider, a tick box, a
# menu and the BPM field. Fyne gives the keyboard to whatever was clicked, which
# the test driver does not do.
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
click 368 28 # BPM
f1; expect open "F1 in the BPM field"
f1; expect closed "and again"
click 525 28 # the Swing slider, which keeps the keyboard
f1; expect open "F1 after a slider"
f1; expect closed "and again"
click 1292 35 # ? in the top bar
expect open "the ? button"
f1; expect closed "and again"
# The Play button has the accent colour while it plays.
playing() {
    import -window "$window" "$out/help-play.png"
    (( $(magick "$out/help-play.png" -crop "6x6+150+16" +repage -colorspace gray -format '%[fx:int(100*mean)]' info:) > 45 ))
}
# space WHAT: Space must play, and then stop.
space() {
    xdotool windowfocus "$window"; sleep .2
    xdotool key space; sleep .4
    if playing; then echo "Space after $1: ok"; else echo "Space after $1: does not play"; failed=1; fi
    xdotool key space; sleep .4
    ! playing || { echo "Space after $1: does not stop"; failed=1; }
}
space "nothing"
click 528 28; space "a slider"
click 1177 87; space "a tick box" # Lock step
click 282 125; click 190 216; xdotool key Down Return; sleep .4 # a menu in Perform
space "a menu in Perform"
click 35 125
click 368 28; xdotool key ctrl+a; xdotool type 131; xdotool key Return; sleep .3
space "Enter in the BPM field"
# Live mix: lit and playing, then paused, then ended.
lit() { # X Y: whether the button there is filled with colour
    import -window "$window" "$out/help-live.png"
    (( $(magick "$out/help-live.png" -crop "4x4+$1+$2" +repage -colorspace gray -format '%[fx:int(100*mean)]' info:) > 45 ))
}
check() { # WHAT WANTED-PLAYING WANTED-LIT
    local p=no l=no
    if playing; then p=yes; fi
    if lit 196 16; then l=yes; fi
    if [[ "$p$l" == "$2$3" ]]; then echo "$1: ok"; else echo "$1: playing $p, lit $l"; failed=1; fi
}
click 237 35; xdotool mousemove --window "$window" 600 700; sleep .4
check "Live mix" yes yes
cp "$out/help-live.png" "$out/live-mix.png"
xdotool key space; sleep .4; check "Space pauses it" no yes
xdotool key space; sleep .4; check "and goes on" yes yes
xdotool key j; sleep .4; check "J leaves the groove playing" yes no
xdotool key ctrl+j; sleep .4; check "Ctrl+J" yes yes
xdotool key ctrl+j; sleep .4; check "and ends it" no no
[[ -z "$failed" ]] || exit 1
echo "help smoke test passed"
