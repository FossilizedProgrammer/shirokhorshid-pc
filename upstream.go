package main

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Upstream proxy normalization (desktop v31 / Android v10).
//
// The reference Android app never asks for a free-text URL: it has
// separate HTTP proxy host/port/username/password fields and builds
// http://<encoded-user>:<encoded-pass>@host:port itself
// (UpstreamProxySettings). Our single free-text field used to pass the
// user's text verbatim to the core, so the formats people actually
// paste — bare "host:port", "user:pass@host:port", or a password with
// @ : / # ? or spaces in it — produced an invalid UpstreamProxyURL
// that the core rejected on every dial, silently: no log line, no UI
// feedback, the proxy simply never got used.
//
// normalizeUpstreamProxy accepts those formats and returns the URL the
// core expects. Supported schemes are the ones the core's upstream
// dialer implements: http, socks5, socks4a ("socks"/"socks5h" are
// accepted as aliases for socks5). A value with no scheme is treated
// as an HTTP proxy, matching the reference app. Credentials are
// percent-encoded; already-encoded credentials are decoded first so
// they are not double-encoded. The second return value is a redacted
// "scheme://host:port" form safe for logs and the settings list —
// credentials are never included, and error messages never echo the
// input.

const upstreamProxyExamples = "host:port, user:pass@host:port, " +
	"http://user:pass@host:port, socks5://user:pass@host:port, " +
	"socks4a://host:port"

func upstreamProxyError(reason string) error {
	return fmt.Errorf("upstream proxy: %s (expected e.g. %s)", reason, upstreamProxyExamples)
}

func normalizeUpstreamProxy(raw string) (normalized, redacted string, err error) {
	s := strings.TrimSpace(raw)
	// Pasted values often arrive wrapped in quotes.
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	if s == "" {
		return "", "", nil
	}

	scheme := "http" // reference Android builds http:// from its fields
	rest := s
	if i := strings.Index(s, "://"); i >= 0 {
		scheme = strings.ToLower(strings.TrimSpace(s[:i]))
		rest = strings.TrimSpace(s[i+3:])
		switch scheme {
		case "http", "socks5", "socks4a":
		case "socks", "socks5h":
			scheme = "socks5"
		case "https":
			return "", "", upstreamProxyError("https:// upstream proxies are not supported by the core; use http:// (the proxy connection itself is plain HTTP CONNECT)")
		default:
			return "", "", upstreamProxyError(fmt.Sprintf("unsupported scheme %q; use http, socks5 or socks4a", scheme))
		}
	}
	if rest == "" {
		return "", "", upstreamProxyError("missing host and port")
	}

	var user, pass string
	var hasUser, hasPass bool
	hostport := rest
	if i := strings.LastIndex(rest, "@"); i >= 0 {
		// Last '@' separates credentials from host: a password (or an
		// e-mail-style username) may itself contain '@'.
		userinfo, hp := rest[:i], rest[i+1:]
		hostport = hp
		hasUser = true
		if j := strings.Index(userinfo, ":"); j >= 0 {
			user, pass, hasPass = userinfo[:j], userinfo[j+1:], true
		} else {
			user = userinfo
		}
	} else if parts := strings.Split(rest, ":"); len(parts) == 4 && !strings.HasPrefix(rest, "[") {
		// Common provider format host:port:user:pass.
		if _, perr := strconv.Atoi(strings.TrimSpace(parts[1])); perr == nil &&
			strings.TrimSpace(parts[2]) != "" {
			hostport = parts[0] + ":" + parts[1]
			user, pass, hasUser, hasPass = parts[2], parts[3], true, true
		}
	}
	// Drop any path/query/fragment after host:port ("/" alone is the
	// usual paste artifact); credentials were already split off, so a
	// '/' inside a password is not affected.
	if i := strings.IndexAny(hostport, "/?#"); i >= 0 {
		hostport = hostport[:i]
	}
	// Hostnames/IPs contain no spaces; "1.2.3.4 : 8080" is a paste
	// artifact, not part of the value.
	hostport = strings.Join(strings.Fields(hostport), "")

	host, portStr, splitErr := net.SplitHostPort(hostport)
	if splitErr != nil {
		if strings.Contains(splitErr.Error(), "missing port") {
			return "", "", upstreamProxyError("missing port")
		}
		if strings.Contains(splitErr.Error(), "too many colons") {
			return "", "", upstreamProxyError("IPv6 addresses need brackets, e.g. [::1]:8080")
		}
		return "", "", upstreamProxyError("could not parse host:port")
	}
	host = strings.TrimSpace(host)
	port, perr := strconv.Atoi(portStr)
	if perr != nil || port < 1 || port > 65535 {
		return "", "", upstreamProxyError("port must be a number between 1 and 65535")
	}
	if !validProxyHost(host) {
		return "", "", upstreamProxyError("invalid host")
	}
	host = strings.ToLower(host)

	u := &url.URL{Scheme: scheme, Host: net.JoinHostPort(host, strconv.Itoa(port))}
	if hasUser {
		user = decodeUserinfoPart(strings.TrimSpace(user))
		if user == "" {
			return "", "", upstreamProxyError("empty username before '@'")
		}
		if hasPass {
			pass = decodeUserinfoPart(strings.TrimSpace(pass))
			u.User = url.UserPassword(user, pass)
		} else {
			u.User = url.User(user)
		}
	}
	redacted = scheme + "://" + u.Host
	if hasUser {
		redacted += " (with credentials)"
	}
	return u.String(), redacted, nil
}

// decodeUserinfoPart undoes percent-encoding when the value is validly
// encoded, so an already-encoded password is not encoded twice. A bare
// '%' that is not valid encoding (e.g. "100%pass") is kept literal and
// will be encoded as %25 by url.Userinfo.
func decodeUserinfoPart(v string) string {
	if strings.Contains(v, "%") {
		if d, err := url.PathUnescape(v); err == nil {
			return d
		}
	}
	return v
}

func validProxyHost(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	if strings.Contains(host, ":") { // IPv6 literal (brackets stripped)
		return net.ParseIP(host) != nil
	}
	if net.ParseIP(host) != nil {
		return true
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		for _, r := range label {
			ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
				r >= '0' && r <= '9' || r == '-' || r == '_'
			if !ok {
				return false
			}
		}
	}
	return true
}

// effectiveUpstreamProxy resolves what the core actually gets: the
// free-text field when set (v31 behaviour), otherwise — when the
// Proxy-settings toggle is on — an http:// URL built from the
// Host/Port/Username/Password fields, exactly like the reference
// Android app's UpstreamProxySettings.
func effectiveUpstreamProxy(s Settings) (normalized, redacted string, err error) {
	if strings.TrimSpace(s.UpstreamProxyURL) != "" {
		return normalizeUpstreamProxy(s.UpstreamProxyURL)
	}
	if !s.UseUpstreamProxy {
		return "", "", nil
	}
	host := strings.TrimSpace(s.Host)
	if host == "" || s.Port < 1 || s.Port > 65535 {
		return "", "", upstreamProxyError("proxy toggle is on but host/port are not set")
	}
	u := &url.URL{Scheme: "http", Host: net.JoinHostPort(host, strconv.Itoa(s.Port))}
	if user := strings.TrimSpace(s.Username); user != "" {
		if s.Password != "" {
			u.User = url.UserPassword(user, s.Password)
		} else {
			u.User = url.User(user)
		}
	}
	return normalizeUpstreamProxy(u.String())
}
