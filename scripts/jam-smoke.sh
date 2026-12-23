#!/usr/bin/env bash
# Leaves the real app jamming with both Auto buttons on and checks that the
# faders move, that a drag takes one over, that Mix now brings in a new groove
# which can be kept, and that the settings are saved.
# Sound goes to a private PulseAudio server with a null sink, so nothing is
# heard. Run it under Xvfb, like the other smoke scripts.
set -euo pipefail
project_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
out="$project_root/artifacts"
data="$(mktemp -d /tmp/gruvbox-jam-smoke.XXXXXX)"
mkdir -p "$out" "$data/home" "$data/run"
chmod 700 "$data/run"
export HOME="$data/home" XDG_RUNTIME_DIR="$data/run" XDG_CONFIG_HOME="$data/config" XDG_CACHE_HOME="$data/cache"
export PULSE_SERVER="unix:$data/run/pulse.sock"
unset WAYLAND_DISPLAY DBUS_SESSION_BUS_ADDRESS
printf 'pcm.!default { type pulse }\nctl.!default { type pulse }\n' > "$HOME/.asoundrc"
pulseaudio -n --daemonize=no --use-pid-file=no --exit-idle-time=-1 \
    -L "module-null-sink sink_name=smoke rate=44100" \
    -L "module-native-protocol-unix auth-anonymous=1 socket=$data/run/pulse.sock" > "$out/jam-smoke-pulse.log" 2>&1 &
pulse_pid=$!
gui_pid=""
cleanup() {
    [[ -z "$gui_pid" ]] || kill "$gui_pid" 2>/dev/null || true
    kill "$pulse_pid" 2>/dev/null || true
    wait 2>/dev/null || true
}
trap cleanup EXIT
for _ in {1..50}; do [[ -S "$data/run/pulse.sock" ]] && break; sleep .1; done
"$project_root/gruvbox" --theme-dir "$data/themes" > "$out/jam-smoke.log" 2>&1 &
gui_pid=$!
window=""
for _ in {1..100}; do
    window="$(xdotool search --name '^Gruvbox 3' 2>/dev/null | head -1 || true)"
    [[ -n "$window" ]] && break
    kill -0 "$gui_pid" 2>/dev/null || { cat "$out/jam-smoke.log"; exit 1; }
    sleep .2
done
[[ -n "$window" ]]
sleep 1.5
shot() { import -window "$window" "$out/jam-$1.png"; }
click() { xdotool mousemove --window "$window" "$1" "$2" click 1; sleep .25; }
# region NAME X Y W H: a checksum of part of a shot.
region() { magick "$out/jam-$1.png" -crop "$4x$5+$2+$3" +repage rgba:- | cksum; }
fail() { echo "jam smoke: $1" >&2; exit 1; }
xdotool windowfocus "$window"
xdotool windowsize "$window" 1320 960 # room for the whole Perform tab
sleep .5
xdotool key space
click 282 125
shot start
# A groove with more than six tracks has a second row of mute pads, which
# moves the faders down: their Auto button is where one of these clicks lands.
click 125 216
row=0
for offset in 0 38 76; do
    click 135 $((465 + offset))
    if grep -q '"auto_macros": true' "$data/jam.json"; then row=$offset; break; fi
done
grep -q '"auto_macros": true' "$data/jam.json" || fail "the Auto button did not switch on"
top=$((528 + row)) bottom=$((604 + row)) handle=$((541 + row))
click 39 $((418 + row)) # Auto under Hold FX
grep -q '"auto_touches": true' "$data/jam.json" || fail "the DJ touches did not switch on"
xdotool key j
sleep 1
# The faders' two rows; the first sets off within a bar or two.
moved=""
for _ in {1..20}; do
    sleep 1
    shot moving
    [[ "$(region start 18 $top 1284 26)$(region start 18 $bottom 1284 26)" == "$(region moving 18 $top 1284 26)$(region moving 18 $bottom 1284 26)" ]] || { moved=1; break; }
done
[[ -n "$moved" ]] || fail "no fader moved in 20 seconds"
sleep 8
shot later
# Take Brightness over; the handle returns to the centre when let go.
xdotool mousemove --window "$window" 177 "$handle" mousedown 1
for x in 190 205 220 235; do xdotool mousemove --window "$window" "$x" "$handle"; sleep .05; done
shot dragging
xdotool mouseup 1
sleep .5
shot dragged
[[ "$(region dragging 18 $top 324 26)" != "$(region dragged 18 $top 324 26)" ]] || fail "the fader did not return after a drag"
for setting in auto_macros auto_conductor; do
    grep -q "\"$setting\": true" "$data/jam.json" || fail "$setting was not saved"
done
# Drop a part, ask for the theme back twice (the synths and the drums), then
# choose how often.
xdotool key d
sleep 3
shot dropped
click 290 $((738 + row))
shot returning
sleep 3
click 290 $((738 + row))
sleep 3
shot returned
click 135 $((738 + row))
shot choices
xdotool key Down Down Return
sleep .5
shot chosen
grep -q '"theme_every_changes": ' "$data/jam.json" || fail "the theme setting was not saved"
# Keep is always there, in one place. A second click must not take it back.
favourites="$data/favourite-grooves.json"
kept() { python3 -c 'import json, sys; print(open(sys.argv[1]).read().count("\"saved\""))' "$favourites" 2>/dev/null || echo 0; }
click 257 86
click 257 86
[[ "$(kept)" == 1 ]] || fail "Keep did not keep the groove"
# Mix from both sources (the last of four), then mix now. It starts within
# four bars and takes sixteen. From the change of bass, in the middle, Keep is
# for the new groove; until then, another click does nothing.
click 95 $((776 + row))
xdotool key Down Down Down Down Return
sleep .5
shot mix-chosen
grep -q '"mix_from": "both"' "$data/jam.json" || fail "the mix setting was not saved"
click 383 $((776 + row))
for _ in {1..40}; do
    sleep 1
    shot mixing
    click 257 86
    [[ "$(kept)" == 2 ]] && break
done
[[ "$(kept)" == 2 ]] || fail "the new groove was not kept within 40 seconds"
sleep 4
shot mix-late
sleep 22
shot mixed
xdotool key space
sleep .5
kill -0 "$gui_pid" 2>/dev/null || fail "the app stopped"
echo "jam smoke: ok"
