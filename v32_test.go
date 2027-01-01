package main

import "testing"

// v32: Proxy-settings toggle + Host/Port/User/Pass must build the
// upstream proxy (v31 log: toggle wired to Remember, fields fed only
// external-SOCKS mode, core dialed directly and never connected).
func TestEffectiveUpstreamFromProxyFields(t *testing.T) {
	s := defaultSettings()
	s.UseUpstreamProxy = true
	s.Host, s.Port, s.Username, s.Password = "203.0.113.7", 8080, "user", "p@ss word"
	got, redacted, err := effectiveUpstreamProxy(s)
	if err != nil {
		t.Fatal(err)
	}
	if got != "http://user:p%40ss%20word@203.0.113.7:8080" {
		t.Errorf("effective = %q", got)
	}
	if redacted != "http://203.0.113.7:8080 (with credentials)" {
		t.Errorf("redacted = %q", redacted)
	}
	cfg, err := marshalCoreConfig(s, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !contains(string(cfg), `"UpstreamProxyURL": "http://user:p%40ss%20word@203.0.113.7:8080"`) {
		t.Errorf("core config missing upstream: %s", cfg)
	}
	// Toggle off + empty free-text = direct.
	s.UseUpstreamProxy = false
	if got, _, _ := effectiveUpstreamProxy(s); got != "" {
		t.Errorf("toggle off effective = %q", got)
	}
	// Free-text still wins.
	s.UpstreamProxyURL = "socks5://198.51.100.2:1080"
	if got, _, _ := effectiveUpstreamProxy(s); got != "socks5://198.51.100.2:1080" {
		t.Errorf("free-text effective = %q", got)
	}
}

func TestSaveLogKeysAllLanguages(t *testing.T) {
	for _, lang := range []string{"en", "fa", "ru", "zh", "es"} {
		for _, k := range []string{"save_log", "log_saved", "log_save_failed"} {
			if tr(lang, k) == k {
				t.Errorf("%s missing %s", lang, k)
			}
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
