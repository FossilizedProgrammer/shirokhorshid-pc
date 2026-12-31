package main

import "testing"

// v16 parity checklist vs Android TunnelManager.buildTunnelCoreConfig
// (field-by-field, 2026-12-30): every field Android sets for the main
// tunnel must be present in the desktop config with the same value
// source. Android-only fields with no desktop equivalent:
// UpgradeDownloadURLs/EnableUpgradeDownload (in-app upgrade),
// ClientFeatures/DeviceLocation (coarse location, unsafe-traffic
// alerts), Migrate* (Android storage migration), TunnelWholeDevice
// and EstablishTunnelTimeoutSeconds (temporary upgrade tunnel only).
// Inproxy broker specs are NOT set by Android or present in the APK:
// they arrive via server tactics, hence "no broker specs" when
// tactics cannot be fetched under heavy filtering.
func TestV16ConfigParityChecklist(t *testing.T) {
	s := defaultSettings()
	cfg, err := buildCoreConfig(s, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{
		"ClientVersion", "PropagationChannelId", "SponsorId",
		"RemoteServerListURLs", "ObfuscatedServerListRootURLs",
		"RemoteServerListSignaturePublicKey",
		"ServerEntrySignaturePublicKey", "ExchangeObfuscationKey",
		"EmitDiagnosticNotices", "EmitDiagnosticNetworkParameters",
		"AdditionalParameters", "EgressRegion", "EmitServerAlerts",
		"DNSResolverAlternateServers", "EmitBytesTransferred",
		"FrontedMeekDialOverrides",
		"FrontedMeekDialOverridesProbability",
		"FrontedMeekCDNScanUseBuiltInSpec",
		"AggressiveEstablishment", "ConnectionWorkerPoolSize",
		"ConnectionWorkerPoolMaxSize",
	} {
		if _, ok := cfg[k]; !ok {
			t.Errorf("missing Android config field %s", k)
		}
	}
	// AdditionalParameters is empty in the official APK (dex-verified).
	if cfg["AdditionalParameters"] != "" {
		t.Errorf("AdditionalParameters = %v, want empty like APK", cfg["AdditionalParameters"])
	}
	// Auto mode: no LimitTunnelProtocols, tactics decide (Android).
	if _, ok := cfg["LimitTunnelProtocols"]; ok {
		t.Error("auto mode must not limit protocols")
	}
	if _, ok := cfg["DisableTactics"]; ok {
		t.Error("auto mode must not disable tactics by default")
	}
}
