#!/usr/bin/env bash
# Runs the release binary in clean containers of other distributions, all at
# once: scripts/release-test.sh [image...]. Each gets only what a desktop with
# GTK 3 and Mesa has, then the app must open its window under Xvfb, with sound
# going to ALSA's null device, and still be running some seconds later.
# Screenshots and logs go to artifacts/release/. BIN=<file> tests another binary.
set -uo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
bin="$(realpath "${BIN:-$root/dist/gruvbox-linux-x86_64}")"
out="$root/artifacts/release"
mkdir -p "$out"
(( $# )) || set -- debian:10 ubuntu:22.04 almalinux:9
declare -A jobs
for image in "$@"; do
    log="$out/${image//[:\/]/-}"
    podman run --rm -i -v "$bin:/gruvbox:ro" "docker.io/library/$image" bash > "$log.xwd" 2> "$log.log" <<'TEST' &
set -euo pipefail
exec 3>&1 >&2 # the screenshot is all that goes to stdout
. /etc/os-release
if command -v apt-get > /dev/null; then
    # Debian 10 has moved to the archive.
    [[ "$ID$VERSION_ID" != debian10 ]] || echo 'deb http://archive.debian.org/debian buster main' > /etc/apt/sources.list
    export DEBIAN_FRONTEND=noninteractive
    apt-get -qq update
    apt-get -qq install --no-install-recommends libgtk-3-0 libgl1 libgl1-mesa-dri libasound2 xvfb x11-utils > /dev/null
else
    dnf -y -q install gtk3 mesa-libGL mesa-dri-drivers alsa-lib xorg-x11-server-Xvfb xorg-x11-utils > /dev/null
fi
fail() { echo "FAILED: $1"; cat /tmp/app.log 2> /dev/null; exit 1; }
echo "$PRETTY_NAME, $(ldd --version | sed -n '1s/.* /glibc /p')"
if ldd /gruvbox 2>&1 | grep 'not found'; then fail "libraries missing"; fi
/gruvbox --version
export HOME=/tmp/home DISPLAY=:9
mkdir -p "$HOME" /tmp/screen
echo 'pcm.!default { type null }' > "$HOME/.asoundrc"
Xvfb :9 -screen 0 1400x860x24 -fbdir /tmp/screen > /dev/null 2>&1 &
sleep 2
/gruvbox > /tmp/app.log 2>&1 &
app=$!
for _ in {1..60}; do
    kill -0 $app 2> /dev/null || fail "the app stopped"
    xwininfo -root -tree | grep -q '"Gruvbox 3' && break
    sleep .5
done
xwininfo -root -tree | grep '"Gruvbox 3' || fail "no window"
sleep 6
kill -0 $app || fail "the app stopped after opening"
cat /tmp/app.log
cat /tmp/screen/Xvfb_screen0 >&3
echo PASSED
TEST
    jobs[$image]=$!
done
status=0
for image in "$@"; do
    wait "${jobs[$image]}" || status=1
    log="$out/${image//[:\/]/-}"
    echo "== $image"
    grep -E 'glibc|not found|Gruvbox v|FAILED|PASSED' "$log.log" || { echo "FAILED, see $log.log"; status=1; }
    ! command -v magick > /dev/null || [[ ! -s "$log.xwd" ]] || magick "xwd:$log.xwd" "$log.png"
done
exit $status
