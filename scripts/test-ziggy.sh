#!/usr/bin/env bash
# Run from the repository after scripts/build-app.sh.
set -euo pipefail
cd "$(dirname "$0")/.."
zig=${ZIG:-zig}
[[ "$("$zig" version)" == 0.15.2 ]] || { echo "Use Zig 0.15.2." >&2; exit 1; }
"$zig" fmt --check ziggy/main.zig
"$zig" test ziggy/main.zig
scratch=$(mktemp -d)
trap 'rm -f "$scratch/gomar-ziggy" "$scratch/ziggy.test"; rmdir "$scratch"' EXIT
"$zig" build-exe ziggy/main.zig -O ReleaseSmall -femit-bin="$scratch/gomar-ziggy"
go -C app test -mod=readonly -c -o "$scratch/ziggy.test" .
GOMAR_ZIGGY_TEST=1 "$scratch/ziggy.test" -test.run '^TestZiggy' -test.v
mkdir -p bin
install -m 0644 ziggy/LICENSE bin/gomar-ziggy.LICENSE
install -m 0755 "$scratch/gomar-ziggy" bin/gomar-ziggy
