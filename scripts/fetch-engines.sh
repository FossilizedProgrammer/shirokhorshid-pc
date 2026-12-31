#!/bin/sh
# Fetch/build the embedded engines into assets/bin/{linux,windows}:
#  - psiphon-tunnel-core: built from https://github.com/shirokhorshid/psiphon-tunnel-core
#    (ConsoleClient, pure Go, CGO_ENABLED=0, cross-compiles Linux+Windows)
#  - zeptun: official release asset from https://github.com/Noisemux/zeptun (MIT)
set -eu
cd "$(dirname "$0")/.."
mkdir -p assets/bin/linux assets/bin/windows .build

if [ ! -d .build/psiphon-tunnel-core ]; then
  git clone --depth 1 https://github.com/shirokhorshid/psiphon-tunnel-core.git .build/psiphon-tunnel-core
fi
cd .build/psiphon-tunnel-core/ConsoleClient
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o ../../../assets/bin/linux/psiphon-tunnel-core .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o ../../../assets/bin/windows/psiphon-tunnel-core.exe .
cd ../../..

python3 - <<'PY'
import io, json, tarfile, urllib.request, zipfile
from pathlib import Path

api = "https://api.github.com/repos/Noisemux/zeptun/releases/latest"
req = urllib.request.Request(api, headers={"User-Agent": "shir-o-khorshid-fetch"})
rel = json.loads(urllib.request.urlopen(req, timeout=30).read())
print("zeptun", rel.get("tag_name"))
assets = rel.get("assets", [])

def pick_asset(kind):
    for a in assets:
        n = a["name"].lower()
        if kind == "linux":
            if n == "zeptun-linux-x86_64":
                return a
        elif kind == "windows":
            if n == "zeptun-windows-x86_64.zip":
                return a
    # Fallback for future asset naming changes; never pick static libraries
    # (libzeptun-*.a) or source archives.
    for a in assets:
        n = a["name"].lower()
        if not n.startswith("zeptun-") or "x86_64" not in n:
            continue
        if kind == "linux" and "linux" in n and not n.endswith((".a", ".zip", ".tar.xz", ".tar.gz")):
            return a
        if kind == "windows" and "windows" in n and n.endswith(".zip"):
            return a
    raise SystemExit(f"no zeptun asset for {kind}")

def download(asset):
    print("downloading", asset["name"])
    return urllib.request.urlopen(asset["browser_download_url"], timeout=120).read()

# Linux: the official release asset is a raw static ELF binary (no archive).
linux_asset = pick_asset("linux")
linux_data = download(linux_asset)
linux_out = Path("assets/bin/linux")
if linux_data[:4] == b"\x7fELF":
    (linux_out / "zeptun").write_bytes(linux_data)
else:
    with tarfile.open(fileobj=io.BytesIO(linux_data)) as t:
        found = False
        for m in t.getmembers():
            if m.isfile() and Path(m.name).name == "zeptun":
                (linux_out / "zeptun").write_bytes(t.extractfile(m).read())
                found = True
                break
    if not found:
        raise SystemExit(f"zeptun binary not found in {linux_asset['name']}")

# Windows: zip archive containing zeptun.exe, wintun.dll and wintun-LICENSE.txt.
win_asset = pick_asset("windows")
win_data = download(win_asset)
win_out = Path("assets/bin/windows")
wanted = {
    "zeptun.exe": "zeptun.exe",
    "wintun.dll": "wintun.dll",
    "wintun-license.txt": "wintun-LICENSE.txt",
}
found = set()
with zipfile.ZipFile(io.BytesIO(win_data)) as z:
    for m in z.namelist():
        base = Path(m).name.lower()
        if base in wanted:
            (win_out / wanted[base]).write_bytes(z.read(m))
            found.add(base)
for need in wanted:
    if need not in found:
        raise SystemExit(f"missing {need} in {win_asset['name']}")

for p in Path("assets/bin").rglob("*"):
    if p.is_file():
        p.chmod(0o755)
PY
echo "engines ready:"
ls -lh assets/bin/linux assets/bin/windows
