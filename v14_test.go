package main

import "testing"

// Android slider stops/steps: 10/30/100/250, steps 1/5/10.
func TestBeastSliderMappingV14(t *testing.T) {
	cases := map[int]int{0: 10, 100: 30, 200: 100, 300: 250, 50: 20, 150: 65, 250: 180}
	for progress, want := range cases {
		if got := beastProgressToValue(progress); got != want {
			t.Errorf("progress %d = %d, want %d", progress, got, want)
		}
	}
	for _, v := range []int{10, 30, 100, 250} {
		if got := beastProgressToValue(beastValueToProgress(v)); got != v {
			t.Errorf("roundtrip %d = %d", v, got)
		}
	}
	if clampBeastWorkers(1) != 10 || clampBeastWorkers(999) != 250 {
		t.Fatal("clamp wrong")
	}
}

// Disable-timeouts is re-read from persisted settings before every
// attempt: toggling between attempts changes the generated config.
func TestDisableTimeoutsRereadPerAttemptV14(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := defaultSettings()
	s.DisableTimeouts = false
	if err := saveSettings(s); err != nil {
		t.Fatal(err)
	}
	cfg, _ := buildCoreConfig(settingsForAttempt(s), t.TempDir())
	if _, ok := cfg["NetworkLatencyMultiplierLambda"]; ok {
		t.Fatal("lambda set while disable-timeouts off")
	}
	// User toggles it on in Options (persisted immediately).
	s.DisableTimeouts = true
	if err := saveSettings(s); err != nil {
		t.Fatal(err)
	}
	// Next attempt uses the stale in-memory snapshot s2 (off) but must
	// pick up the persisted choice.
	s2 := defaultSettings()
	s2.DisableTimeouts = false
	cfg, _ = buildCoreConfig(settingsForAttempt(s2), t.TempDir())
	if cfg["NetworkLatencyMultiplierLambda"] != 0.1 {
		t.Fatalf("lambda = %v, want 0.1 after toggle", cfg["NetworkLatencyMultiplierLambda"])
	}
	// And toggling back off is honored on the following attempt.
	s.DisableTimeouts = false
	_ = saveSettings(s)
	cfg, _ = buildCoreConfig(settingsForAttempt(s2), t.TempDir())
	if _, ok := cfg["NetworkLatencyMultiplierLambda"]; ok {
		t.Fatal("lambda still set after toggling off")
	}
}

func TestAvailableRegionsV14(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if got := availableRegionCodes(); len(got) < 20 || got[0] != "" {
		t.Fatalf("fallback regions wrong: %v", got)
	}
	saveAvailableRegions([]string{"US", "CH", "US", "JP"})
	got := availableRegionCodes()
	if len(got) != 4 || got[1] != "US" || got[2] != "CH" {
		t.Fatalf("core regions = %v", got)
	}
}
