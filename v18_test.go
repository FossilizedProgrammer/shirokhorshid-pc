package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// v18: poisoned auto-recorded recent servers (dead tunnels that
// established but carried no traffic) are dropped once; explicit
// pinned/avoided choices survive; new records after cleanup persist.
func TestV18HistoryCleanup(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	old := ServerHistory{Salt: newPreferenceSalt(), NextCode: "QTNTZ9", Entries: []ServerEntryHx{
		{Code: "QTNTZ9", Region: "US", Protocol: "FRONTED-MEEK-CDN-OSSH"},
		{Code: "3RCZC7", Region: "NL"},
		{Code: "PINNED", State: "pinned", PinOrder: 1},
		{Code: "AVOID1", State: "avoided"},
	}}
	data, _ := json.Marshal(old)
	if err := os.WriteFile(serverHistoryPath(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	h := loadServerHistory("")
	if got := h.AttemptOrder(); len(got) != 1 || got[0] != "PINNED" {
		t.Fatalf("attempt order after cleanup = %v, want [PINNED]", got)
	}
	if h.NextCode != "" {
		t.Fatal("next code not cleared")
	}
	// Cleanup is one-time: newly recorded servers persist.
	recordConnectedServer("NEW123", "DE", "OSSH", nil)
	h = loadServerHistory("")
	found := false
	for _, e := range h.Entries {
		if e.Code == "NEW123" {
			found = true
		}
	}
	if !found {
		t.Fatal("new record dropped by repeated cleanup")
	}
}

// v18: datastore fingerprint changed so pre-v18 tactics/dial-params
// archive once on upgrade (fresh-install equivalent).
func TestV18DatastoreRefreshOnce(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	s := defaultSettings()
	data := coreDataDir()
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "psiphon.boltdb"), []byte("poisoned"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Marker from v17 fingerprint (without datastore-v18) must reset.
	if err := os.WriteFile(identityMarkerPath(), []byte("old-v17-marker\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, reset, err := ensureCoreDataFresh(s); err != nil || !reset {
		t.Fatalf("reset=%v err=%v, want one-time reset", reset, err)
	}
	if _, reset, err := ensureCoreDataFresh(s); err != nil || reset {
		t.Fatalf("second call reset=%v err=%v, want no reset", reset, err)
	}
}

// v18: desktop entry matches Gio app ID (Wayland app_id / X11
// WM_CLASS = shir-o-khorshid) so taskbar/dock finds the icon.
func TestV18DesktopEntry(t *testing.T) {
	content := desktopEntryContent("/opt/shir o khorshid/app")
	for _, want := range []string{
		"Icon=shir-o-khorshid", "StartupWMClass=shir-o-khorshid",
		"Type=Application", "Terminal=false",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("desktop entry missing %q", want)
		}
	}
}
