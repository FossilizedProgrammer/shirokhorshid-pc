package main

import (
	"strings"
	"testing"
)

// v28: dead-server loop guard — same server failing verification
// 3 rounds in a row is session-excluded so core affinity cannot
// reconnect it forever (John's log: XH6P6W loop).
func TestDeadServerRotation(t *testing.T) {
	e := NewEngine(func(string) {}, func(EngineState) {}, func(error) {})
	if got := e.noteVerifyOutcome("XH6P6W", false); got != "" {
		t.Fatalf("round1 rotate=%q", got)
	}
	if got := e.noteVerifyOutcome("XH6P6W", false); got != "" {
		t.Fatalf("round2 rotate=%q", got)
	}
	if got := e.noteVerifyOutcome("XH6P6W", false); got != "XH6P6W" {
		t.Fatalf("round3 rotate=%q, want XH6P6W", got)
	}
	ex := e.sessionExcluded()
	if len(ex) != 1 || ex[0] != "XH6P6W" {
		t.Fatalf("sessionExclude=%v", ex)
	}
	// Config for the rotation attempt carries it as avoided, no preferred.
	s := defaultSettings()
	s.ServerPinAvoid = true
	hist := &ServerHistory{Salt: "dGVzdA==", Entries: []ServerEntryHx{{Code: "PINNED", State: "pinned", PinOrder: 1}}}
	cfg, err := buildCoreConfigOpts(s, "/tmp", coreAttemptOpts{sessionExclude: ex}, hist)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg["PreferredServerEntryHashes"]; ok {
		t.Fatal("preferred must be dropped on rotation attempt")
	}
	avoided, _ := cfg["AvoidedServerEntryHashes"].([]string)
	if !strings.Contains(strings.Join(avoided, ","), "XH6P6W") {
		t.Fatalf("avoided=%v missing XH6P6W", avoided)
	}
	// Success resets; different server resets counter.
	e2 := NewEngine(func(string) {}, func(EngineState) {}, func(error) {})
	e2.noteVerifyOutcome("AAAAAA", false)
	e2.noteVerifyOutcome("AAAAAA", false)
	e2.noteVerifyOutcome("AAAAAA", true)
	if got := e2.noteVerifyOutcome("AAAAAA", false); got != "" {
		t.Fatal("success must reset dead counter")
	}
	e2.noteVerifyOutcome("BBBBBB", false)
	if got := e2.noteVerifyOutcome("BBBBBB", false); got != "" {
		t.Fatal("different server must reset dead counter")
	}
	// Try-other works while connecting/verifying too (button visible
	// whenever a server is known and app not off).
	e3 := NewEngine(func(string) {}, func(EngineState) {}, func(error) {})
	e3.mu.Lock()
	e3.state = StateStarting
	e3.connected = ConnectedServerInfo{Code: "CCCCCC"}
	e3.mu.Unlock()
	if !e3.TryOtherServers() {
		t.Fatal("try-other while starting with known server should succeed")
	}
}
