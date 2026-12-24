#!/usr/bin/env bash
# Plays the real app's Sampler tab with real key and mouse events: grab a bar,
# hold pads and gestures, record, slice, edit and undo. Sound goes to a private
# PulseAudio server with a null sink, so nothing is heard and the user's own
# audio server is never used. Run it under Xvfb, like the other smoke scripts.
set -euo pipefail
project_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
out="$project_root/artifacts"
data="$(mktemp -d /tmp/gruvbox-sampler-smoke.XXXXXX)"
mkdir -p "$out" "$data/home" "$data/run"
chmod 700 "$data/run"
export HOME="$data/home" XDG_RUNTIME_DIR="$data/run" XDG_CONFIG_HOME="$data/config" XDG_CACHE_HOME="$data/cache"
export PULSE_SERVER="unix:$data/run/pulse.sock"
unset WAYLAND_DISPLAY DBUS_SESSION_BUS_ADDRESS
printf 'pcm.!default { type pulse }\nctl.!default { type pulse }\n' > "$HOME/.asoundrc"
pulseaudio -n --daemonize=no --use-pid-file=no --exit-idle-time=-1 \
    -L "module-null-sink sink_name=smoke rate=44100" \
    -L "module-native-protocol-unix auth-anonymous=1 socket=$data/run/pulse.sock" > "$out/sampler-smoke-pulse.log" 2>&1 &
pulse_pid=$!
gui_pid=""
cleanup() {
    [[ -z "$gui_pid" ]] || kill "$gui_pid" 2>/dev/null || true
    kill "$pulse_pid" 2>/dev/null || true
    wait 2>/dev/null || true
}
trap cleanup EXIT
for _ in {1..50}; do [[ -S "$data/run/pulse.sock" ]] && break; sleep .1; done
"$project_root/gruvbox" --theme-dir "$data/themes" > "$out/sampler-smoke.log" 2>&1 &
gui_pid=$!
window=""
for _ in {1..100}; do
    window="$(xdotool search --name '^Gruvbox 3' 2>/dev/null | head -1 || true)"
    [[ -n "$window" ]] && break
    kill -0 "$gui_pid" 2>/dev/null || { cat "$out/sampler-smoke.log"; exit 1; }
    sleep .2
done
[[ -n "$window" ]]
sleep 1.5
shot() { import -window "$window" "$out/sampler-$1.png"; }
click() { xdotool mousemove --window "$window" "$1" "$2" click 1; sleep .25; }
pixel() { magick "$out/sampler-$1.png" -format "%[hex:u.p{$2,$3}]" info: | cut -c1-6; }
same() { [[ "$(pixel "$1" "$3" "$4")" == "$(pixel "$2" "$3" "$4")" ]]; }
fail() { echo "sampler smoke: $1" >&2; exit 1; }
xdotool windowfocus "$window"

# Play two bars, grab them, and open the Sampler tab.
xdotool key space
sleep 5
xdotool key ctrl+shift+g
sleep 1
click 354 125
shot grabbed
# A held key keeps its pad lit through keyboard repeat; letting go releases it.
xdotool keydown q
sleep .9
shot pad-held
xdotool keyup q
sleep .3
shot pad-released
same pad-held pad-released 40 590 && fail "Q did not light pad 1"
same grabbed pad-released 40 590 || fail "pad 1 stayed lit"
xdotool mousemove --window "$window" 400 604 mousedown 1
sleep .3
shot mouse-held
xdotool mouseup 1
sleep .3
shot mouse-released
same mouse-held mouse-released 370 590 && fail "the mouse did not press pad 4"
xdotool keydown z
sleep .4
shot gesture
xdotool keyup z
sleep .3
same gesture mouse-released 110 690 && fail "Z did not hold Reverse"
# Record a short take, then stop and undo it.
xdotool key l
for key in q w e r; do xdotool keydown "$key"; sleep .12; xdotool keyup "$key"; sleep .12; done
xdotool key l
shot recorded
# Scroll to zoom, drag Start, then slice into eight and crop.
xdotool mousemove --window "$window" 460 280
for _ in 1 2 3; do xdotool click 4; sleep .05; done
sleep .3
shot zoomed
click 648 363
xdotool mousemove --window "$window" 26 300 mousedown 1
sleep .1
for x in 60 120 180 246; do xdotool mousemove --window "$window" "$x" 300; sleep .05; done
xdotool mouseup 1
sleep .3
shot trimmed
click 334 439
click 111 401
shot cropped
xdotool key ctrl+z
xdotool key ctrl+z
sleep .3
shot undone
# Save the trimmed part: shorter than the two-bar grab, and it can be loaded.
click 498 169
sleep .5
shot save-dialog
xdotool key ctrl+a
xdotool type --delay 5 -- "$data/trimmed.wav"
xdotool key Return
for _ in {1..50}; do [[ -s "$data/trimmed.wav" ]] && break; sleep .1; done
sleep .3
shot saved
python3 - "$data/trimmed.wav" <<'SAVED' || fail "Save WAV did not write the trimmed part"
import sys, wave
with wave.open(sys.argv[1], 'rb') as wav:
    seconds = wav.getnframes() / wav.getframerate()
    assert wav.getnchannels() == 2 and 1 < seconds < 3.5, seconds
    assert any(wav.readframes(wav.getnframes()))
SAVED
# The latency choice applies to the running device.
click 718 560
sleep .3
shot latency-menu
click 718 661
for choice in 625 589 661; do click 718 560; click 718 "$choice"; done
sleep 1
kill -0 "$gui_pid" 2>/dev/null || { cat "$out/sampler-smoke.log"; fail "the app stopped"; }
shot latency
# Pads and sound carry on at the new latency.
xdotool keydown a
sleep .4
shot low-latency-pad
xdotool keyup a
same latency low-latency-pad 40 640 && fail "pads stopped after changing latency"
# A slider that was clicked has the keyboard; pads must still go down and up.
click 440 28
xdotool keydown a
sleep .4
shot slider-pad-held
xdotool keyup a
sleep .3
shot slider-pad-released
same slider-pad-held slider-pad-released 40 640 && fail "a pad did not go down, or stayed down, after a click on a slider"
heard="$(timeout 1 parec --device=smoke.monitor --format=s16le --rate=44100 --channels=2 2>/dev/null | od -An -v -td2 -w4 | awk '{v=$1<0?-$1:$1; if (v>m) m=v} END {print m+0}' || true)"
(( heard > 500 )) || fail "no sound reached the audio server (peak $heard)"
# A file named as a vocal is ticked by itself. Sliced into the pattern, it
# sings for four bars and then rests.
cp "$data/trimmed.wav" "$data/vox_somename.wav"
same saved undone 32 515 || fail "Vocal was ticked before a vocal was loaded"
click 166 169
sleep .5
xdotool key ctrl+a
xdotool type --delay 5 -- "$data/vox_somename.wav"
xdotool key Return
sleep 1.5
shot vocal
same saved vocal 26 509 && same saved vocal 32 515 && fail "vox_somename.wav was not tagged as a vocal"
click 308 439
click 668 439
sleep 1
shot vocal-sings
sleep 9
shot vocal-rests
xdotool key space
sleep .3
kill -0 "$gui_pid" 2>/dev/null || fail "the app stopped"
echo "Grab, pads, mouse, gestures, recording, zoom, trim, slices, crop, undo, Save WAV, a vocal and latency ran in the real app."
