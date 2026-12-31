package main

import (
	"os"
	"strings"
	"testing"
)

// v24: the connecting/connected gradient wash must paint on every
// tab (Stats/Options/Logs too), not only Home.
func TestWashAllTabs(t *testing.T) {
	src, err := os.ReadFile("gui.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	if strings.Contains(s, "status != StateOff && u.tab == 0") {
		t.Error("wash still restricted to Home tab")
	}
	if !strings.Contains(s, "if status != StateOff {") {
		t.Error("wash condition missing")
	}
	// Clip still popped immediately (v7 regression guard companion).
	if strings.Contains(s, "defer clip.") {
		t.Error("deferred clip in gui.go")
	}
}

// v24: "Try other servers" config — session-excluded codes become
// avoided, pinned/manual preferred priority is ignored, salt kept.
func TestTryOtherServersConfig(t *testing.T) {
	s := defaultSettings()
	s.ServerPinAvoid = true
	s.PreferredHashes = "MANUAL"
	hist := &ServerHistory{Salt: "dGVzdA==", Entries: []ServerEntryHx{
		{Code: "PINNED", State: "pinned", PinOrder: 1},
		{Code: "AVOID1", State: "avoided"},
	}}
	cfg, err := buildCoreConfigOpts(s, "/tmp", coreAttemptOpts{
		sessionExclude: []string{"CURRNT", "SKIP01"},
	}, hist)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg["PreferredServerEntryHashes"]; ok {
		t.Fatalf("preferred must be ignored for try-other attempt, got %v", cfg["PreferredServerEntryHashes"])
	}
	avoided, _ := cfg["AvoidedServerEntryHashes"].([]string)
	joined := strings.Join(avoided, ",")
	for _, want := range []string{"CURRNT", "SKIP01", "AVOID1"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("avoided %v missing %s", avoided, want)
		}
	}
	if cfg["ServerPreferenceHashSalt"] != "dGVzdA==" {
		t.Fatalf("salt = %v, want history salt", cfg["ServerPreferenceHashSalt"])
	}
	// Without session exclusion, pinned priority returns (Android).
	cfg2, err := buildCoreConfigOpts(s, "/tmp", coreAttemptOpts{}, hist)
	if err != nil {
		t.Fatal(err)
	}
	pref, _ := cfg2["PreferredServerEntryHashes"].([]string)
	if len(pref) == 0 || pref[0] != "PINNED" {
		t.Fatalf("normal preferred = %v, want PINNED first", pref)
	}
}

// v24: each press excludes the then-current server, accumulating the
// skipped batch; not-connected presses are no-ops.
func TestTryOtherServersAccumulates(t *testing.T) {
	e := NewEngine(func(string) {}, func(EngineState) {}, func(error) {})
	if e.TryOtherServers() {
		t.Fatal("try-other while off must be a no-op")
	}
	e.mu.Lock()
	e.state = StateOn
	e.connected = ConnectedServerInfo{Code: "AAAAAA"}
	e.mu.Unlock()
	if !e.TryOtherServers() {
		t.Fatal("first press should succeed")
	}
	select {
	case <-e.restartReq:
	default:
		t.Fatal("restart not signalled")
	}
	// Simulate landing on the next server and pressing again.
	e.mu.Lock()
	e.state = StateOn
	e.connected = ConnectedServerInfo{Code: "BBBBBB"}
	e.mu.Unlock()
	if !e.TryOtherServers() {
		t.Fatal("second press should succeed")
	}
	got := e.sessionExcluded()
	if len(got) != 2 || got[0] != "AAAAAA" || got[1] != "BBBBBB" {
		t.Fatalf("sessionExclude = %v, want [AAAAAA BBBBBB]", got)
	}
	if tr("fa", "try_other_servers") == "" || tr("en", "try_other_servers") == "" {
		t.Fatal("try_other_servers i18n missing")
	}
}
