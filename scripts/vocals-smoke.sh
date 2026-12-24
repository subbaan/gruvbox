#!/usr/bin/env bash
# Drops made-up vocals into a Jam in the real app, by hand and with Auto on,
# while it records a set. The set's track list must name them.
# Sound goes to a private PulseAudio server with a null sink, so nothing is
# heard. Run it under Xvfb, like the other smoke scripts.
set -euo pipefail
project_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
out="$project_root/artifacts"
data="$(mktemp -d /tmp/gruvbox-vocals-smoke.XXXXXX)"
mkdir -p "$out" "$data/home" "$data/run"
echo '{}' > "$data/jam.json" # not the settings of a new user, which have every Auto on
chmod 700 "$data/run"
export HOME="$data/home" XDG_RUNTIME_DIR="$data/run" XDG_CONFIG_HOME="$data/config" XDG_CACHE_HOME="$data/cache"
export PULSE_SERVER="unix:$data/run/pulse.sock"
unset WAYLAND_DISPLAY DBUS_SESSION_BUS_ADDRESS
printf 'pcm.!default { type pulse }\nctl.!default { type pulse }\n' > "$HOME/.asoundrc"
pulseaudio -n --daemonize=no --use-pid-file=no --exit-idle-time=-1 \
    -L "module-null-sink sink_name=smoke rate=44100" \
    -L "module-native-protocol-unix auth-anonymous=1 socket=$data/run/pulse.sock" > "$out/vocals-smoke-pulse.log" 2>&1 &
pulse_pid=$!
gui_pid=""
cleanup() {
    [[ -z "$gui_pid" ]] || kill "$gui_pid" 2>/dev/null || true
    kill "$pulse_pid" 2>/dev/null || true
    wait 2>/dev/null || true
}
trap cleanup EXIT
fail() { echo "vocals smoke: $1" >&2; exit 1; }
for _ in {1..50}; do [[ -S "$data/run/pulse.sock" ]] && break; sleep .1; done

python3 - "$HOME/Music/gruvbox/samples/vox" <<'PY'
import array, math, os, sys, wave
for n, line in enumerate(["deadpan/one", "deadpan/two-words", "deadpan/three", "long/slow", "long/calm"]):
    folder, line = line.split("/")
    os.makedirs(f"{sys.argv[1]}/{folder}", exist_ok=True)
    with wave.open(f"{sys.argv[1]}/{folder}/vox_test_{line}_man_a_{n}.wav", "w") as w:
        w.setnchannels(1); w.setsampwidth(2); w.setframerate(44100)
        w.writeframes(array.array("h", (int(9000 * math.sin(i / 40) * math.sin(i / 900)) for i in range(30000))).tobytes())
PY

"$project_root/gruvbox" --theme-dir "$data/themes" > "$out/vocals-smoke.log" 2>&1 &
gui_pid=$!
window=""
for _ in {1..100}; do
    window="$(xdotool search --name '^Gruvbox 3' 2>/dev/null | head -1 || true)"
    [[ -n "$window" ]] && break
    kill -0 "$gui_pid" 2>/dev/null || { cat "$out/vocals-smoke.log"; fail "the app did not start"; }
    sleep .2
done
[[ -n "$window" ]] || fail "no window"
sleep 1.5
click() { xdotool mousemove --window "$window" "$1" "$2" click 1; sleep .4; }
xdotool windowfocus "$window"
xdotool windowsize "$window" 1320 1000
sleep .5
click 1254 35  # the menu
click 1163 330 # Record set…
xdotool key ctrl+a
xdotool type vocals
xdotool key Return
sleep .5
click 282 125 # Perform
xdotool key space
sleep 1
list="$HOME/Music/gruvbox/sets/vocals - track list.txt"
said() { grep -c 'Vocal · ' "$list" 2>/dev/null || true; }
# The row is 38 lower when there are two rows of mute pads. What is there
# otherwise does nothing.
row() { click "$1" 814; click "$1" 852; }
# Drop one waits for the next bar, and on a busy machine for the line to be made.
drop() {
    local before since=$SECONDS
    before="$(said)"
    row 970
    until [[ "$(said)" -gt "$before" ]]; do
        ((SECONDS - since < 20)) || fail "$1 was not heard"
        sleep .2
    done
    echo "$1: heard within $((SECONDS - since + 1)) s"
}
drop "the first"
import -window "$window" "$out/vocals-drop.png"
row 741 # Auto
xdotool key j
sleep 1
import -window "$window" "$out/vocals-auto.png"
drop "the second"
click 700 852 # Folders…, a row further down
click 700 890
sleep 1
import -window "$window" "$out/vocals-folders.png"
click 941 184 # deadpan, the first of the two
sleep .5
import -window "$window" "$out/vocals-unticked.png"
click 1292 87 # close the panel
sleep 1.5
before="$(said)"
for n in 1 2 3; do drop "long $n"; done
grep 'Vocal · ' "$list" | tail -n +$((before + 1)) | grep -qv 'slow\|calm' && fail "a line came from a folder that was switched off"
kill -TERM "$gui_pid"
wait "$gui_pid" 2>/dev/null || true
gui_pid=""
grep 'Vocal · ' "$list"
echo "vocals smoke: ok"
