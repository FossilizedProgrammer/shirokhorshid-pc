package main

import (
	"strings"
	"testing"
)

// v19: _NET_WM_ICON payload shape (width, height, ARGB pixels per size).
func TestNetWMIconData(t *testing.T) {
	data := netWMIconData([]int{16, 32})
	want := 2 + 16*16 + 2 + 32*32
	if len(data) != want {
		t.Fatalf("len=%d want %d", len(data), want)
	}
	if data[0] != 16 || data[1] != 16 || data[2+16*16] != 32 {
		t.Fatalf("size headers wrong: %v", data[:2])
	}
	// Center pixel of the tricolor icon must be opaque.
	center := data[2+8*16+8]
	if center>>24 != 0xff {
		t.Fatalf("center alpha=%x want ff", center>>24)
	}
}

// v19: desktop entry WM class matches the Gio app ID exactly, so
// MATE/GNOME/KDE associate the running window with the icon.
func TestDesktopEntryWMClass(t *testing.T) {
	entry := desktopEntryContent("/opt/shir-o-khorshid-linux-amd64")
	for _, want := range []string{
		"Icon=shir-o-khorshid\n",
		"StartupWMClass=shir-o-khorshid\n",
		"Exec=/opt/shir-o-khorshid-linux-amd64\n",
	} {
		if !strings.Contains(entry, want) {
			t.Fatalf("desktop entry missing %q:\n%s", want, entry)
		}
	}
}

// v19: CDN fronting config byte-parity with Android
// TunnelManager.putCdnFrontingConfig: overrides in Android order
// (fastly-provider, fastly-address, then 9 Akamai edges),
// probability 1.0, built-in scan spec on, no user scan spec by
// default (custom IPs/SNI empty in default settings).
func TestCDNFrontingParityV19(t *testing.T) {
	s := defaultSettings()
	if s.CDNCustomIPs != "" || s.CDNCustomSNI != "" {
		t.Fatalf("default custom CDN fields not empty: %q %q", s.CDNCustomIPs, s.CDNCustomSNI)
	}
	cfg, err := buildCoreConfig(s, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if cfg["FrontedMeekDialOverridesProbability"] != 1.0 {
		t.Fatalf("probability=%v", cfg["FrontedMeekDialOverridesProbability"])
	}
	if cfg["FrontedMeekCDNScanUseBuiltInSpec"] != true {
		t.Fatalf("built-in scan spec not enabled")
	}
	if _, ok := cfg["FrontedMeekCDNScanSpec"]; ok {
		t.Fatalf("user scan spec present by default")
	}
	overrides, ok := cfg["FrontedMeekDialOverrides"].([]map[string]any)
	if !ok || len(overrides) != 11 {
		t.Fatalf("overrides=%T len=%d", cfg["FrontedMeekDialOverrides"], len(overrides))
	}
	if overrides[0]["OverrideID"] != "fastly-provider" ||
		overrides[0]["DialAddresses"].([]string)[0] != "pypi.org" ||
		overrides[1]["OverrideID"] != "fastly-address" {
		t.Fatalf("fastly overrides not first: %v %v", overrides[0], overrides[1])
	}
}
