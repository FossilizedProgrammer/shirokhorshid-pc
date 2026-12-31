package main

import "testing"

// v17: CDN fronting config must exactly match Android
// TunnelManager.makeCdnFrontingDialOverrides/putCdnFrontingConfig:
// Fastly pypi.org overrides first, then 9 Akamai edge IPs, probability
// 1.0, built-in scan spec on, no user scan spec by default.
func TestV17CDNFrontingParity(t *testing.T) {
	s := defaultSettings()
	cfg, err := buildCoreConfig(s, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if cfg["FrontedMeekDialOverridesProbability"] != 1.0 {
		t.Error("probability")
	}
	if cfg["FrontedMeekCDNScanUseBuiltInSpec"] != true {
		t.Error("built-in scan spec")
	}
	if _, ok := cfg["FrontedMeekCDNScanSpec"]; ok {
		t.Error("user scan spec must be absent by default")
	}
	ov, ok := cfg["FrontedMeekDialOverrides"].([]map[string]any)
	if !ok || len(ov) != 11 {
		t.Fatalf("overrides = %v", cfg["FrontedMeekDialOverrides"])
	}
	if ov[0]["OverrideID"] != "fastly-provider" || ov[1]["OverrideID"] != "fastly-address" {
		t.Error("fastly overrides must come first (pypi.org path Android used)")
	}
	for _, o := range ov[:2] {
		if o["SNIServerName"] != "pypi.org" {
			t.Error("fastly SNI")
		}
	}
	if ov[2]["OverrideID"] != "edge-a-1" || ov[10]["OverrideID"] != "edge-original" {
		t.Error("edge override order")
	}
}
