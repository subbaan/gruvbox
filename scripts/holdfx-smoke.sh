#!/usr/bin/env bash
# Holds a Hold FX pad in the real app with the mouse and with its key: as the
# app starts, after using a menu and a fader (which take the keyboard), and
# with Groove history open beside it. The pad must light up and go out again.
# Sound goes to a private PulseAudio server with a null sink, so nothing is
# heard. Run it under Xvfb, like the other smoke scripts.
set -euo pipefail
project_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
out="$project_root/artifacts"
data="$(mktemp -d /tmp/gruvbox-holdfx-smoke.XXXXXX)"
mkdir -p "$out" "$data/home" "$data/run"
echo '{}' > "$data/jam.json" # not the settings of a new user, which have every Auto on
chmod 700 "$data/run"
export HOME="$data/home" XDG_RUNTIME_DIR="$data/run" XDG_CONFIG_HOME="$data/config" XDG_CACHE_HOME="$data/cache"
export PULSE_SERVER="unix:$data/run/pulse.sock"
unset WAYLAND_DISPLAY DBUS_SESSION_BUS_ADDRESS
printf 'pcm.!default { type pulse }\nctl.!default { type pulse }\n' > "$HOME/.asoundrc"
pulseaudio -n --daemonize=no --use-pid-file=no --exit-idle-time=-1 \
    -L "module-null-sink sink_name=smoke rate=44100" \
    -L "module-native-protocol-unix auth-anonymous=1 socket=$data/run/pulse.sock" > "$out/holdfx-smoke-pulse.log" 2>&1 &
pulse_pid=$!
gui_pid=""
cleanup() {
    [[ -z "$gui_pid" ]] || kill "$gui_pid" 2>/dev/null || true
    kill "$pulse_pid" 2>/dev/null || true
    wait 2>/dev/null || true
}
trap cleanup EXIT
for _ in {1..50}; do [[ -S "$data/run/pulse.sock" ]] && break; sleep .1; done
"${GRUVBOX_BIN:-$project_root/gruvbox}" --theme-dir "$data/themes" > "$out/holdfx-smoke.log" 2>&1 &
gui_pid=$!
window=""
for _ in {1..100}; do
    window="$(xdotool search --name '^Gruvbox 3' 2>/dev/null | head -1 || true)"
    [[ -n "$window" ]] && break
    kill -0 "$gui_pid" 2>/dev/null || { cat "$out/holdfx-smoke.log"; exit 1; }
    sleep .2
done
[[ -n "$window" ]]
sleep 1.5
click() { xdotool mousemove --window "$window" "$1" "$2" click 1; sleep .3; }
failed=""
# lit X Y: whether the pad there has the accent colour, which is far brighter.
lit() {
    import -window "$window" "$out/holdfx-$name.png"
    (( $(magick "$out/holdfx-$name.png" -crop "8x8+$1+$2" +repage -colorspace gray -format '%[fx:int(100*mean)]' info:) > 45 ))
}
# pad NAME X Y: holds Stutter by mouse and by key. X and Y are a bare corner.
pad() {
    name="$1"
    xdotool key --window "$window" q keyup q 2>/dev/null || true
    sleep .2
    lit "$2" "$3" && { echo "$1: lit before it was held"; failed=1; }
    xdotool keydown q; sleep .3
    if lit "$2" "$3"; then echo "$1, key: ok"; else echo "$1, key: nothing happened"; failed=1; fi
    xdotool keyup q; sleep .3
    lit "$2" "$3" && { echo "$1, key: stuck"; failed=1; }
    xdotool mousemove --window "$window" "$2" "$3" mousedown 1; sleep .3
    if lit "$2" "$3"; then echo "$1, mouse: ok"; else echo "$1, mouse: nothing happened"; failed=1; fi
    xdotool mouseup 1; sleep .3
    xdotool mousemove --window "$window" 700 140; sleep .2
    lit "$2" "$3" && { echo "$1, mouse: stuck"; failed=1; }
    return 0
}
xdotool windowfocus "$window"
xdotool windowsize "$window" 1320 1000
sleep .5
click 282 125 # Perform
xdotool key space
sleep .5
# The pads sit one row lower for every six tracks; find the first one's row.
import -window "$window" "$out/holdfx-start.png"
y=""
for try in 408 446 484; do
    xdotool mousemove --window "$window" 150 "$try" mousedown 1; sleep .3
    name="find"; lit 150 "$try" && y="$try"
    xdotool mouseup 1; sleep .2
    [[ -z "$y" ]] || break
done
[[ -n "$y" ]] || { echo "no pad answers the mouse"; exit 1; }
pad plain 150 "$y"
click 190 254 # the Conductor's pace menu
xdotool key Down Return; sleep .3
pad after-a-menu 150 "$y"
click 230 "$((y + 171))" # a macro fader
pad after-a-macro 150 "$y"
click 240 292 # a Conductor fader
pad after-a-conductor-fader 150 "$y"
xdotool key ctrl+h; sleep .8
pad history-open 150 "$y"
kill -0 "$gui_pid" 2>/dev/null || { echo "the app stopped"; exit 1; }
[[ -z "$failed" ]] || { echo "hold fx smoke: failed" >&2; exit 1; }
echo "hold fx smoke: ok"
