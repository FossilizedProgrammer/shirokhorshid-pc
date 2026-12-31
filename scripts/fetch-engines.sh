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
import io, os, tarfile, urllib.request, zipfile
from pathlib import Path

# Pin the release so CI builds are reproducible and do not depend on the
# unauthenticated GitHub API (which is rate-limited on shared runners).
version = os.environ.get("ZEPTUN_VERSION", "v1.1.3")
base = f"https://github.com/Noisemux/zeptun/releases/download/{version}"
print("zeptun", version)

def download(url):
    print("downloading", url.rsplit("/", 1)[-1])
    req = urllib.request.Request(url, headers={"User-Agent": "shir-o-khorshid-fetch"})
    return urllib.request.urlopen(req, timeout=120).read()

# Linux: the official release asset is a raw static ELF binary (no archive).
linux_data = download(f"{base}/zeptun-linux-x86_64")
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
        raise SystemExit("zeptun binary not found in linux release asset")

# Windows: zip archive containing zeptun.exe, wintun.dll and wintun-LICENSE.txt.
win_data = download(f"{base}/zeptun-windows-x86_64.zip")
win_out = Path("assets/bin/windows")
wanted = {
    "zeptun.exe": "zeptun.exe",
    "wintun.dll": "wintun.dll",
    "wintun-license.txt": "wintun-LICENSE.txt",
}
found = set()
with zipfile.ZipFile(io.BytesIO(win_data)) as z:
    for m in z.namelist():
        base_name = Path(m).name.lower()
        if base_name in wanted:
            (win_out / wanted[base_name]).write_bytes(z.read(m))
            found.add(base_name)
for need in wanted:
    if need not in found:
        raise SystemExit(f"missing {need} in windows release asset")

for p in Path("assets/bin").rglob("*"):
    if p.is_file():
        p.chmod(0o755)
PY
echo "engines ready:"
ls -lh assets/bin/linux assets/bin/windows
