package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestV13EmbeddedDefaultsMatchAPK(t *testing.T) {
	d := defaultSettings()
	if d.SponsorID != embeddedSponsorID || d.PropagationChannelID != embeddedPropagationChannelID {
		t.Fatal("identity defaults not APK values")
	}
	if d.ClientVersion != "453" || d.CompartmentID == "" || d.ExchangeObfuscationKey == "" {
		t.Fatal("client version/compartment/exchange missing")
	}
	if got := parseTransferURLs(d.RemoteServerListURLs); len(got) != 25 {
		t.Fatalf("remote urls = %d, want 25", len(got))
	}
	if got := parseTransferURLs(d.ObfuscatedServerListURLs); len(got) != 25 {
		t.Fatalf("osl urls = %d, want 25", len(got))
	}
}

func TestV13MigrationFromPreAPKDefaults(t *testing.T) {
	s := Settings{
		SponsorID: "1BC527D3D09985CF", PropagationChannelID: "92AACC5BABE0944C",
		ClientVersion:        "100",
		RemoteServerListURLs: "https://s3.amazonaws.com//psiphon/web/mjr4-p23r-puwl/server_list_compressed",
	}
	s.applyEmbeddedDefaults()
	d := defaultSettings()
	if s.SponsorID != d.SponsorID || s.PropagationChannelID != d.PropagationChannelID ||
		s.RemoteServerListURLs != d.RemoteServerListURLs || s.ObfuscatedServerListURLs != d.ObfuscatedServerListURLs ||
		s.CompartmentID != d.CompartmentID || s.ExchangeObfuscationKey != d.ExchangeObfuscationKey {
		t.Fatal("pre-APK defaults did not migrate")
	}
	custom := Settings{SponsorID: "AAAAAAAAAAAAAAAA", PropagationChannelID: "BBBBBBBBBBBBBBBB",
		RemoteServerListURLs: "https://example.com/list", CompartmentID: "custom"}
	custom.applyEmbeddedDefaults()
	if custom.SponsorID != "AAAAAAAAAAAAAAAA" || custom.CompartmentID != "custom" ||
		custom.RemoteServerListURLs != "https://example.com/list" {
		t.Fatal("custom values not preserved")
	}
}

func TestV13EmbeddedServerList(t *testing.T) {
	zr, err := gzip.NewReader(bytes.NewReader(embeddedServerEntriesGz))
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2447 {
		t.Fatalf("entries = %d, want 2447", len(lines))
	}
}

func TestV13CoreConfigContainsEmbeddedValues(t *testing.T) {
	s := defaultSettings()
	s.Protocol = "conduit"
	data, err := marshalCoreConfig(s, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["SponsorId"] != embeddedSponsorID || cfg["PropagationChannelId"] != embeddedPropagationChannelID {
		t.Fatal("config identity mismatch")
	}
	if cfg["ExchangeObfuscationKey"] != embeddedExchangeObfKey {
		t.Fatal("config exchange key mismatch")
	}
	if cfg["InproxyClientPersonalCompartmentID"] != embeddedCompartmentID {
		t.Fatal("config compartment mismatch")
	}
	if urls, ok := cfg["ObfuscatedServerListRootURLs"].([]any); !ok || len(urls) != 25 {
		t.Fatal("config OSL urls mismatch")
	}
}
