package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Upstream proxy preflight (desktop v33 / Android v12).
//
// Why: @dani70s's v32 log (2027-01-01, very heavy filtering, upstream
// proxy set) never established a tunnel, and the saved log's 800-line
// window had rotated out the one "upstream proxy:" line, so the log
// could not even confirm the upstream reached the core. Worse, the
// core attempts in that log included QUIC protocols and direct
// tcpDial errors with no upstreamproxy frames and no
// UpstreamProxyError notice — and the core only dials QUIC when no
// UpstreamProxyURL is configured (TunnelProtocolSupportsUpstreamProxy
// excludes QUIC/inproxy/refraction; upstream dialing is TCP-only via
// proxiedTcpDial). So that run most likely never used the upstream
// at all, but the truncated log could not prove it either way.
//
// v33 makes the next log decisive:
//   - at connect, the upstream itself is probed (TCP dial + a real
//     HTTP CONNECT / SOCKS5 / SOCKS4a handshake to a neutral host),
//     logged in plain words, credentials never logged;
//   - the upstream status line repeats every minute while connecting
//     and heads every saved/copied log, so truncation cannot lose it;
//   - if the upstream itself is unreachable/filtered, a banner says
//     so, while the app keeps trying exactly like Android (the probe
//     never blocks or cancels the core).

const upstreamProbeTarget = "example.com:443"
const upstreamProbeTimeout = 8 * time.Second

var (
	upstreamStatusMu   sync.Mutex
	upstreamStatusText = "upstream proxy: not checked yet"
)

func setUpstreamStatus(line string) {
	upstreamStatusMu.Lock()
	upstreamStatusText = line
	upstreamStatusMu.Unlock()
}

func upstreamStatusLine() string {
	upstreamStatusMu.Lock()
	defer upstreamStatusMu.Unlock()
	return upstreamStatusText
}

// savedLogText heads a saved/copied log with version + upstream
// status so the 800-line visible window cannot rotate them out.
func savedLogText(logs []string) string {
	header := fmt.Sprintf("=== shir-o-khorshid %s saved log %s ===\n%s\n",
		appVersion, time.Now().Format("2006-01-02 15:04:05"), upstreamStatusLine())
	return header + logsText(logs)
}

// startUpstreamPreflight probes the configured upstream in parallel
// with core startup. It only logs/notices; it never stops the core.
func (e *Engine) startUpstreamPreflight(ctx context.Context, s Settings) {
	normalized, redacted, err := effectiveUpstreamProxy(s)
	if err != nil {
		setUpstreamStatus("upstream proxy: invalid setting (" + err.Error() + ")")
		e.logf("%s", upstreamStatusLine())
		return
	}
	if normalized == "" {
		setUpstreamStatus("upstream proxy: none (direct connection)")
		e.logf("%s", upstreamStatusLine())
		return
	}
	setUpstreamStatus("upstream proxy: " + redacted + "; preflight: testing…")
	e.logf("upstream preflight: testing %s (TCP + handshake to %s)…", redacted, upstreamProbeTarget)
	go func() {
		result, reachable, authFailed := probeUpstreamProxy(ctx, normalized)
		line := "upstream proxy: " + redacted + "; preflight: " + result
		setUpstreamStatus(line)
		e.logf("%s", line)
		if ctx.Err() != nil {
			return
		}
		switch {
		case authFailed:
			e.notice("upstream_auth_failed")
		case !reachable:
			// Banner only: keep trying like Android; the upstream
			// may come back, and the core retries on its own.
			e.notice("upstream_unreachable")
			e.logf("upstream preflight: the upstream proxy itself looks unreachable/filtered; continuing to try like Android")
		}
	}()
}

// repeatUpstreamStatus re-logs the upstream status every minute
// while a connection attempt runs, so a truncated saved log still
// shows whether an upstream was set and whether it answered.
func (e *Engine) repeatUpstreamStatus(ctx context.Context) {
	t := time.NewTicker(60 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			e.logf("upstream status (repeat): %s", upstreamStatusLine())
		}
	}
}

// probeUpstreamProxy dials the proxy and performs its handshake
// toward a neutral host. Returns a log-safe result (no credentials,
// no proxy address beyond what the redacted form already shows),
// whether the proxy answered at all, and whether it rejected auth.
func probeUpstreamProxy(ctx context.Context, normalized string) (result string, reachable, authFailed bool) {
	u, err := url.Parse(normalized)
	if err != nil || u.Host == "" {
		return "could not parse upstream setting", false, false
	}
	start := time.Now()
	d := net.Dialer{Timeout: upstreamProbeTimeout}
	conn, err := d.DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return fmt.Sprintf("UNREACHABLE — TCP dial to the proxy failed (%s): %v",
			time.Since(start).Round(time.Millisecond), scrubProbeErr(err, u)), false, false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(upstreamProbeTimeout))
	tcpMs := time.Since(start).Round(time.Millisecond)

	switch u.Scheme {
	case "socks5":
		return probeSocks5(conn, u, tcpMs, start)
	case "socks4a":
		return probeSocks4a(conn, u, tcpMs, start)
	default: // http
		return probeHTTPConnect(conn, u, tcpMs, start)
	}
}

func scrubProbeErr(err error, u *url.URL) string {
	msg := err.Error()
	if u.User != nil {
		if p, ok := u.User.Password(); ok && p != "" {
			msg = strings.ReplaceAll(msg, p, "***")
		}
		if un := u.User.Username(); un != "" {
			msg = strings.ReplaceAll(msg, un, "***")
		}
	}
	return msg
}

func probeHTTPConnect(conn net.Conn, u *url.URL, tcpMs time.Duration, start time.Time) (string, bool, bool) {
	var b strings.Builder
	fmt.Fprintf(&b, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n", upstreamProbeTarget, upstreamProbeTarget)
	if u.User != nil {
		p, _ := u.User.Password()
		cred := base64.StdEncoding.EncodeToString([]byte(u.User.Username() + ":" + p))
		fmt.Fprintf(&b, "Proxy-Authorization: Basic %s\r\n", cred)
	}
	b.WriteString("Proxy-Connection: close\r\n\r\n")
	if _, err := conn.Write([]byte(b.String())); err != nil {
		return fmt.Sprintf("TCP ok (%s) but sending CONNECT failed: %v", tcpMs, scrubProbeErr(err, u)), false, false
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil && line == "" {
		return fmt.Sprintf("TCP ok (%s) but the proxy sent no answer to CONNECT (%s): %v — not an HTTP proxy, or filtered",
			tcpMs, time.Since(start).Round(time.Millisecond), scrubProbeErr(err, u)), false, false
	}
	status := strings.TrimSpace(line)
	code := 0
	if parts := strings.Fields(status); len(parts) >= 2 {
		code, _ = strconv.Atoi(parts[1])
	}
	total := time.Since(start).Round(time.Millisecond)
	switch {
	case code >= 200 && code < 300:
		return fmt.Sprintf("OK — proxy answered CONNECT %s with %q (TCP %s, total %s)",
			upstreamProbeTarget, status, tcpMs, total), true, false
	case code == 407:
		return fmt.Sprintf("proxy answered but rejected authentication (407, TCP %s, total %s) — check username/password",
			tcpMs, total), true, true
	case code > 0:
		return fmt.Sprintf("proxy answered CONNECT with %q (TCP %s, total %s) — reachable, but CONNECT to %s was not accepted",
			status, tcpMs, total, upstreamProbeTarget), true, false
	default:
		return fmt.Sprintf("TCP ok (%s) but the answer was not HTTP (%q) — wrong proxy type?", tcpMs, status), false, false
	}
}

func probeSocks5(conn net.Conn, u *url.URL, tcpMs time.Duration, start time.Time) (string, bool, bool) {
	methods := []byte{0x00}
	if u.User != nil {
		methods = append(methods, 0x02)
	}
	if _, err := conn.Write(append([]byte{0x05, byte(len(methods))}, methods...)); err != nil {
		return fmt.Sprintf("TCP ok (%s) but SOCKS5 greeting failed: %v", tcpMs, scrubProbeErr(err, u)), false, false
	}
	buf := make([]byte, 2)
	if _, err := readFullProbe(conn, buf); err != nil || buf[0] != 0x05 {
		return fmt.Sprintf("TCP ok (%s) but no SOCKS5 greeting answer — not a SOCKS5 proxy, or filtered", tcpMs), false, false
	}
	if buf[1] == 0x02 {
		p, _ := u.User.Password()
		un := u.User.Username()
		req := []byte{0x01, byte(len(un))}
		req = append(req, un...)
		req = append(req, byte(len(p)))
		req = append(req, p...)
		if _, err := conn.Write(req); err != nil {
			return "SOCKS5 auth send failed", true, false
		}
		if _, err := readFullProbe(conn, buf); err != nil || buf[1] != 0x00 {
			return fmt.Sprintf("SOCKS5 proxy rejected username/password (TCP %s) — check credentials", tcpMs), true, true
		}
	} else if buf[1] == 0xFF {
		return "SOCKS5 proxy accepted no auth method we offered", true, true
	}
	host, portStr, _ := net.SplitHostPort(upstreamProbeTarget)
	port, _ := strconv.Atoi(portStr)
	req := []byte{0x05, 0x01, 0x00, 0x03, byte(len(host))}
	req = append(req, host...)
	req = append(req, byte(port>>8), byte(port))
	if _, err := conn.Write(req); err != nil {
		return "SOCKS5 CONNECT send failed", true, false
	}
	head := make([]byte, 4)
	if _, err := readFullProbe(conn, head); err != nil || head[0] != 0x05 {
		return fmt.Sprintf("SOCKS5 proxy sent no CONNECT reply (TCP %s)", tcpMs), false, false
	}
	total := time.Since(start).Round(time.Millisecond)
	if head[1] == 0x00 {
		return fmt.Sprintf("OK — SOCKS5 CONNECT %s accepted (TCP %s, total %s)", upstreamProbeTarget, tcpMs, total), true, false
	}
	return fmt.Sprintf("SOCKS5 proxy reachable but CONNECT %s refused (reply code %d, TCP %s, total %s)",
		upstreamProbeTarget, head[1], tcpMs, total), true, false
}

func probeSocks4a(conn net.Conn, u *url.URL, tcpMs time.Duration, start time.Time) (string, bool, bool) {
	host, portStr, _ := net.SplitHostPort(upstreamProbeTarget)
	port, _ := strconv.Atoi(portStr)
	user := ""
	if u.User != nil {
		user = u.User.Username()
	}
	req := []byte{0x04, 0x01, byte(port >> 8), byte(port), 0, 0, 0, 1}
	req = append(req, user...)
	req = append(req, 0)
	req = append(req, host...)
	req = append(req, 0)
	if _, err := conn.Write(req); err != nil {
		return "SOCKS4a CONNECT send failed", false, false
	}
	resp := make([]byte, 8)
	if _, err := readFullProbe(conn, resp); err != nil {
		return fmt.Sprintf("TCP ok (%s) but no SOCKS4a reply — not a SOCKS4a proxy, or filtered", tcpMs), false, false
	}
	total := time.Since(start).Round(time.Millisecond)
	if resp[1] == 90 {
		return fmt.Sprintf("OK — SOCKS4a CONNECT %s accepted (TCP %s, total %s)", upstreamProbeTarget, tcpMs, total), true, false
	}
	return fmt.Sprintf("SOCKS4a proxy reachable but CONNECT refused (code %d, TCP %s, total %s)", resp[1], tcpMs, total), true, false
}

func readFullProbe(conn net.Conn, buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		m, err := conn.Read(buf[n:])
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}
