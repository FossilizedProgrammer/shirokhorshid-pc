#!/bin/sh
# Build single standalone binaries for Linux + Windows (amd64).
# Linux GUI deps (Gio): libwayland-dev libx11-dev libx11-xcb-dev
#   libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libffi-dev
#   libxcursor-dev libvulkan-dev gcc pkg-config
# Windows target is pure Go (CGO_ENABLED=0) and cross-compiles from Linux.
set -eu
cd "$(dirname "$0")/.."
if [ ! -f assets/bin/linux/psiphon-tunnel-core ] || [ ! -f assets/bin/linux/zeptun ] || \
   [ ! -f assets/bin/windows/psiphon-tunnel-core.exe ] || [ ! -f assets/bin/windows/zeptun.exe ] || \
   [ ! -f assets/bin/windows/wintun.dll ]; then
  sh scripts/fetch-engines.sh
fi
mkdir -p dist
go build -trimpath -ldflags "-s -w -X gioui.org/app.ID=shir-o-khorshid" -o dist/shir-o-khorshid-linux-amd64 .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w -H windowsgui" -o dist/shir-o-khorshid-windows-amd64.exe .
# Symbol audit gate (v21): Gio's X11 backend references
# XGetXCBConnection from libX11-xcb; a build that drops it from
# DT_NEEDED dies at startup with "undefined symbol" (v19/v20 bug).
# Fail the build unless every needed GUI library is present.
for lib in libX11-xcb.so.1 libX11.so.6 libxkbcommon-x11.so.0 \
           libxkbcommon.so.0 libEGL.so.1 libwayland-client.so.0; do
  readelf -d dist/shir-o-khorshid-linux-amd64 | grep -q "\[$lib\]" || {
    echo "build audit FAILED: $lib missing from DT_NEEDED" >&2; exit 1; }
done
if ldd dist/shir-o-khorshid-linux-amd64 | grep -q "not found"; then
  echo "build audit FAILED: unresolved shared library" >&2; exit 1
fi
echo "build audit OK: DT_NEEDED complete, all libraries resolve"
# Core startup smoke gate (v27): the embedded core must actually
# start, not panic in init (psiphon-tls struct mismatch shipped
# once). Run it with a minimal config and require a JSON notice.
smoke_dir="$(mktemp -d)"
printf '{"ClientVersion":"1"}' > "$smoke_dir/cfg.json"
mkdir -p "$smoke_dir/data"
if ! timeout 10 assets/bin/linux/psiphon-tunnel-core -config "$smoke_dir/cfg.json" -dataRootDirectory "$smoke_dir/data" > "$smoke_dir/out.txt" 2>&1; then
  grep -q 'panic:' "$smoke_dir/out.txt" && { echo "build audit FAILED: core panics at startup" >&2; cat "$smoke_dir/out.txt" >&2; exit 1; }
fi
grep -q 'noticeType' "$smoke_dir/out.txt" || { echo "build audit FAILED: core produced no notices" >&2; cat "$smoke_dir/out.txt" >&2; exit 1; }
rm -rf "$smoke_dir"
echo "build audit OK: embedded core starts, notices flow"
ls -lh dist/
file dist/* || true
