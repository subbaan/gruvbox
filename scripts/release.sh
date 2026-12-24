#!/usr/bin/env bash
# Builds the portable Linux release into dist/ and links it into the project
# root. Needs podman. The build runs in an AlmaLinux 8 container, so the
# binary needs no newer glibc than 2.28; the script fails if it does.
# Publishes nothing. Test the result with scripts/release-test.sh.
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
name=gruvbox-linux-x86_64
image=localhost/gruvbox-build
oldest=2.28

mkdir -p "$root/dist"
podman build -q -t "$image" -f "$root/scripts/release.Containerfile" "$root/scripts"
# The source is read-only; only dist/ and a cache volume are written.
podman run --rm -i -v "$root:/src:ro" -v "$root/dist:/out" -v gruvbox-build-cache:/cache \
    -e NAME="$name" "$image" bash -euo pipefail <<'BUILD'
go build -trimpath -buildvcs=false -ldflags '-s -w' -o "/out/$NAME" .
{
    echo "Gruvbox is MIT licensed (see LICENSE). It contains the work of others,"
    echo "under the licences below."
    show() { printf '\n%s\n%s\n%s\n\n' "$(printf '=%.0s' {1..78})" "$1" "$(printf '=%.0s' {1..78})"; cat "$2"; }
    show "Go standard library and runtime" /usr/local/go/LICENSE
    show "Colour themes: github.com/tinted-theming/schemes" <(sed -n '/^#/s/^# \{0,1\}//p' theme/collection/schemes.txt)
    go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' . | sort -u |
    while read -r module version dir; do
        files="$(cd "$dir" && find . \( -iname 'LICEN[SC]E*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) -type f \
            -not -path '*/testdata/*' -not -path '*/cmd/*' | sort)"
        [[ -n "$files" ]] || { echo "no licence found for $module" >&2; exit 1; }
        while read -r file; do show "$module $version: ${file#./}" "$dir/$file"; done <<< "$files"
    done
} > /out/THIRD_PARTY_LICENSES.txt
BUILD
cp "$root/LICENSE" "$root/dist/LICENSE"

cd "$root/dist"
needs="$(objdump -T "$name" | grep -oE 'GLIBC_[0-9.]+' | sort -Vu | tail -1)"
[[ "$(printf '%s\n' "GLIBC_$oldest" "$needs" | sort -V | tail -1)" == "GLIBC_$oldest" ]] ||
    { echo "the binary needs $needs, newer than $oldest" >&2; exit 1; }
if strings -a "$name" THIRD_PARTY_LICENSES.txt | grep -E "/home/|$(id -un)"; then
    echo "the release holds local paths or the user name (above)" >&2
    exit 1
fi
sha256sum "$name" > "$name.sha256"
ln -sfn "dist/$name" "$root/$name"
echo "$name $(cat "$root/VERSION"): $(du -h "$name" | cut -f1), needs $needs"
