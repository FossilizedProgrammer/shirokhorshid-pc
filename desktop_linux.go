//go:build linux

package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
)

// Linux taskbar/dock icon (v18): Gio exposes the app ID set at build
// time (-X gioui.org/app.ID=shir-o-khorshid, see scripts/build.sh) as
// the Wayland xdg_toplevel app_id and the X11 WM_CLASS. Desktops
// (GNOME/MATE/KDE/XFCE, Wayland and X11) match that ID against
// shir-o-khorshid.desktop to find the icon; without an installed
// desktop file + icon the taskbar shows a generic placeholder.
// installDesktopEntry writes both into the user's XDG dirs on every
// GUI start (idempotent, best effort), pointing Exec at the current
// executable so the icon association works wherever the binary lives.

//go:embed assets/img/app_icon_256.png
var appIcon256 []byte

const desktopAppID = "shir-o-khorshid"

func desktopEntryContent(execPath string) string {
	return fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Shir o Khorshid
Name[fa]=شیر و خورشید
Comment=Shir o Khorshid desktop client
Exec=%s
Icon=%s
Terminal=false
Categories=Network;VPN;
StartupWMClass=%s
StartupNotify=true
`, execPath, desktopAppID, desktopAppID)
}

func installDesktopEntry() {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return
	}
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	// Quote Exec if the path contains spaces (desktop-entry spec).
	execField := exe
	if strings.ContainsAny(exe, " \t\"") {
		execField = `"` + strings.ReplaceAll(exe, `"`, `\"`) + `"`
	}
	appsDir := filepath.Join(dataHome, "applications")
	if os.MkdirAll(appsDir, 0o755) != nil {
		return
	}
	// Install the Android icon at every hicolor size panels ask for,
	// then refresh the icon cache (best effort) so MATE/GNOME/KDE
	// pick it up without a re-login.
	if src, err := png.Decode(bytes.NewReader(appIcon256)); err == nil {
		for _, size := range []int{16, 24, 32, 48, 64, 128, 256} {
			iconDir := filepath.Join(dataHome, "icons", "hicolor",
				fmt.Sprintf("%dx%d", size, size), "apps")
			if os.MkdirAll(iconDir, 0o755) != nil {
				continue
			}
			dst := image.NewRGBA(image.Rect(0, 0, size, size))
			draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
			var buf bytes.Buffer
			if png.Encode(&buf, dst) == nil {
				_ = os.WriteFile(filepath.Join(iconDir, desktopAppID+".png"), buf.Bytes(), 0o644)
			}
		}
		_ = exec.Command("gtk-update-icon-cache", "-f", "-t",
			filepath.Join(dataHome, "icons", "hicolor")).Run()
		_ = exec.Command("update-desktop-database", appsDir).Run()
	}
	_ = os.WriteFile(filepath.Join(appsDir, desktopAppID+".desktop"),
		[]byte(desktopEntryContent(execField)), 0o644)
}
