package main

import (
	"reflect"
	"testing"
	"time"
)

func TestPinUnpinPersistV10(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	recordConnectedServer("CHSW22", "CH", "OSSH", []string{"OSSH"})
	recordConnectedServer("DEFR33", "DE", "TLS-OSSH", nil)

	if !setPinned("CHSW22", true) {
		t.Fatal("pin connected server failed")
	}
	h := loadServerHistory("")
	if !h.IsPinned("CHSW22") {
		t.Fatal("pin not persisted")
	}
	pinned := h.PinnedEntries()
	if len(pinned) != 1 || pinned[0].Code != "CHSW22" || pinned[0].Protocol != "OSSH" || pinned[0].Region != "CH" {
		t.Fatalf("pinned entries wrong: %+v", pinned)
	}
	// Pinning a second server appends after the first (pin order).
	setPinned("DEFR33", true)
	if got := loadServerHistory("").Preferred(); !reflect.DeepEqual(got, []string{"CHSW22", "DEFR33"}) {
		t.Fatalf("pin order = %v", got)
	}
	// Unpin removes from pinned but keeps history.
	setPinned("CHSW22", false)
	h = loadServerHistory("")
	if h.IsPinned("CHSW22") || len(h.PinnedEntries()) != 1 {
		t.Fatalf("unpin failed: %+v", h.PinnedEntries())
	}
	if _, ok := h.Entry("CHSW22"); !ok {
		t.Fatal("unpinned server dropped from history")
	}
	if setPinned("bad!", true) {
		t.Fatal("invalid code pinned")
	}
}

func TestAttemptOrderAndConfigV10(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	h := &ServerHistory{Salt: "c2FsdA==", NextCode: "NEXT22", Entries: []ServerEntryHx{
		{Code: "NEXT22", Region: "NL", Protocol: "OSSH", LastUsed: 100},
		{Code: "PINAA2", Region: "CH", Protocol: "OSSH", State: "pinned", PinOrder: 2, LastUsed: 300},
		{Code: "PINBB3", Region: "DE", Protocol: "TLS-OSSH", State: "pinned", PinOrder: 1, LastUsed: 200},
		{Code: "OLDCC4", Region: "FR", Protocol: "OSSH", LastUsed: 400},
		{Code: "NEWDD5", Region: "GB", Protocol: "OSSH", LastUsed: 500},
		{Code: "AVOID6", Region: "US", Protocol: "OSSH", State: "avoided", LastUsed: 600},
	}}
	// User-chosen next first, then pinned in pin order, then previously
	// successful most-recent first; avoided never attempted early.
	want := []string{"NEXT22", "PINBB3", "PINAA2"} // v22: Android prefers pinned only, recent not preferred
	if got := h.AttemptOrder(); !reflect.DeepEqual(got, want) {
		t.Fatalf("AttemptOrder = %v, want %v", got, want)
	}
	s := defaultSettings()
	cfg, err := buildCoreConfigFull(s, "/tmp/data", false, h)
	if err != nil {
		t.Fatal(err)
	}
	pref, _ := cfg["PreferredServerEntryHashes"].([]string)
	if !reflect.DeepEqual(pref, want) {
		t.Fatalf("PreferredServerEntryHashes = %v, want %v", pref, want)
	}
	avoided, _ := cfg["AvoidedServerEntryHashes"].([]string)
	if !reflect.DeepEqual(avoided, []string{"AVOID6"}) {
		t.Fatalf("AvoidedServerEntryHashes = %v", avoided)
	}
}

func TestNextServerChoicePersistV10(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	recordConnectedServer("CHSW22", "CH", "OSSH", nil)
	setNextServer("CHSW22")
	if loadServerHistory("").NextCode != "CHSW22" {
		t.Fatal("next server choice not persisted")
	}
	setNextServer("")
	if loadServerHistory("").NextCode != "" {
		t.Fatal("next server choice not cleared")
	}
}

func TestRecentEntriesSortedV10(t *testing.T) {
	now := time.Now().Unix()
	h := &ServerHistory{Entries: []ServerEntryHx{
		{Code: "AAAA22", LastUsed: now - 100},
		{Code: "BBBB33", LastUsed: now, State: "pinned", PinOrder: 1},
		{Code: "CCCC44", LastUsed: now - 10},
	}}
	recent := h.RecentEntries()
	if len(recent) != 2 || recent[0].Code != "CCCC44" || recent[1].Code != "AAAA22" {
		t.Fatalf("recent = %+v", recent)
	}
}

func TestCountryNameV10(t *testing.T) {
	if countryName("en", "CH") != "Switzerland" || countryName("fa", "CH") != "سوئیس" {
		t.Fatal("CH name wrong")
	}
	if countryName("en", "ZZ") != "ZZ" {
		t.Fatal("unknown code must display as-is, not invented")
	}
}
