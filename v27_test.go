package main

import (
	"os"
	"path/filepath"
	"testing"
)

// v27: a saved core path pointing at our own extraction dir must not
// keep an old (possibly incompatible) binary alive; the bundled
// engine replaces it.
func TestStaleExtractedCoreReplaced(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("APPDATA", home)
	binDir := filepath.Join(configDir(), "bin")
	if err := os.MkdirAll(binDir, 0o700); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(binDir, "psiphon-tunnel-core")
	if err := os.WriteFile(stale, []byte("old-core"), 0o700); err != nil {
		t.Fatal(err)
	}
	embedded := []byte("new-core")
	got, err := resolveBinary(stale, "psiphon-tunnel-core", embedded)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != string(embedded) {
		t.Fatalf("stale core not replaced: %q", b)
	}
	// A genuinely custom path elsewhere is still honored.
	custom := filepath.Join(home, "my-core")
	if err := os.WriteFile(custom, []byte("custom"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err = resolveBinary(custom, "psiphon-tunnel-core", embedded)
	if err != nil || got != custom {
		t.Fatalf("custom core path not honored: %q %v", got, err)
	}
}

// v27: disable-timeouts applies in every protocol mode, Direct included.
func TestDisableTimeoutsAllModes(t *testing.T) {
	for _, mode := range []string{"auto", "direct", "cdn_fronting", "conduit"} {
		s := defaultSettings()
		s.Protocol = mode
		s.DisableTimeouts = true
		cfg, err := buildCoreConfig(s, t.TempDir())
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if cfg["NetworkLatencyMultiplierLambda"] != 0.1 {
			t.Errorf("%s: lambda = %v, want 0.1", mode, cfg["NetworkLatencyMultiplierLambda"])
		}
		s.DisableTimeouts = false
		cfg, err = buildCoreConfig(s, t.TempDir())
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if _, ok := cfg["NetworkLatencyMultiplierLambda"]; ok {
			t.Errorf("%s: lambda set while disable-timeouts off", mode)
		}
	}
}
