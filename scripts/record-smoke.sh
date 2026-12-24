#!/usr/bin/env bash
# Records a set with the real app and ends the app while it records: first
# politely, then with kill -9. Both WAVs must be playable and hold sound.
# Sound goes to a private PulseAudio server with a null sink, so nothing is
# heard. Run it under Xvfb, like the other smoke scripts.
set -euo pipefail
project_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
out="$project_root/artifacts"
data="$(mktemp -d /tmp/gruvbox-record-smoke.XXXXXX)"
mkdir -p "$out" "$data/home" "$data/run"
echo '{}' > "$data/jam.json" # not the settings of a new user, which have every Auto on
chmod 700 "$data/run"
export HOME="$data/home" XDG_RUNTIME_DIR="$data/run" XDG_CONFIG_HOME="$data/config" XDG_CACHE_HOME="$data/cache"
export PULSE_SERVER="unix:$data/run/pulse.sock"
unset WAYLAND_DISPLAY DBUS_SESSION_BUS_ADDRESS
printf 'pcm.!default { type pulse }\nctl.!default { type pulse }\n' > "$HOME/.asoundrc"
pulseaudio -n --daemonize=no --use-pid-file=no --exit-idle-time=-1 \
    -L "module-null-sink sink_name=smoke rate=44100" \
    -L "module-native-protocol-unix auth-anonymous=1 socket=$data/run/pulse.sock" > "$out/record-smoke-pulse.log" 2>&1 &
pulse_pid=$!
gui_pid=""
cleanup() {
    [[ -z "$gui_pid" ]] || kill "$gui_pid" 2>/dev/null || true
    kill "$pulse_pid" 2>/dev/null || true
    wait 2>/dev/null || true
}
trap cleanup EXIT
fail() { echo "record smoke: $1" >&2; exit 1; }
for _ in {1..50}; do [[ -S "$data/run/pulse.sock" ]] && break; sleep .1; done

# record NAME SIGNAL SECONDS: starts the app, records and ends it.
record() {
    "$project_root/gruvbox" --theme-dir "$data/themes" > "$out/record-smoke.log" 2>&1 &
    gui_pid=$!
    local window=""
    for _ in {1..100}; do
        window="$(xdotool search --name '^Gruvbox 3' 2>/dev/null | head -1 || true)"
        [[ -n "$window" ]] && break
        kill -0 "$gui_pid" 2>/dev/null || { cat "$out/record-smoke.log"; fail "the app did not start"; }
        sleep .2
    done
    [[ -n "$window" ]] || fail "no window"
    sleep 1.5
    click() { xdotool mousemove --window "$window" "$1" "$2" click 1; sleep .4; }
    xdotool windowfocus "$window"
    xdotool windowsize "$window" 1320 780
    sleep .5
    click 1254 35  # the menu
    click 1163 330 # Record set…
    import -window "$window" "$out/record-$1-dialog.png"
    xdotool key ctrl+a
    xdotool type "$1"
    xdotool key Return
    sleep .5
    click 282 125 # Perform
    xdotool key space
    sleep "$3"
    import -window "$window" "$out/record-$1.png"
    kill "-$2" "$gui_pid"
    wait "$gui_pid" 2>/dev/null || true
    gui_pid=""
}

check() {
    python3 - "$data/home/Music/gruvbox/sets/$1.wav" "$2" "$3" <<'PY'
import array, struct, sys, wave
path, least, exact = sys.argv[1], float(sys.argv[2]), sys.argv[3] == "exact"
data = open(path, "rb").read()
size = struct.unpack("<I", data[40:44])[0]
assert not exact or size == len(data) - 44, "the header is out of date"
with wave.open(path) as w:
    assert (w.getnchannels(), w.getsampwidth(), w.getframerate()) == (2, 2, 44100)
    sound = array.array("h", w.readframes(w.getnframes()))
seconds = len(sound) / 2 / 44100
peak = max(map(abs, sound)) / 32768
assert seconds >= least, f"only {seconds:.1f} s"
assert peak > .1, "silence"
print(f"{path.rsplit('/', 1)[1]}: {seconds:.1f} s, peak {peak:.2f}")
PY
    grep -q '^    0:00  ' "$data/home/Music/gruvbox/sets/$1 - track list.txt" || fail "no track list for $1"
}
record polite TERM 6
check polite 5 exact
record killed KILL 12
check killed 6 behind
echo "record smoke: ok"
