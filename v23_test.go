package main

import "testing"

// Android MobileLibrary sets EstablishTunnelTimeoutSeconds=0 when
// absent (run indefinitely until connected); ConsoleClient does
// not, so the core 300s default killed the desktop core every
// 5 minutes and reset CDN scan progress (v22 log).
func TestCoreConfigNoEstablishTimeout(t *testing.T) {
	cfg, err := buildCoreConfig(defaultSettings(), "/tmp")
	if err != nil {
		t.Fatal(err)
	}
	if cfg["EstablishTunnelTimeoutSeconds"] != 0 {
		t.Fatalf("EstablishTunnelTimeoutSeconds = %v, want 0 (Android MobileLibrary default)", cfg["EstablishTunnelTimeoutSeconds"])
	}
}
