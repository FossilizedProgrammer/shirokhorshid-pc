package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPropagationMigrationV9(t *testing.T) {
	for _, old := range []string{"", "FFFFFFFFFFFFFFFF"} {
		s := Settings{PropagationChannelID: old}
		s.applyEmbeddedDefaults()
		if s.PropagationChannelID != "EE0B7486ACAE75AA" {
			t.Errorf("old %q migrated to %q", old, s.PropagationChannelID)
		}
	}
	c := Settings{PropagationChannelID: "CUSTOMCHANNEL123"}
	c.applyEmbeddedDefaults()
	if c.PropagationChannelID != "CUSTOMCHANNEL123" {
		t.Error("custom channel overwritten")
	}
	if defaultSettings().SponsorID != "07D1ACD69B3AC7A2" ||
		defaultSettings().PropagationChannelID != "EE0B7486ACAE75AA" {
		t.Error("owner sponsor/propagation pair not default")
	}
}

func TestPinAvoidDefaultOnMigration(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg := filepath.Join(dir, "shir-o-khorshid")
	_ = os.MkdirAll(cfg, 0o700)
	// v8 file: pin/avoid persisted off, never chosen.
	_ = os.WriteFile(filepath.Join(cfg, "settings.json"),
		[]byte(`{"server_pin_avoid":false,"beast_workers":0}`), 0o600)
	s := loadSettings()
	if !s.ServerPinAvoid {
		t.Error("pin/avoid should migrate on (Android always-on)")
	}
	if s.BeastWorkers != 30 {
		t.Errorf("beast workers = %d, want Android default 30", s.BeastWorkers)
	}
	// Explicit off persists.
	s.ServerPinAvoid, s.PinAvoidChosen = false, true
	if err := saveSettings(s); err != nil {
		t.Fatal(err)
	}
	if loadSettings().ServerPinAvoid {
		t.Error("explicit pin/avoid off not preserved")
	}
}

func TestServerHistoryRecordAndConfig(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	recordConnectedServer("K7MQ2X", "DE", "OSSH", []string{"OSSH", "TLS-OSSH"})
	recordConnectedServer("bad!", "DE", "OSSH", nil) // invalid code dropped
	h := loadServerHistory("")
	if h.Salt == "" || len(h.Entries) != 1 || h.Entries[0].Region != "DE" {
		t.Fatalf("history not recorded: %+v", h)
	}
	// Salt is stable across loads (codes stay valid).
	if loadServerHistory("").Salt != h.Salt {
		t.Error("salt not stable")
	}
	// Pin one, avoid another, check config mapping + manual merge.
	h.Entries[0].State, h.Entries[0].PinOrder = "pinned", 1
	h.Entries = append(h.Entries, ServerEntryHx{Code: "ABC123", State: "avoided"})
	s := defaultSettings()
	s.PreferredHashes = "MANUAL"
	cfg, err := buildCoreConfigFull(s, "/tmp/data", false, h)
	if err != nil {
		t.Fatal(err)
	}
	if cfg["ServerPreferenceHashSalt"] != h.Salt {
		t.Error("history salt not in config")
	}
	pref, _ := cfg["PreferredServerEntryHashes"].([]string)
	if len(pref) != 2 || pref[0] != "K7MQ2X" || pref[1] != "MANUAL" {
		t.Errorf("preferred = %v", pref)
	}
	avoid, _ := cfg["AvoidedServerEntryHashes"].([]string)
	if len(avoid) != 1 || avoid[0] != "ABC123" {
		t.Errorf("avoided = %v", avoid)
	}
}

func TestConduitFallbackConfig(t *testing.T) {
	s := defaultSettings()
	s.Protocol, s.ConduitMode, s.CompartmentID = "conduit", "auto", "comp-1"
	if !conduitFallbackApplies(s) {
		t.Fatal("fallback should apply: conduit+auto+compartment")
	}
	cfg, _ := buildCoreConfigFull(s, "/tmp/data", false, nil)
	if cfg["InproxyClientPersonalCompartmentID"] != "comp-1" {
		t.Error("compartment missing before fallback")
	}
	cfg, _ = buildCoreConfigFull(s, "/tmp/data", true, nil)
	if _, ok := cfg["InproxyClientPersonalCompartmentID"]; ok {
		t.Error("compartment must be dropped after fallback (public conduits)")
	}
	// No compartment configured: already public, no fallback restart.
	s.CompartmentID = ""
	if conduitFallbackApplies(s) {
		t.Error("fallback must not apply without compartment")
	}
	// Public/shirokhorshid modes never fall back (Android).
	s.CompartmentID, s.ConduitMode = "comp-1", "shirokhorshid"
	if conduitFallbackApplies(s) {
		t.Error("fallback must not apply in shirokhorshid mode")
	}
	if defaultSettings().ConduitTimeoutSeconds != 180 {
		t.Error("conduit timeout default must be Android 180s")
	}
}

func TestConduitFallbackEngineRestart(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	// Fake core: first run hangs (no tunnel), second run connects.
	// Distinguish by config content: fallback config has no compartment.
	fake := filepath.Join(dir, "fake-core.sh")
	script := "#!/bin/sh\n" +
		"cfg=\"\"\nfor a in \"$@\"; do cfg=\"$a\"; done\n" +
		"if grep -q InproxyClientPersonalCompartmentID \"$2\"; then sleep 30; fi\n" +
		"echo '{\"data\":{\"port\":11081},\"noticeType\":\"ListeningSocksProxyPort\"}'\n" +
		"echo '{\"data\":{\"count\":1},\"noticeType\":\"Tunnels\"}'\n" +
		"sleep 30\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	s := defaultSettings()
	s.Protocol, s.ConduitMode, s.CompartmentID = "conduit", "auto", "comp-1"
	s.ConduitTimeoutSeconds = 1
	s.CorePath = fake
	var logs []string
	eng := NewEngine(func(l string) { logs = append(logs, l) }, func(EngineState) {}, func(error) {})
	port, err := eng.startCore(t.Context(), s)
	if err != nil {
		t.Fatalf("fallback connect failed: %v\nlogs: %s", err, strings.Join(logs, "\n"))
	}
	if port != 11081 {
		t.Errorf("port = %d", port)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "falling back to public conduits") {
		t.Errorf("fallback not logged:\n%s", joined)
	}
	eng.stopProcs()
}

func TestBundledGeoIP(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := ensureGeoIPPath("")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) < 1_000_000 {
		t.Fatalf("extracted geoip too small: %d %v", len(data), err)
	}
	if !strings.Contains(string(data), "DBIP-Country-Lite") {
		t.Error("bundled database is not DB-IP Country Lite")
	}
	// Custom path passes through untouched.
	if p, _ := ensureGeoIPPath("/custom/geo.mmdb"); p != "/custom/geo.mmdb" {
		t.Error("custom geoip path overwritten")
	}
	// Config carries path + reject codes even in Auto protocol mode.
	s := defaultSettings()
	s.GeoIPPath = path
	cfg, _ := buildCoreConfig(s, "/tmp/data")
	if cfg["GeoIPDatabasePath"] != path {
		t.Error("geoip path not in config")
	}
	codes, _ := cfg["InproxyRejectProxyCountryCodes"].([]string)
	if len(codes) != 6 || codes[0] != "IR" {
		t.Errorf("reject codes = %v", codes)
	}
	s.RejectCensored = false
	cfg, _ = buildCoreConfig(s, "/tmp/data")
	if _, ok := cfg["InproxyRejectProxyCountryCodes"]; ok {
		t.Error("reject codes present despite option off")
	}
}

func TestTunnelLostRevertsConnected(t *testing.T) {
	var states []EngineState
	eng := NewEngine(func(string) {}, func(st EngineState) { states = append(states, st) }, func(error) {})
	eng.setTunnelCount(1)
	eng.markConnected(defaultSettings())
	if eng.State() != StateOn {
		t.Fatal("expected connected")
	}
	eng.setTunnelCount(0)
	if eng.State() != StateStarting {
		t.Errorf("dead tunnel must revert to Connecting, got %v", eng.State())
	}
	// waitTunnel blocks while dead, unblocks on reconnect.
	done := make(chan bool, 1)
	go func() { done <- eng.waitTunnel(t.Context()) }()
	select {
	case <-done:
		t.Fatal("waitTunnel returned with no tunnel")
	case <-time.After(100 * time.Millisecond):
	}
	eng.setTunnelCount(1)
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("waitTunnel false after reconnect")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("waitTunnel stuck after reconnect")
	}
}
