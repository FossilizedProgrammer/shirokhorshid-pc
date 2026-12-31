package main

import "testing"

// Android addToTunnelConfig prefers pinned only; recent dead servers
// must not be preferred (v21 loop on 78DBH4).
func TestAttemptOrderPinnedOnly(t *testing.T) {
	h := &ServerHistory{Entries: []ServerEntryHx{
		{Code: "AAAAAA", LastUsed: 200},
		{Code: "BBBBBB", State: "pinned", PinOrder: 1, LastUsed: 100},
		{Code: "CCCCCC", State: "avoided", LastUsed: 300},
	}}
	got := h.AttemptOrder()
	if len(got) != 1 || got[0] != "BBBBBB" {
		t.Fatalf("AttemptOrder = %v, want [BBBBBB]", got)
	}
}

func TestCoreConfigClientPlatform(t *testing.T) {
	cfg, err := buildCoreConfig(defaultSettings(), "/tmp")
	if err != nil {
		t.Fatal(err)
	}
	if cfg["ClientPlatform"] == nil || cfg["ClientPlatform"] == "" {
		t.Fatalf("ClientPlatform missing: %v", cfg["ClientPlatform"])
	}
}
