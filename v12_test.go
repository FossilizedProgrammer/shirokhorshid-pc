package main

import (
	"bytes"
	"image/png"
	"os"
	"strings"
	"testing"
)

func TestV12PresetDirectMatchesAndroid(t *testing.T) {
	if len(presetDirect) != 14 {
		t.Fatalf("presetDirect %d want 14 (Android PRESET_DIRECT)", len(presetDirect))
	}
	for _, p := range []string{"FRONTED-MEEK-QUIC-OSSH", "FRONTED-MEEK-CDN-QUIC-OSSH"} {
		found := false
		for _, q := range presetDirect {
			if q == p {
				found = true
			}
		}
		if !found {
			t.Fatalf("presetDirect missing %s", p)
		}
	}
	if len(allProtocols()) != 25 || len(protoFamilies) != 4 {
		t.Fatalf("catalog %d families %d", len(allProtocols()), len(protoFamilies))
	}
	if got := protocolsFor("auto", nil); len(got) != 25 {
		t.Fatalf("auto shows %d", len(got))
	}
	if got := protocolsFor("cdn_fronting", nil); len(got) != 3 {
		t.Fatalf("cdn %v", got)
	}
	// parse: unknown/duplicates dropped, catalog order
	got := parseCustomProtocols("OSSH,BOGUS,SSH,OSSH")
	if strings.Join(got, ",") != "SSH,OSSH" {
		t.Fatalf("parse %v", got)
	}
	for _, p := range allProtocols() {
		if friendlyNameKey(p) == "" {
			t.Fatalf("no friendly name %s", p)
		}
		if tr("fa", friendlyNameKey(p)) == friendlyNameKey(p) || tr("en", friendlyNameKey(p)) == friendlyNameKey(p) {
			t.Fatalf("missing strings %s", p)
		}
	}
}

func TestV12ProtocolToggleLogic(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	u := newUI()
	cycleState["protocol"] = "auto"
	u.field("custom_protocols").editor.SetText("")
	u.protoToggle([]string{"SSH"}, false) // untick from Auto -> Custom with 24
	sel, custom := u.protoSelection()
	if sel != "custom" || len(custom) != 24 {
		t.Fatalf("after untick sel=%s n=%d", sel, len(custom))
	}
	u.protoChoose("direct") // custom list kept under preset
	if _, c := u.protoSelection(); len(c) != 24 {
		t.Fatalf("custom not kept %d", len(c))
	}
	u.protoChoose("custom")
	// keep at least one: clear all but SSH then try untick SSH via group of remaining
	u.protoSave("custom", []string{"SSH"})
	u.protoToggle([]string{"SSH"}, false)
	if sel, c := u.protoSelection(); sel != "custom" || len(c) != 1 || u.protoToast == "" {
		t.Fatalf("keep-one sel=%s c=%v toast=%q", sel, c, u.protoToast)
	}
	// empty custom shows as auto
	u.protoSave("custom", nil)
	if sel, _ := u.protoSelection(); sel != "auto" {
		t.Fatalf("empty custom sel=%s", sel)
	}
}

func TestV12IconEmbedded(t *testing.T) {
	img, err := png.Decode(bytes.NewReader(appIconPNG))
	if err != nil || img.Bounds().Dx() != 512 {
		t.Fatalf("app icon %v %v", img, err)
	}
	if len(trayIconPNG()) == 0 {
		t.Fatal("tray icon empty")
	}
	if _, err := os.Stat("rsrc_windows_amd64.syso"); err != nil {
		t.Fatal("windows icon resource missing")
	}
	if _, err := os.Stat("assets/img/app_icon.ico"); err != nil {
		t.Fatal("ico missing")
	}
	if _, err := os.Stat("shir-o-khorshid.desktop"); err != nil {
		t.Fatal("desktop file missing")
	}
	// tricolor stripes: green top, white middle, red bottom (Android bg)
	r, g, b, _ := img.At(256, 20).RGBA()
	if !(g > r && g > b) {
		t.Fatal("top stripe not green")
	}
	r, g, b, _ = img.At(256, 492).RGBA()
	if !(r > g && r > b) {
		t.Fatal("bottom stripe not red")
	}
}
