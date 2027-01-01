package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Settings mirrors v1 plus the Shir o Khorshid fork extras that map to
// psiphon-tunnel-core config fields (see core.go).
type Settings struct {
	Language string `json:"language"` // en (default) | fa | ru | zh | es
	// LanguageChosen marks an explicit user pick in Options > Language.
	// Settings files from <=v4 defaulted to fa without the user choosing,
	// so without this marker the language migrates to the en default.
	LanguageChosen bool   `json:"language_chosen,omitempty"`
	Mode           string `json:"mode"`        // psiphon | external_socks
	TunnelMode     string `json:"tunnel_mode"` // vpn (default, system-wide zeptun TUN) | proxy (local SOCKS5/HTTP only)

	// External SOCKS5 (mode=external_socks)
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	Remember bool   `json:"remember_password"`

	// zeptun
	MTU          int    `json:"mtu"`
	UDPMode      string `json:"udp_mode"` // udp | tcp
	DNSHijack    bool   `json:"dns_hijack"`
	StrictRoute  bool   `json:"strict_route"`
	ExcludeLAN   bool   `json:"exclude_lan"`
	ZeptunPath   string `json:"zeptun_path"` // empty = embedded
	MinimizeTray bool   `json:"minimize_to_tray"`

	// Psiphon core identity / server-list bootstrap.
	// These are EMPTY in the public Android repo (EmbeddedValues stub) and
	// must be supplied by the build owner; see README. Nothing is invented.
	CorePath                 string `json:"core_path"` // empty = embedded
	ClientVersion            string `json:"client_version"`
	SponsorID                string `json:"sponsor_id"`
	PropagationChannelID     string `json:"propagation_channel_id"`
	RemoteServerListURLs     string `json:"remote_server_list_urls"`     // JSON array or comma list
	ObfuscatedServerListURLs string `json:"obfuscated_server_list_urls"` // JSON array or comma list
	RemoteSigPublicKey       string `json:"remote_server_list_sig_key"`
	ServerEntrySigPublicKey  string `json:"server_entry_sig_key"`
	ExchangeObfuscationKey   string `json:"exchange_obfuscation_key"`
	EmbeddedServerListFile   string `json:"embedded_server_list_file"` // passed as -serverList
	AdditionalParameters     string `json:"additional_parameters"`

	// Fork extras
	Region          string `json:"region"`           // EgressRegion, "" = best
	Protocol        string `json:"protocol"`         // auto|conduit|cdn_fronting|direct|custom
	CustomProtocols string `json:"custom_protocols"` // comma list
	BeastMode       bool   `json:"beast_mode"`
	BeastWorkers    int    `json:"beast_workers"`
	DisableTimeouts bool   `json:"disable_timeouts"`
	ConduitMode     string `json:"conduit_mode"` // auto|public|shirokhorshid
	// ConduitTimeoutSeconds: Android conduit fallback timeout (default
	// 180). In Conduit+Auto, if the tunnel is not up within this time,
	// the compartment is dropped and the tunnel restarts on public
	// conduits (TunnelManager.startConduitFallbackTimerIfNeeded).
	ConduitTimeoutSeconds int    `json:"conduit_timeout_seconds"`
	CompartmentID         string `json:"conduit_compartment_id"`
	GeoIPPath             string `json:"geoip_path"`
	RejectCensored        bool   `json:"reject_censored_proxies"`
	CDNCustomIPs          string `json:"cdn_custom_ips"`
	CDNCustomSNI          string `json:"cdn_custom_sni"`
	ShareLAN              bool   `json:"share_proxy_on_network"`
	ShareSocksPort        int    `json:"share_socks_port"`
	ShareHTTPPort         int    `json:"share_http_port"`
	ShareUsername         string `json:"share_username"`
	SharePassword         string `json:"share_password,omitempty"`
	ServerPinAvoid        bool   `json:"server_pin_avoid"`
	// PinAvoidChosen marks an explicit user toggle. Android always
	// enables server preferences for the main tunnel, so settings files
	// from <=v8 (where pin/avoid defaulted off, unchosen) migrate to on.
	PinAvoidChosen   bool   `json:"server_pin_avoid_chosen,omitempty"`
	PreferredHashes  string `json:"preferred_server_hashes"` // comma list
	AvoidedHashes    string `json:"avoided_server_hashes"`
	PreferenceSalt   string `json:"server_preference_salt"` // base64; generated if empty+pin/avoid
	UpstreamProxyURL string `json:"upstream_proxy_url"`
	// UseUpstreamProxy is the Proxy-settings toggle ("Connect
	// through an HTTP Proxy", like the reference Android app):
	// when on and the free-text field is empty, the upstream is
	// built from Host/Port/Username/Password. UpstreamChosen
	// marks an explicit toggle so the <=v31 migration below
	// (toggle was wired to Remember) runs only once.
	UseUpstreamProxy bool `json:"use_upstream_proxy,omitempty"`
	UpstreamChosen   bool `json:"use_upstream_proxy_chosen,omitempty"`
	NotifySound      bool `json:"notify_sound"`
	// Connectivity verification: connection only counts as successful
	// when these sites really load through the tunnel (filtering can let
	// a VPN connect while nothing works). Comma list of hosts.
	VerifyTargets  string `json:"verify_targets"`
	DisableVerify  bool   `json:"disable_verify"`
	MalAware       bool   `json:"malaware_alerts"`
	NFCBump        bool   `json:"nfc_bump"`
	LocalSocksPort int    `json:"local_socks_port"`
	LocalHTTPPort  int    `json:"local_http_port"`
}

func defaultSettings() Settings {
	return Settings{
		Language: "en", Mode: "psiphon", TunnelMode: "vpn",
		Host: "127.0.0.1", Port: 1080,
		MTU: 8500, UDPMode: "udp", DNSHijack: true, ExcludeLAN: true, MinimizeTray: true,
		// EmbeddedValues extracted from the official public Android
		// APK v2026.12.28-9a55795 with the owner's authorization
		// (2026-12-30); see embedded_values.go. Bootstrap now matches
		// Android exactly, including OSL roots, exchange key, conduit
		// compartment and the embedded server entry list.
		ClientVersion:            embeddedClientVersion,
		SponsorID:                embeddedSponsorID,
		PropagationChannelID:     embeddedPropagationChannelID,
		RemoteServerListURLs:     embeddedRemoteServerListURLs,
		ObfuscatedServerListURLs: embeddedObfuscatedURLs,
		ExchangeObfuscationKey:   embeddedExchangeObfKey,
		CompartmentID:            embeddedCompartmentID,
		RemoteSigPublicKey:       "MIICIDANBgkqhkiG9w0BAQEFAAOCAg0AMIICCAKCAgEAt7Ls+/39r+T6zNW7GiVpJfzq/xvL9SBH5rIFnk0RXYEYavax3WS6HOD35eTAqn8AniOwiH+DOkvgSKF2caqk/y1dfq47Pdymtwzp9ikpB1C5OfAysXzBiwVJlCdajBKvBZDerV1cMvRzCKvKwRmvDmHgphQQ7WfXIGbRbmmk6opMBh3roE42KcotLFtqp0RRwLtcBRNtCdsrVsjiI1Lqz/lH+T61sGjSjQ3CHMuZYSQJZo/KrvzgQXpkaCTdbObxHqb6/+i1qaVOfEsvjoiyzTxJADvSytVtcTjijhPEV6XskJVHE1Zgl+7rATr/pDQkw6DPCNBS1+Y6fy7GstZALQXwEDN/qhQI9kWkHijT8ns+i1vGg00Mk/6J75arLhqcodWsdeG/M/moWgqQAnlZAGVtJI1OgeF5fsPpXu4kctOfuZlGjVZXQNW34aOzm8r8S0eVZitPlbhcPiR4gT/aSMz/wd8lZlzZYsje/Jr8u/YtlwjjreZrGRmG8KMOzukV3lLmMppXFMvl4bxv6YFEmIuTsOhbLTwFgh7KYNjodLj/LsqRVfwz31PgWQFTEPICV7GCvgVlPRxnofqKSjgTWI4mxDhBpVcATvaoBl1L/6WLbFvBsoAUBItWwctO2xalKxF5szhGm8lccoc5MZr8kfE0uxMgsxz4er68iCID+rsCAQM=",
		ServerEntrySigPublicKey:  "sHuUVTWaRyh5pZwy4UguSgkwmBe0EHtJJkoF5WrxmvA=",
		Protocol:                 "auto", BeastMode: true, BeastWorkers: 30,
		ConduitMode: "auto", ConduitTimeoutSeconds: 180, RejectCensored: true,
		ServerPinAvoid: true,
		LocalSocksPort: 1080, LocalHTTPPort: 8080,
		VerifyTargets: "youtube.com,facebook.com",
	}
}

func configDir() string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("APPDATA"); d != "" {
			return filepath.Join(d, "ShirOKhorshid")
		}
	}
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "shir-o-khorshid")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "shir-o-khorshid")
}

func settingsPath() string { return filepath.Join(configDir(), "settings.json") }

// applyEmbeddedDefaults heals empty EmbeddedValues fields with the
// built-in public Psiphon defaults. Settings files written by v2 (before
// the public defaults existed) persist "" for these fields, and JSON
// unmarshalling over defaultSettings() overwrote the defaults with those
// empty strings — so Connect failed with "core not configured" on any
// machine that had run an earlier version. Non-empty custom values (e.g.
// Shir o Khorshid's own identity) are never touched.
func (s *Settings) applyEmbeddedDefaults() {
	d := defaultSettings()
	if strings.TrimSpace(s.ClientVersion) == "" {
		s.ClientVersion = d.ClientVersion
	}
	if v := strings.TrimSpace(s.SponsorID); v == "" || v == "FFFFFFFFFFFFFFFF" || v == "1BC527D3D09985CF" {
		// Empty, old public placeholder (<=v5), or the owner-supplied
		// pre-APK value (v6-v12): upgrade to the Android APK value.
		// Explicit custom values are preserved.
		s.SponsorID = d.SponsorID
	}
	if v := strings.TrimSpace(s.PropagationChannelID); v == "" || v == "FFFFFFFFFFFFFFFF" || v == "92AACC5BABE0944C" {
		s.PropagationChannelID = d.PropagationChannelID
	}
	if strings.TrimSpace(s.ClientVersion) == "100" {
		s.ClientVersion = d.ClientVersion // pre-APK desktop default
	}
	if v := strings.TrimSpace(s.RemoteServerListURLs); v == "https://s3.amazonaws.com//psiphon/web/mjr4-p23r-puwl/server_list_compressed" {
		s.RemoteServerListURLs = d.RemoteServerListURLs // old public single URL
	}
	if strings.TrimSpace(s.ObfuscatedServerListURLs) == "" {
		s.ObfuscatedServerListURLs = d.ObfuscatedServerListURLs
	}
	if strings.TrimSpace(s.ExchangeObfuscationKey) == "" {
		s.ExchangeObfuscationKey = d.ExchangeObfuscationKey
	}
	if strings.TrimSpace(s.CompartmentID) == "" {
		s.CompartmentID = d.CompartmentID
	}
	if s.ConduitTimeoutSeconds <= 0 {
		s.ConduitTimeoutSeconds = d.ConduitTimeoutSeconds
	}
	if s.BeastWorkers <= 0 {
		s.BeastWorkers = d.BeastWorkers
	} else {
		// Android BeastModeWorkersPreference range is 10..250.
		s.BeastWorkers = clampBeastWorkers(s.BeastWorkers)
	}
	hasBootstrap := strings.TrimSpace(s.RemoteServerListURLs) != "" ||
		strings.TrimSpace(s.ObfuscatedServerListURLs) != "" ||
		strings.TrimSpace(s.EmbeddedServerListFile) != ""
	if !hasBootstrap {
		s.RemoteServerListURLs = d.RemoteServerListURLs
	}
	if strings.TrimSpace(s.RemoteSigPublicKey) == "" {
		s.RemoteSigPublicKey = d.RemoteSigPublicKey
	}
	if strings.TrimSpace(s.ServerEntrySigPublicKey) == "" {
		s.ServerEntrySigPublicKey = d.ServerEntrySigPublicKey
	}
}

func (s *Settings) applyVerifyDefaults() {
	if len(parseVerifyTargets(s.VerifyTargets)) == 0 || strings.TrimSpace(s.VerifyTargets) == "" {
		s.VerifyTargets = "youtube.com,facebook.com"
	}
}

func loadSettings() Settings {
	s := defaultSettings()
	data, err := os.ReadFile(settingsPath())
	if err != nil {
		return s
	}
	_ = json.Unmarshal(data, &s)
	if !s.LanguageChosen {
		s.Language = "en" // default; fa only when explicitly chosen
	}
	if !s.UpstreamChosen && s.Remember && s.Mode != "external_socks" &&
		(strings.TrimSpace(s.Username) != "" ||
			(s.Host != "" && s.Host != "127.0.0.1" && s.Host != "localhost")) {
		// <=v31: the "Connect through an HTTP Proxy" toggle was
		// wired to Remember and Host/Port/User/Pass fed only the
		// external-SOCKS mode, so filling them Android-style never
		// set an upstream proxy (v31 log: no upstream line, core
		// dialed directly). Migrate that intent to the real toggle.
		s.UseUpstreamProxy = true
	}
	if !s.PinAvoidChosen {
		s.ServerPinAvoid = true // Android: always on for the main tunnel
	}
	s.applyEmbeddedDefaults()
	s.applyVerifyDefaults()
	return s
}

func saveSettings(s Settings) error {
	s.applyEmbeddedDefaults() // never persist empty identity fields again
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}
	if !s.Remember && !s.UseUpstreamProxy {
		s.Password = ""
		s.SharePassword = ""
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := settingsPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, settingsPath())
}

func (s Settings) validate() []string {
	var errs []string
	if s.Mode == "external_socks" {
		h := strings.TrimSpace(s.Host)
		if h == "" || strings.ContainsAny(h, " \t/") || strings.Contains(h, "://") {
			errs = append(errs, "host")
		}
		if s.Port < 1 || s.Port > 65535 {
			errs = append(errs, "port")
		}
	}
	if _, _, err := effectiveUpstreamProxy(s); err != nil {
		errs = append(errs, "upstream")
	}
	if s.MTU < 576 || s.MTU > 9000 {
		errs = append(errs, "mtu")
	}
	if s.UDPMode != "udp" && s.UDPMode != "tcp" {
		errs = append(errs, "udp_mode")
	}
	for _, p := range []int{s.LocalSocksPort, s.LocalHTTPPort, s.ShareSocksPort, s.ShareHTTPPort} {
		if p < 0 || p > 65535 {
			errs = append(errs, "local_port")
			break
		}
	}
	return errs
}

// missingCoreRequirements lists exactly what prevents a Psiphon connection.
func (s Settings) missingCoreRequirements() []string {
	var m []string
	if strings.TrimSpace(s.SponsorID) == "" {
		m = append(m, "SponsorId")
	}
	if strings.TrimSpace(s.PropagationChannelID) == "" {
		m = append(m, "PropagationChannelId")
	}
	// Embedded server entry list is bundled (Android APK values), so
	// bootstrap is always present.
	if (strings.TrimSpace(s.RemoteServerListURLs) != "" || strings.TrimSpace(s.ObfuscatedServerListURLs) != "") &&
		strings.TrimSpace(s.RemoteSigPublicKey) == "" {
		m = append(m, "RemoteServerListSignaturePublicKey")
	}
	return m
}

func parseList(v string) []string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if strings.HasPrefix(v, "[") {
		var arr []string
		if json.Unmarshal([]byte(v), &arr) == nil {
			return arr
		}
		// Android passes arrays of {URL, OnlyAfterAttempts} objects; keep raw
		// handling in core.go via parseURLList.
		return nil
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseURLList accepts: JSON array of strings, JSON array of objects
// (Android TransferURLs shape, passed through verbatim), or comma list.
func parseURLList(v string) any {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if strings.HasPrefix(v, "[") {
		var raw json.RawMessage
		if json.Unmarshal([]byte(v), &raw) == nil {
			return raw
		}
	}
	list := parseList(v)
	if list == nil {
		return nil
	}
	return list
}

// transferURL is one parameters.TransferURL object as the core expects
// it in psiphon.config: RemoteServerListURLs /
// ObfuscatedServerListRootURLs are TransferURLs ([]*TransferURL), NOT
// []string — emitting plain strings made LoadConfig fail with
// "cannot unmarshal string into Go struct field
// Config.RemoteServerListURLs of type parameters.TransferURL".
// The URL field itself is base64-obfuscated (core DecodeAndValidate
// base64-decodes it), matching Android's EmbeddedValues JSON shape.
type transferURL struct {
	URL               string `json:"URL,omitempty"`
	SkipVerify        bool   `json:"SkipVerify,omitempty"`
	OnlyAfterAttempts int    `json:"OnlyAfterAttempts,omitempty"`
}

// encodeTransferURL base64-encodes a plain URL; a value that already
// base64-decodes to an http(s) URL (Android EmbeddedValues shape) is
// passed through unchanged.
func encodeTransferURL(u string) string {
	u = strings.TrimSpace(u)
	if dec, err := base64.StdEncoding.DecodeString(u); err == nil {
		if strings.HasPrefix(string(dec), "http://") || strings.HasPrefix(string(dec), "https://") {
			return u
		}
	}
	return base64.StdEncoding.EncodeToString([]byte(u))
}

// parseTransferURLs accepts the Settings string forms — comma list of
// plain URLs, JSON array of plain/base64 URL strings, or JSON array of
// TransferURL objects (Android shape) — and always returns core-shaped
// []transferURL with base64-encoded URL fields.
func parseTransferURLs(v string) []transferURL {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if strings.HasPrefix(v, "[") {
		var objs []transferURL
		if json.Unmarshal([]byte(v), &objs) == nil && len(objs) > 0 && objs[0].URL != "" {
			for i := range objs {
				objs[i].URL = encodeTransferURL(objs[i].URL)
			}
			return objs
		}
		var strs []string
		if json.Unmarshal([]byte(v), &strs) == nil {
			out := make([]transferURL, 0, len(strs))
			for _, u := range strs {
				if strings.TrimSpace(u) != "" {
					out = append(out, transferURL{URL: encodeTransferURL(u)})
				}
			}
			if len(out) > 0 {
				return out
			}
			return nil
		}
	}
	list := parseList(v)
	if list == nil {
		return nil
	}
	out := make([]transferURL, 0, len(list))
	for _, u := range list {
		out = append(out, transferURL{URL: encodeTransferURL(u)})
	}
	return out
}

func tomlQuote(v string) string {
	r := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n")
	return "\"" + r.Replace(v) + "\""
}

func proxyExclude(host string, excludeLAN bool) []string {
	var out []string
	if excludeLAN {
		out = append(out, "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16")
	}
	if ip := net.ParseIP(strings.TrimSpace(host)); ip != nil && !ip.IsLoopback() {
		bits := 32
		if ip.To4() == nil {
			bits = 128
		}
		out = append(out, fmt.Sprintf("%s/%d", ip.String(), bits))
	}
	return out
}

// renderZeptunTOML: zeptun desktop preset, SOCKS5 handler, auto-route.
func renderZeptunTOML(s Settings, host string, port int, user, pass string) string {
	var b strings.Builder
	b.WriteString("preset = \"desktop\"\nlog_level = \"info\"\n\n[tun]\nname = \"zeptun0\"\n")
	fmt.Fprintf(&b, "mtu = %d\n", s.MTU)
	b.WriteString("address = [\"172.19.0.1/30\", \"fdfe:dcba:9876::1/126\"]\n\n[handler]\nkind = \"socks5\"\n\n[handler.socks5]\n")
	fmt.Fprintf(&b, "server = %s\n", tomlQuote(fmt.Sprintf("%s:%d", host, port)))
	if user != "" {
		fmt.Fprintf(&b, "username = %s\n", tomlQuote(user))
	}
	if pass != "" {
		fmt.Fprintf(&b, "password = %s\n", tomlQuote(pass))
	}
	fmt.Fprintf(&b, "udp_mode = %s\npool_size = 4\n\n[route]\nauto_route = true\nstrict = %v\n", tomlQuote(s.UDPMode), s.StrictRoute)
	if excl := proxyExclude(host, s.ExcludeLAN); len(excl) > 0 {
		quoted := make([]string, len(excl))
		for i, e := range excl {
			quoted[i] = tomlQuote(e)
		}
		fmt.Fprintf(&b, "exclude = [%s]\n", strings.Join(quoted, ", "))
	}
	fmt.Fprintf(&b, "\n[dns]\nhijack = %v\n", s.DNSHijack)
	return b.String()
}

// ProxyOnly reports the Android-style proxy-only tunnel mode: core runs
// and exposes local SOCKS5/HTTP, but no TUN, no routes, no admin prompt.
func (s Settings) ProxyOnly() bool { return s.TunnelMode == "proxy" }

// Available egress regions reported by the core (Android
// onAvailableEgressRegions), persisted so the selector is complete
// before the next connection too.
func saveAvailableRegions(regs []string) {
	data, err := json.Marshal(regs)
	if err == nil {
		_ = os.MkdirAll(configDir(), 0o700)
		_ = os.WriteFile(filepath.Join(configDir(), "regions.json"), data, 0o600)
	}
}

func loadAvailableRegions() []string {
	data, err := os.ReadFile(filepath.Join(configDir(), "regions.json"))
	if err != nil {
		return nil
	}
	var regs []string
	if json.Unmarshal(data, &regs) != nil {
		return nil
	}
	return regs
}
