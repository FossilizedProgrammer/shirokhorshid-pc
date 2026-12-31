// Shir o Khorshid desktop (Linux + Windows), Go + Gio.
// Flow: Psiphon tunnel core -> local SOCKS5 -> zeptun TUN (proxy-to-VPN),
// or external SOCKS5 -> zeptun. Single standalone binary: core, zeptun
// (and wintun.dll on Windows) are embedded and extracted on first use.
// GPL-3.0 (derivative of Shir o Khorshid / Psiphon Android); zeptun is MIT.
package main

import (
	_ "embed"
	"image"
	"log"
	"os"
	"time"

	"gioui.org/app"
	"gioui.org/op/clip"
)

func clipRect(size image.Point) clip.Op {
	return clip.Rect{Max: size}.Op()
}

// Android launcher icon (adaptive: tricolor background + emblem
// foreground, center-cropped like the launcher), embedded for tray.
// Windows exe/window icon comes from rsrc_windows_amd64.syso (same
// icon as .ico); Linux window icon via shir-o-khorshid.desktop.
//
//go:embed assets/img/tray_icon.png
var trayIcon []byte

//go:embed assets/img/app_icon.png
var appIconPNG []byte

func trayIconPNG() []byte { return trayIcon }

func main() {
	// Headless smoke modes (used by tests/CI; no GUI, no network):
	//   --version           print version
	//   --print-core-config print generated psiphon config JSON and exit
	//   --check             report missing core requirements and exit
	if len(os.Args) > 3 && os.Args[1] == "--zeptun-helper" {
		// Root helper (via pkexec): owns zeptun, stops it on stdin EOF.
		os.Exit(runZeptunHelper(os.Args[2], os.Args[3], os.Stdin, os.Stdout))
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-version":
			println("shir-o-khorshid-desktop " + appVersion + " (Go/Gio)")
			return
		case "--print-core-config":
			s := loadSettings()
			data, err := marshalCoreConfig(s, configDir()+"/core-data")
			if err != nil {
				log.Fatal(err)
			}
			os.Stdout.Write(data)
			println()
			return
		case "--check":
			s := loadSettings()
			missing := s.missingCoreRequirements()
			if len(missing) == 0 {
				println("core configuration complete")
			} else {
				println("missing:", joinComma(missing))
			}
			return
		}
	}
	installDesktopEntry() // Linux: taskbar/dock icon association
	logFile := initFileLog()
	ui := newUI()
	ui.addLog("log file: " + logFile)
	ui.runUpdateCheck(false) // silent GitHub release check
	if os.Getenv("SHIR_SIMULATE_CONNECT") == "1" {
		// Headless test hook: press Connect shortly after startup.
		go func() {
			time.Sleep(2 * time.Second)
			ui.toggleConnect()
		}()
	}
	go func() {
		if err := ui.run(); err != nil {
			fileLogf("gui exited with error: %v", err)
			log.Printf("gui: %v", err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}

func joinComma(v []string) string {
	out := ""
	for i, s := range v {
		if i > 0 {
			out += "; "
		}
		out += s
	}
	return out
}
