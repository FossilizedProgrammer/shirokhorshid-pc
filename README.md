# Shir o Khorshid — Desktop (Linux + Windows) — v33

[فارسی](README.fa.md) · [Русский](README.ru.md) · [中文](README.zh.md) · [Español](README.es.md)

A Go + Gio desktop version of the
[Shir o Khorshid](https://github.com/shirokhorshid/shirokhorshid-android)
Android app (an unofficial, community-maintained Psiphon client, GPL-3.0).
One standalone binary per OS: the Psiphon tunnel core
([shirokhorshid/psiphon-tunnel-core](https://github.com/shirokhorshid/psiphon-tunnel-core))
and [zeptun](https://github.com/Noisemux/zeptun) are embedded in the binary
and extracted to the config folder on first run. No separate install.

Connection path: **Psiphon core → local SOCKS5 → zeptun (TUN) → system-wide VPN**.
A second mode, **Proxy only**, exposes the local SOCKS5/HTTP proxy without
changing system routes and without administrator rights.

The UI, defaults and connection behaviour follow the Android app: one-click
connect with Android's default values, server pinning and history, connection
protocol presets (Auto / Direct / CDN Fronting / Conduit / Custom), Beast mode
with parallel attempts, Conduit fallback, and rejection of proxies in
censored countries. The interface language is English by default; Persian,
Russian, Chinese and Spanish can be selected in
Options → More Options → Language.

## What's new in v33

- **Upstream proxy preflight:** at connect the app now tests the
  upstream proxy itself (TCP + a real HTTP CONNECT / SOCKS5 / SOCKS4a
  handshake to a neutral host) and logs the result in plain words —
  OK, authentication rejected (407), or unreachable/filtered — with
  credentials never logged. If the upstream itself is unreachable a
  banner says so while the app keeps trying like Android. The
  upstream status line repeats every minute while connecting and
  heads every saved log, so a truncated log can no longer lose it.
  (In the v32 heavy-filtering log the upstream line had rotated out
  of the 800-line window, and the core's QUIC attempts suggested the
  upstream was not in effect at all: the core dials QUIC only when
  no upstream proxy is configured, since upstream dialing is TCP.)

## What's new in v32

- Upstream proxy toggle fixed: "Connect through an HTTP Proxy" in
  Proxy settings now actually uses the Host/Port/Username/Password
  fields (like the reference Android app). In v31 that toggle was
  wired to the wrong setting and the fields never reached the core,
  so the connection was direct. Existing filled fields migrate
  automatically. The free-text upstream field still works and wins
  when set. The log now states the upstream proxy (credentials
  hidden) or "none (direct connection)".
- **Save log** button in the Log tab: saves the log as a timestamped
  file in your Downloads folder, like the Android version.


- Upstream proxy fixed: the field now accepts `host:port`,
  `user:pass@host:port`, `host:port:user:pass`, and
  `http://` / `socks5://` / `socks4a://` URLs (no prefix means HTTP,
  like the reference Android app). Credentials with special
  characters are percent-encoded automatically, invalid values are
  reported before connecting instead of silently doing nothing, and
  the log shows the upstream proxy as `scheme://host:port` without
  credentials.

## Run

```
# Linux (run without sudo; the admin password for zeptun is asked on Connect)
./shir-o-khorshid-linux-amd64
# Windows: right-click → Run as administrator (Wintun + routes)
shir-o-khorshid-windows-amd64.exe
```

Headless modes for testing: `--version`, `--check` (missing core items),
`--print-core-config` (generated core config JSON).
Settings: `~/.config/shir-o-khorshid/settings.json` (Linux) /
`%APPDATA%\ShirOKhorshid\settings.json` (Windows), mode 0600.
Log: `~/.config/shir-o-khorshid/shir-o-khorshid.log`
(Windows: `%APPDATA%\ShirOKhorshid\shir-o-khorshid.log`).

On Linux the app installs its desktop file and icon under `~/.local/share`
so the taskbar/dock shows the app icon on GNOME, MATE, KDE, XFCE and others,
on both Wayland and X11. If the desktop has no system tray, the app simply
works without one.

## Updates

On startup the app checks the latest release of
[FossilizedProgrammer/shirokhorshid-pc](https://github.com/FossilizedProgrammer/shirokhorshid-pc)
on GitHub and notifies you in the app if a newer version is available; the
"Download update" button opens the release page. A manual check is in
Options → Check for updates. The app never downloads or installs anything
by itself.

## Build from source

Requires Go 1.26+; on Linux, for Gio:
`libwayland-dev libx11-dev libx11-xcb-dev libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libffi-dev libxcursor-dev libvulkan-dev gcc pkg-config`

```
sh scripts/fetch-engines.sh   # build the core from source + fetch official zeptun
sh scripts/build.sh           # dist/shir-o-khorshid-{linux,windows}-amd64
```

Or use GitHub Actions (`.github/workflows/build.yml`). The release zip
contains ready binaries; the source inside the zip omits `assets/bin`
(size) — the script above rebuilds/fetches them.

## License

This project is a **GPL-3.0** derivative (see LICENSE), based on
Shir o Khorshid and Psiphon (both GPL-3.0). zeptun is MIT-licensed;
wintun.dll has its own license. The Noto Sans Arabic and Noto Sans SC
(subset) fonts are under the SIL Open Font License 1.1.

## Tested / not tested

Tested: Go unit tests, builds of both binaries, Linux GUI under Xvfb,
`--version` / `--check`, and real connections on heavily filtered networks
(v23 onward). Not tested here: running the Windows binary on a real Windows
machine (cross-compiled and PE-checked only).
