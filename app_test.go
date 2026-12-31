package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestZeptunTOML(t *testing.T) {
	s := defaultSettings()
	out := renderZeptunTOML(s, "1.2.3.4", 1080, "u", `p"\x`)
	for _, want := range []string{`preset = "desktop"`, `server = "1.2.3.4:1080"`,
		`password = "p\"\\x"`, "auto_route = true", `"1.2.3.4/32"`, `"192.168.0.0/16"`} {
		if !strings.Contains(out, want) {
			t.Errorf("TOML missing %q\n%s", want, out)
		}
	}
	out = renderZeptunTOML(s, "127.0.0.1", 1080, "", "")
	if strings.Contains(out, "username") || strings.Contains(out, "127.0.0.1/32") {
		t.Errorf("unexpected auth/loopback exclude:\n%s", out)
	}
}

func TestCoreConfigAuto(t *testing.T) {
	s := defaultSettings()
	s.SponsorID, s.PropagationChannelID = "SP", "CH"
	s.RemoteServerListURLs = "https://example.com/list"
	s.RemoteSigPublicKey = "KEY"
	cfg, err := buildCoreConfig(s, "/tmp/data")
	if err != nil {
		t.Fatal(err)
	}
	if cfg["SponsorId"] != "SP" || cfg["PropagationChannelId"] != "CH" {
		t.Errorf("ids not mapped: %v", cfg)
	}
	if _, ok := cfg["LimitTunnelProtocols"]; ok {
		t.Error("auto mode must not limit protocols")
	}
	if cfg["FrontedMeekCDNScanUseBuiltInSpec"] != true {
		t.Error("CDN fronting built-in spec expected in auto")
	}
	if _, err := json.Marshal(cfg); err != nil {
		t.Fatal(err)
	}
	if m := s.missingCoreRequirements(); len(m) != 0 {
		t.Errorf("expected complete, missing %v", m)
	}
}

func TestCoreConfigForkExtras(t *testing.T) {
	s := defaultSettings()
	s.Protocol = "conduit"
	s.ConduitMode = "shirokhorshid"
	s.CompartmentID = "comp-1"
	s.BeastMode, s.BeastWorkers = true, 42
	s.DisableTimeouts = true
	s.ShareLAN, s.ShareSocksPort, s.ShareUsername, s.SharePassword = true, 11080, "lan", "pw"
	s.ServerPinAvoid, s.PreferredHashes, s.AvoidedHashes = true, "aaa,bbb", "ccc"
	cfg, _ := buildCoreConfig(s, "/tmp/data")
	if cfg["InproxyClientPersonalCompartmentID"] != "comp-1" {
		t.Error("compartment not mapped")
	}
	if cfg["ConnectionWorkerPoolSize"] != 42 || // Android range 10..250
		cfg["AggressiveEstablishment"] != true {
		t.Error("beast mode not mapped")
	}
	if cfg["NetworkLatencyMultiplierLambda"] != 0.1 {
		t.Error("disable timeouts not mapped")
	}
	if cfg["ListenInterface"] != "any" || cfg["LocalSocksProxyPort"] != 11080 ||
		cfg["LocalProxyUsername"] != "lan" {
		t.Error("LAN sharing not mapped")
	}
	if cfg["ServerPreferenceHashSalt"] == "" || cfg["ServerPreferenceHashSalt"] == nil {
		t.Error("pin/avoid salt not generated")
	}
	protos, _ := cfg["LimitTunnelProtocols"].([]string)
	if len(protos) != len(presetConduit) {
		t.Errorf("conduit preset wrong: %v", protos)
	}
}

func TestMissingRequirements(t *testing.T) {
	// Defaults carry the public Psiphon fallback identity: one-click ready.
	if m := defaultSettings().missingCoreRequirements(); len(m) != 0 {
		t.Errorf("defaults should be connect-ready, missing %v", m)
	}
	s := defaultSettings()
	s.SponsorID, s.PropagationChannelID, s.RemoteServerListURLs = "", "", ""
	m := s.missingCoreRequirements()
	joined := strings.Join(m, ";")
	for _, want := range []string{"SponsorId", "PropagationChannelId"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %q", want, joined)
		}
	}
}

func TestParseNotice(t *testing.T) {
	n, ok := parseNotice(`{"data":{"count":1},"noticeType":"Tunnels"}`)
	if !ok || n.NoticeType != "Tunnels" || n.Data["count"] != float64(1) {
		t.Errorf("bad notice parse: %+v %v", n, ok)
	}
	if _, ok := parseNotice("not json"); ok {
		t.Error("non-json accepted")
	}
}

func TestValidate(t *testing.T) {
	s := defaultSettings()
	s.Mode = "external_socks"
	if errs := s.validate(); len(errs) != 0 {
		t.Errorf("default external should validate: %v", errs)
	}
	s.Port = 70000
	if len(s.validate()) == 0 {
		t.Error("bad port accepted")
	}
}

// v4 crash fix: helper must stop its child when stdin closes (disconnect),
// and pkexec auth failures must map to a user-facing error, never exit.
func TestZeptunHelperStopsOnStdinEOF(t *testing.T) {
	dir := t.TempDir()
	script := dir + "/fake-zeptun"
	cfg := dir + "/zeptun.toml"
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho fake zeptun up\ntrap 'exit 0' TERM\nwhile true; do sleep 1; done\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte("# test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdinR, stdinW := io.Pipe()
	var out bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- runZeptunHelper(script, cfg, stdinR, &out) }()
	time.Sleep(500 * time.Millisecond)
	_ = stdinW.Close()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("helper exit = %d, want 0; out=%s", code, out.String())
		}
		if !strings.Contains(out.String(), "helper: zeptun started") {
			t.Errorf("missing ready line: %s", out.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("helper did not stop on stdin EOF")
	}
}

func TestMapZeptunExit(t *testing.T) {
	if mapZeptunExit(nil) != nil {
		t.Error("nil should stay nil")
	}
	// Non-pkexec errors pass through unchanged.
	err := mapZeptunExit(os.ErrNotExist)
	if err != os.ErrNotExist {
		t.Errorf("passthrough broken: %v", err)
	}
}

func TestEmbeddedDefaultsMigration(t *testing.T) {
	// v2-style settings file: identity fields persisted as empty strings.
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg := filepath.Join(dir, "shir-o-khorshid")
	if err := os.MkdirAll(cfg, 0o700); err != nil {
		t.Fatal(err)
	}
	old := `{"language":"fa","mode":"psiphon","sponsor_id":"","propagation_channel_id":"","remote_server_list_urls":"","remote_server_list_sig_key":"","server_entry_sig_key":"","client_version":""}`
	if err := os.WriteFile(filepath.Join(cfg, "settings.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s := loadSettings()
	if m := s.missingCoreRequirements(); len(m) != 0 {
		t.Errorf("migrated settings not connect-ready, missing %v", m)
	}
	if s.SponsorID != "07D1ACD69B3AC7A2" || s.PropagationChannelID != "EE0B7486ACAE75AA" {
		t.Errorf("public defaults not applied: %q %q", s.SponsorID, s.PropagationChannelID)
	}
	// Saving heals the file on disk too.
	if err := saveSettings(s); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(cfg, "settings.json"))
	if strings.Contains(string(data), `"sponsor_id": ""`) {
		t.Errorf("empty sponsor_id persisted again:\n%s", data)
	}
	// Custom non-empty values are never overwritten.
	c := Settings{SponsorID: "CUSTOMSPONSOR123", PropagationChannelID: "CUSTOMCHANNEL123",
		RemoteServerListURLs: "https://example.com/list", RemoteSigPublicKey: "K"}
	c.applyEmbeddedDefaults()
	if c.SponsorID != "CUSTOMSPONSOR123" || c.RemoteServerListURLs != "https://example.com/list" {
		t.Errorf("custom values overwritten: %+v", c)
	}
	// Fresh install (no file) is connect-ready.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if m := loadSettings().missingCoreRequirements(); len(m) != 0 {
		t.Errorf("fresh settings missing %v", m)
	}
}

func TestLanguageDefaultEnglish(t *testing.T) {
	// Fresh install: English.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if got := loadSettings().Language; got != "en" {
		t.Errorf("fresh language = %q, want en", got)
	}
	// Migrated <=v4 file (fa was the old unchosen default): English.
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg := filepath.Join(dir, "shir-o-khorshid")
	_ = os.MkdirAll(cfg, 0o700)
	_ = os.WriteFile(filepath.Join(cfg, "settings.json"),
		[]byte(`{"language":"fa","mode":"psiphon"}`), 0o600)
	if got := loadSettings().Language; got != "en" {
		t.Errorf("migrated language = %q, want en", got)
	}
	// Explicitly chosen Persian persists.
	s := loadSettings()
	s.Language, s.LanguageChosen = "fa", true
	if err := saveSettings(s); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings().Language; got != "fa" {
		t.Errorf("chosen language = %q, want fa", got)
	}
}

func TestTunnelModeProxyOnly(t *testing.T) {
	if defaultSettings().ProxyOnly() {
		t.Error("default tunnel mode must be VPN")
	}
	// Proxy-only engine run with a fake core: no elevation, no zeptun.
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	fake := filepath.Join(dir, "fake-core.sh")
	script := "#!/bin/sh\n" +
		"echo '{\"data\":{\"port\":11080},\"noticeType\":\"ListeningSocksProxyPort\"}'\n" +
		"echo '{\"data\":{\"count\":1},\"noticeType\":\"Tunnels\"}'\n" +
		"sleep 30\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	s := defaultSettings()
	s.TunnelMode = "proxy"
	s.DisableVerify = true // fake core has no real proxy; verify tested separately
	s.CorePath = fake
	s.ZeptunPath = filepath.Join(dir, "zeptun-must-not-run")
	var logs []string
	var mu sync.Mutex
	eng := NewEngine(func(l string) { mu.Lock(); logs = append(logs, l); mu.Unlock() },
		func(EngineState) {}, func(err error) { t.Errorf("engine error: %v", err) })
	if err := eng.Start(s); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for eng.State() != StateOn && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if eng.State() != StateOn {
		t.Fatalf("proxy mode did not reach On; logs=%v", logs)
	}
	mu.Lock()
	joined := strings.Join(logs, "\n")
	mu.Unlock()
	if !strings.Contains(joined, "proxy-only mode: no TUN") ||
		!strings.Contains(joined, "proxy ready: SOCKS5 127.0.0.1:11080") {
		t.Errorf("unexpected logs:\n%s", joined)
	}
	if strings.Contains(joined, "zeptun") && strings.Contains(joined, "must-not-run") {
		t.Errorf("zeptun launched in proxy mode:\n%s", joined)
	}
	eng.Stop()
	// Persistence round-trip.
	if err := saveSettings(s); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings(); !got.ProxyOnly() {
		t.Errorf("tunnel mode not persisted: %q", got.TunnelMode)
	}
}

// v6: RemoteServerListURLs/ObfuscatedServerListRootURLs must marshal as
// parameters.TransferURL objects with base64-encoded URL fields, or core
// LoadConfig fails: "cannot unmarshal string into Go struct field
// Config.RemoteServerListURLs of type parameters.TransferURL".
func TestTransferURLConfigShape(t *testing.T) {
	s := defaultSettings()
	s.ObfuscatedServerListURLs = "https://example.com/osl/,https://example.org/osl/"
	data, err := marshalCoreConfig(s, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]json.RawMessage
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"RemoteServerListURLs", "ObfuscatedServerListRootURLs"} {
		var objs []map[string]any
		if err := json.Unmarshal(cfg[key], &objs); err != nil {
			t.Fatalf("%s is not an array of objects: %v (%s)", key, err, cfg[key])
		}
		if len(objs) == 0 {
			t.Fatalf("%s empty", key)
		}
		for _, o := range objs {
			u, _ := o["URL"].(string)
			dec, err := base64.StdEncoding.DecodeString(u)
			if err != nil || !strings.HasPrefix(string(dec), "https://") {
				t.Errorf("%s URL %q not base64 https: %v %q", key, u, err, dec)
			}
		}
	}
	if s.SponsorID != "07D1ACD69B3AC7A2" {
		t.Errorf("default SponsorId = %q", s.SponsorID)
	}
	// Android-shaped input (base64 URL objects) passes through unchanged;
	// plain-string JSON array gets encoded.
	android := `[{"URL":"` + base64.StdEncoding.EncodeToString([]byte("https://example.com/list")) + `","OnlyAfterAttempts":2}]`
	got := parseTransferURLs(android)
	if len(got) != 1 || got[0].OnlyAfterAttempts != 2 ||
		got[0].URL != base64.StdEncoding.EncodeToString([]byte("https://example.com/list")) {
		t.Errorf("android shape mangled: %+v", got)
	}
	got = parseTransferURLs(`["https://example.com/a"]`)
	if len(got) != 1 || got[0].URL != base64.StdEncoding.EncodeToString([]byte("https://example.com/a")) {
		t.Errorf("string array not encoded: %+v", got)
	}
	if parseTransferURLs("") != nil {
		t.Error("empty should be nil")
	}
}

// v6: settings with the old public placeholder SponsorId upgrade to the
// owner-supplied one; explicit custom values are preserved.
func TestSponsorMigration(t *testing.T) {
	old := Settings{SponsorID: "FFFFFFFFFFFFFFFF"}
	old.applyEmbeddedDefaults()
	if old.SponsorID != "07D1ACD69B3AC7A2" {
		t.Errorf("placeholder not upgraded: %q", old.SponsorID)
	}
	custom := Settings{SponsorID: "CUSTOMSPONSOR123"}
	custom.applyEmbeddedDefaults()
	if custom.SponsorID != "CUSTOMSPONSOR123" {
		t.Errorf("custom sponsor overwritten: %q", custom.SponsorID)
	}
}

func TestLogsText(t *testing.T) {
	if got := logsText([]string{"a", "b"}); got != "a\nb" {
		t.Errorf("logsText = %q", got)
	}
	if got := logsText(nil); got != "" {
		t.Errorf("logsText(nil) = %q", got)
	}
}

// v6: Vibrate removed from desktop; old settings files containing
// notify_vibrate load fine and the field is dropped on save.
func TestVibrateRemovedTolerated(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg := filepath.Join(dir, "shir-o-khorshid")
	_ = os.MkdirAll(cfg, 0o700)
	_ = os.WriteFile(filepath.Join(cfg, "settings.json"),
		[]byte(`{"language":"en","notify_vibrate":true,"wifi_only":true}`), 0o600)
	s := loadSettings()
	if err := saveSettings(s); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(cfg, "settings.json"))
	if strings.Contains(string(data), "vibrate") || strings.Contains(string(data), "wifi_only") {
		t.Errorf("notify_vibrate persisted:\n%s", data)
	}
}
