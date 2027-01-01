package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
)

// Protocol presets copied from Shir o Khorshid Android
// CustomTunnelProtocols.java (GPL-3.0).
var (
	presetDirect = []string{
		"SSH", "OSSH", "TLS-OSSH", "UNFRONTED-MEEK-OSSH", "UNFRONTED-MEEK-HTTPS-OSSH",
		"UNFRONTED-MEEK-SESSION-TICKET-OSSH", "QUIC-OSSH", "SHADOWSOCKS-OSSH",
		"FRONTED-MEEK-OSSH", "FRONTED-MEEK-CDN-OSSH", "FRONTED-MEEK-HTTP-OSSH",
		"FRONTED-MEEK-CDN-HTTP-OSSH", "FRONTED-MEEK-QUIC-OSSH", "FRONTED-MEEK-CDN-QUIC-OSSH",
	}
	presetCDNFronting = []string{
		"FRONTED-MEEK-CDN-OSSH", "FRONTED-MEEK-CDN-HTTP-OSSH", "FRONTED-MEEK-CDN-QUIC-OSSH",
	}
	presetConduit = []string{
		"INPROXY-WEBRTC-SSH", "INPROXY-WEBRTC-OSSH", "INPROXY-WEBRTC-TLS-OSSH",
		"INPROXY-WEBRTC-UNFRONTED-MEEK-OSSH", "INPROXY-WEBRTC-UNFRONTED-MEEK-HTTPS-OSSH",
		"INPROXY-WEBRTC-UNFRONTED-MEEK-SESSION-TICKET-OSSH", "INPROXY-WEBRTC-FRONTED-MEEK-OSSH",
		"INPROXY-WEBRTC-FRONTED-MEEK-HTTP-OSSH", "INPROXY-WEBRTC-QUIC-OSSH",
		"INPROXY-WEBRTC-FRONTED-MEEK-QUIC-OSSH", "INPROXY-WEBRTC-SHADOWSOCKS-OSSH",
	}
	censoredCountryCodes = []string{"IR", "CN", "RU", "BY", "TM", "KP"}
)

func isInproxy(p string) bool { return strings.HasPrefix(p, "INPROXY-WEBRTC-") }
func anyInproxy(ps []string) bool {
	for _, p := range ps {
		if isInproxy(p) {
			return true
		}
	}
	return false
}
func allInproxy(ps []string) bool {
	if len(ps) == 0 {
		return false
	}
	for _, p := range ps {
		if !isInproxy(p) {
			return false
		}
	}
	return true
}
func anyCDNFronting(ps []string) bool {
	for _, p := range ps {
		if strings.Contains(p, "FRONTED-MEEK-CDN") {
			return true
		}
	}
	return false
}

// cdnFrontingOverrides mirrors TunnelManager.makeCdnFrontingDialOverrides:
// Fastly provider/address overrides + edge IPs, optional custom SNI.
func cdnFrontingOverrides(customSNI string) []map[string]any {
	fastlyVerify := []string{"www.python.org", "pypi.org", "fastly.com", "www.fastly.com",
		"developer.fastly.com", "githubassets.com", "github.com", "github.io", "githubusercontent.com"}
	alpn := []string{"h2", "http/1.1"}
	// Exact shape of TunnelManager.makeCdnFrontingOverride().
	mk := func(name string, provider, addr []string, dial, sni string, verify, alpn []string) map[string]any {
		o := map[string]any{
			"OverrideID": name, "DialAddresses": []string{dial}, "SNIServerName": sni,
			"VerifyServerNames": verify, "ALPNProtocols": alpn, "TLSProfile": "Chrome-83",
		}
		if provider != nil {
			o["MatchFrontingProviderIDRegexes"] = provider
		}
		if addr != nil {
			o["MatchDialAddressRegexes"] = addr
		}
		return o
	}
	overrides := []map[string]any{
		mk("fastly-provider", []string{"(?i)fastly"}, nil, "pypi.org", "pypi.org", fastlyVerify, alpn),
		mk("fastly-address", nil, []string{"(?i)(fastly|pypi|python|github)"}, "pypi.org", "pypi.org", fastlyVerify, alpn),
	}
	edgeIPs := []string{"23.215.0.206", "23.215.0.203", "23.212.250.91", "23.212.250.78",
		"23.12.147.13", "23.12.147.29", "23.73.207.8", "23.73.207.15", "92.123.102.43"}
	names := []string{"edge-a-1", "edge-a-2", "edge-b-1", "edge-b-2", "edge-c-1", "edge-c-2", "edge-d-1", "edge-d-2", "edge-original"}
	for i, ip := range edgeIPs {
		sni := customSNI
		if sni == "" {
			sni = ip
		}
		verify := []string{}
		seen := map[string]bool{}
		for _, v := range []string{sni, ip, "a248.e.akamai.net", "a.akamaized.net",
			"a.akamaized-staging.net", "a.akamaihd.net", "a.akamaihd-staging.net", "www.akamai.com"} {
			if v != "" && !seen[v] {
				seen[v] = true
				verify = append(verify, v)
			}
		}
		overrides = append(overrides, mk(names[i], nil, []string{".*"}, ip, sni, verify, []string{"http/1.1"}))
	}
	return overrides
}

// buildCoreConfig builds psiphon.config JSON with the same shape as Android
// TunnelManager.buildTunnelCoreConfig(), mapping fork settings to core fields.
func buildCoreConfig(s Settings, dataRoot string) (map[string]any, error) {
	return buildCoreConfigFull(s, dataRoot, false, nil)
}

// conduitInUse reports whether the protocol selection runs in-proxy
// (conduit) protocols, mirroring Android useConduitConfig /
// startConduitFallbackTimerIfNeeded conditions.
func conduitInUse(s Settings) bool {
	custom := parseList(s.CustomProtocols)
	return s.Protocol == "conduit" || (s.Protocol == "custom" && anyInproxy(custom))
}

// conduitFallbackApplies: Android fallback timer conditions — conduit
// in use, mode auto, and a compartment actually configured (without
// one the client is already on public conduits; Shir o Khorshid's
// compartment ID is a private build secret, not published).
func conduitFallbackApplies(s Settings) bool {
	return conduitInUse(s) && s.ConduitMode == "auto" &&
		strings.TrimSpace(s.CompartmentID) != ""
}

// buildCoreConfigFull additionally takes the conduit-fallback state
// (Android tunnelConfig.conduitFallbackToPublic: compartment dropped,
// public conduits) and the server history store (Android
// ServerHistoryStore.addToTunnelConfig).
// coreAttemptOpts carries per-attempt recovery state (v15).
type coreAttemptOpts struct {
	conduitFallback bool
	// disableTactics forces full protocol diversity for one attempt
	// when learned tactics keep restricting Auto to meek variants
	// whose data channel filtering kills.
	disableTactics bool
	// sessionExclude lists server codes the user skipped this session
	// via "Try other servers" (v24). When non-empty, pinned/manual
	// preferred priority is ignored for the attempt and these codes
	// are handed to the core as avoided; pins on disk are untouched.
	sessionExclude []string
}

func buildCoreConfigFull(s Settings, dataRoot string, conduitFallback bool, hist *ServerHistory) (map[string]any, error) {
	return buildCoreConfigOpts(s, dataRoot, coreAttemptOpts{conduitFallback: conduitFallback}, hist)
}

func buildCoreConfigOpts(s Settings, dataRoot string, opts coreAttemptOpts, hist *ServerHistory) (map[string]any, error) {
	conduitFallback := opts.conduitFallback
	cfg := map[string]any{}
	putStr := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			cfg[k] = v
		}
	}

	cfg["ClientVersion"] = s.ClientVersion
	// Android MobileLibrary always sets ClientPlatform
	// ("Android_<release>_<package>"); desktop ConsoleClient left it
	// empty, so tactics requests carried no platform API parameter.
	// Report the real desktop platform.
	cfg["ClientPlatform"] = clientPlatform()
	// Android MobileLibrary defaults EstablishTunnelTimeoutSeconds
	// to 0 ("continue to run indefinitely until connected") when the
	// app config omits it; the desktop ConsoleClient does not, so
	// the core default of 300s applied and the core exited every
	// 5 minutes with no established tunnel (v22 log:
	// EstablishTunnelTimeout 5m0s, Exiting, app restart, CDN scan
	// back to attempts: 1 / working: 0). Match Android: no
	// establishment deadline, one core process keeps trying and
	// retains scan/tactics/server-list progress.
	cfg["EstablishTunnelTimeoutSeconds"] = 0
	if cfg["ClientVersion"] == "" {
		cfg["ClientVersion"] = "1"
	}
	putStr("PropagationChannelId", s.PropagationChannelID)
	putStr("SponsorId", s.SponsorID)
	if v := parseTransferURLs(s.RemoteServerListURLs); v != nil {
		cfg["RemoteServerListURLs"] = v
	}
	if v := parseTransferURLs(s.ObfuscatedServerListURLs); v != nil {
		cfg["ObfuscatedServerListRootURLs"] = v
	}
	putStr("RemoteServerListSignaturePublicKey", s.RemoteSigPublicKey)
	putStr("ServerEntrySignaturePublicKey", s.ServerEntrySigPublicKey)
	putStr("ExchangeObfuscationKey", s.ExchangeObfuscationKey)
	// Android always puts AdditionalParameters (empty in the
	// official APK v2026.12.28; verified in dex: no JSON value).
	cfg["AdditionalParameters"] = s.AdditionalParameters
	// Upstream proxy: normalize the free-text field (bare
	// host:port / user:pass@host:port -> http://..., credentials
	// percent-encoded; see upstream.go). Invalid values fail
	// here with a clear message instead of silently reaching
	// the core, where every dial would reject them.
	if upstream, _, err := effectiveUpstreamProxy(s); err != nil {
		return nil, err
	} else if upstream != "" {
		cfg["UpstreamProxyURL"] = upstream
	}
	cfg["DataRootDirectory"] = dataRoot
	cfg["EmitDiagnosticNotices"] = true
	cfg["EmitDiagnosticNetworkParameters"] = true
	cfg["EmitServerAlerts"] = true
	cfg["EmitBytesTransferred"] = true
	cfg["EgressRegion"] = s.Region
	cfg["DNSResolverAlternateServers"] = []string{"1.1.1.1", "1.0.0.1", "8.8.8.8", "8.8.4.4"}
	if s.LocalSocksPort > 0 {
		cfg["LocalSocksProxyPort"] = s.LocalSocksPort
	}
	if s.LocalHTTPPort > 0 {
		cfg["LocalHttpProxyPort"] = s.LocalHTTPPort
	}

	// Server pin/avoid + attempt order (salted codes, like
	// ServerHistoryStore): user-chosen next server, then pinned, then
	// previously successful, as PreferredServerEntryHashes — the core
	// tries them first, in list order, in the initial round, then
	// searches the remaining servers. The
	// salt comes from the persistent history store so codes recorded
	// from ConnectedServerHash notices stay valid across runs; manual
	// hash lists from Settings are merged in.
	if s.ServerPinAvoid || len(opts.sessionExclude) > 0 {
		salt := strings.TrimSpace(s.PreferenceSalt)
		var preferred, avoided []string
		if hist != nil {
			salt = hist.Salt
			preferred = hist.AttemptOrder()
			avoided = hist.Avoided()
		}
		if len(opts.sessionExclude) > 0 {
			// "Try other servers": no pinned priority this attempt.
			preferred = nil
			avoided = append(avoided, opts.sessionExclude...)
		}
		if salt == "" {
			b := make([]byte, 32)
			if _, err := rand.Read(b); err == nil {
				salt = base64.StdEncoding.EncodeToString(b)
			}
		}
		putStr("ServerPreferenceHashSalt", salt)
		merge := func(base, extra []string) []string {
			seen := map[string]bool{}
			out := []string{}
			for _, v := range append(append([]string{}, base...), extra...) {
				if v != "" && !seen[v] {
					seen[v] = true
					out = append(out, v)
				}
			}
			return out
		}
		pref := []string{}
		if len(opts.sessionExclude) == 0 {
			pref = merge(preferred, parseList(s.PreferredHashes))
		}
		if len(pref) > 0 {
			cfg["PreferredServerEntryHashes"] = pref
		}
		if v := merge(avoided, parseList(s.AvoidedHashes)); len(v) > 0 {
			cfg["AvoidedServerEntryHashes"] = v
		}
	}

	// GeoIP + reject censored-country conduit proxies. Android sets
	// these inside its conduit branch from the bundled database; the
	// desktop passes the bundled database path by default (see
	// geoip.go) and sets them whenever a database is available, so
	// rejection also covers in-proxy connections tactics may pick in
	// Auto mode.
	if strings.TrimSpace(s.GeoIPPath) != "" {
		cfg["GeoIPDatabasePath"] = s.GeoIPPath
		if s.RejectCensored {
			cfg["InproxyRejectProxyCountryCodes"] = censoredCountryCodes
		}
	}

	if s.DisableTimeouts {
		cfg["NetworkLatencyMultiplierLambda"] = 0.1
	}

	// Protocol selection (Android logic).
	selection := s.Protocol
	custom := parseList(s.CustomProtocols)
	if selection == "custom" && len(custom) == 0 {
		selection = "auto"
	}
	isCustom := selection == "custom"
	enableCDN := selection == "auto" || selection == "direct" || selection == "cdn_fronting" ||
		(isCustom && anyCDNFronting(custom))
	if enableCDN {
		cfg["FrontedMeekDialOverrides"] = cdnFrontingOverrides(strings.TrimSpace(s.CDNCustomSNI))
		cfg["FrontedMeekDialOverridesProbability"] = 1.0
		cfg["FrontedMeekCDNScanUseBuiltInSpec"] = true
		if ips := parseList(s.CDNCustomIPs); ips != nil {
			spec := map[string]any{"IPCandidates": ips}
			if snis := parseList(s.CDNCustomSNI); snis != nil {
				spec["SNIServerNames"] = snis
			}
			cfg["FrontedMeekCDNScanSpec"] = spec
		}
	}
	useConduit := selection == "conduit" || (isCustom && anyInproxy(custom))
	if useConduit {
		if isCustom {
			cfg["LimitTunnelProtocols"] = custom
		} else {
			cfg["LimitTunnelProtocols"] = presetConduit
		}
		useCompartment := false
		switch {
		case isCustom && !allInproxy(custom):
			useCompartment = false
		case s.ConduitMode == "shirokhorshid":
			useCompartment = true
		case s.ConduitMode == "public":
			useCompartment = false
		default: // auto: compartment unless fallen back to public
			useCompartment = !conduitFallback
		}
		if useCompartment {
			putStr("InproxyClientPersonalCompartmentID", s.CompartmentID)
		}
	} else if selection == "cdn_fronting" {
		cfg["LimitTunnelProtocols"] = presetCDNFronting
		cfg["DisableTactics"] = true
	} else if selection == "direct" {
		cfg["LimitTunnelProtocols"] = presetDirect
		cfg["DisableTactics"] = true
	} else if isCustom {
		cfg["LimitTunnelProtocols"] = custom
		cfg["DisableTactics"] = true
	}
	// auto: no LimitTunnelProtocols, tactics decide (Android parity).
	if opts.disableTactics && selection == "auto" {
		// Recovery attempt: learned tactics restricted Auto to meek
		// variants and the tunnel carried no traffic. Disable tactics
		// for this attempt so the core tries full protocol diversity
		// (direct, TLS, QUIC, Shadowsocks, conduit) like a fresh
		// Android install, instead of repeating the dead meek path.
		cfg["DisableTactics"] = true
		delete(cfg, "LimitTunnelProtocols")
	}

	if s.BeastMode {
		workers := s.BeastWorkers
		if workers <= 0 {
			workers = beastWorkersDefault
		}
		workers = clampBeastWorkers(workers) // Android range 10..250
		cfg["AggressiveEstablishment"] = true
		cfg["ConnectionWorkerPoolSize"] = workers
		cfg["ConnectionWorkerPoolMaxSize"] = workers
	}

	// LAN proxy sharing (Android shareProxyOnNetwork).
	if s.ShareLAN {
		cfg["ListenInterface"] = "any"
		if s.ShareSocksPort > 0 {
			cfg["LocalSocksProxyPort"] = s.ShareSocksPort
		}
		if s.ShareHTTPPort > 0 {
			cfg["LocalHttpProxyPort"] = s.ShareHTTPPort
		}
		if s.ShareUsername != "" && s.SharePassword != "" {
			cfg["LocalProxyUsername"] = s.ShareUsername
			cfg["LocalProxyPassword"] = s.SharePassword
		}
	}
	return cfg, nil
}

func marshalCoreConfig(s Settings, dataRoot string) ([]byte, error) {
	return marshalCoreConfigFull(s, dataRoot, false)
}

func marshalCoreConfigFull(s Settings, dataRoot string, conduitFallback bool) ([]byte, error) {
	return marshalCoreConfigOpts(s, dataRoot, coreAttemptOpts{conduitFallback: conduitFallback})
}

func marshalCoreConfigOpts(s Settings, dataRoot string, opts coreAttemptOpts) ([]byte, error) {
	var hist *ServerHistory
	if s.ServerPinAvoid || len(opts.sessionExclude) > 0 {
		hist = loadServerHistory(strings.TrimSpace(s.PreferenceSalt))
	}
	cfg, err := buildCoreConfigOpts(s, dataRoot, opts, hist)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(cfg, "", "  ")
}

// Notice is one JSON line from ConsoleClient stdout/stderr.
type Notice struct {
	NoticeType string         `json:"noticeType"`
	Data       map[string]any `json:"data"`
}

func parseNotice(line string) (Notice, bool) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "{") {
		return Notice{}, false
	}
	var n Notice
	if json.Unmarshal([]byte(line), &n) != nil || n.NoticeType == "" {
		return Notice{}, false
	}
	return n, true
}
