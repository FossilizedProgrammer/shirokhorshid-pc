package main

import (
	"os"
	"path/filepath"
	"testing"
)

// v15: stale tactics datastore from the old public identity must be
// archived once when identity changes; settings/history preserved.
func TestV15StaleTacticsMigration(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	s := defaultSettings()
	// Simulate pre-v15 datastore: files, no identity marker.
	data := coreDataDir()
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "psiphon.boltdb"), []byte("old tactics"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, reset, err := ensureCoreDataFresh(s)
	if err != nil || !reset {
		t.Fatalf("reset=%v err=%v, want reset", reset, err)
	}
	if entries, _ := os.ReadDir(got); len(entries) != 0 {
		t.Fatalf("fresh data dir not empty: %v", entries)
	}
	// Second call: marker matches, no reset.
	if _, reset, err = ensureCoreDataFresh(s); err != nil || reset {
		t.Fatalf("second call reset=%v err=%v", reset, err)
	}
	// Identity change resets again.
	s2 := s
	s2.SponsorID = "AAAAAAAAAAAAAAAA"
	if err := os.WriteFile(filepath.Join(data, "x"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, reset, err = ensureCoreDataFresh(s2); err != nil || !reset {
		t.Fatalf("identity change reset=%v err=%v", reset, err)
	}
}

// v15: meek-only tactics detection + no-tactics recovery config.
func TestV15MeekOnlyAndNoTactics(t *testing.T) {
	if !meekOnlyProtocols([]string{"FRONTED-MEEK-CDN-OSSH", "FRONTED-MEEK-CDN-QUIC-OSSH"}) {
		t.Fatal("meek-only not detected")
	}
	if meekOnlyProtocols([]string{"FRONTED-MEEK-CDN-OSSH", "TLS-OSSH"}) {
		t.Fatal("mixed protocols flagged meek-only")
	}
	if meekOnlyProtocols(nil) {
		t.Fatal("empty flagged")
	}
	s := defaultSettings() // auto
	cfg, err := buildCoreConfigOpts(s, t.TempDir(), coreAttemptOpts{disableTactics: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg["DisableTactics"] != true {
		t.Fatal("recovery attempt must disable tactics")
	}
	if _, ok := cfg["LimitTunnelProtocols"]; ok {
		t.Fatal("recovery attempt must not limit protocols")
	}
	// Normal auto keeps tactics (Android parity).
	cfg, _ = buildCoreConfig(s, t.TempDir())
	if _, ok := cfg["DisableTactics"]; ok {
		t.Fatal("normal auto must keep tactics")
	}
}

// Escape = Android Back: dialog > subpage > tab > home; home no-op.
func TestV15EscapeBackNavigation(t *testing.T) {
	steps := []struct {
		in   navState
		want navState
		ok   bool
	}{
		{navState{tab: 2, page: "more", dlgKind: "list"}, navState{tab: 2, page: "more"}, true},
		{navState{tab: 2, page: "protocol", protoReturn: "more", protoExpanded: true}, navState{tab: 2, page: "protocol", protoReturn: "more"}, true},
		{navState{tab: 2, page: "protocol", protoReturn: "more"}, navState{tab: 2, page: "more"}, true},
		{navState{tab: 2, page: "servers"}, navState{tab: 2}, true},
		{navState{tab: 2}, navState{tab: 0}, true},
		{navState{tab: 3}, navState{tab: 0}, true},
		{navState{tab: 0}, navState{tab: 0}, false},
	}
	for i, st := range steps {
		got, ok := st.in.back()
		if got != st.want || ok != st.ok {
			t.Fatalf("step %d: got %+v,%v want %+v,%v", i, got, ok, st.want, st.ok)
		}
	}
}
