package main

// Connectivity verification (John's criterion, 2026-12-29): filtering can
// let a VPN "connect" while nothing actually loads. A connection only
// counts as successful when YouTube and Facebook really open through the
// tunnel. Checks go through the local SOCKS5 proxy (same path in VPN and
// proxy-only mode): SOCKS5 CONNECT -> TLS handshake -> HTTPS GET, and the
// site must answer with a success/redirect status. Only these target
// hosts are contacted; targets are configurable in Settings.

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// tlsConfigForVerify is a test hook; production verifies certificates.
var tlsConfigForVerify = func(serverName string) *tls.Config {
	return &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12}
}

type verifyResult struct {
	Target  string
	OK      bool
	Status  int
	Latency time.Duration
	Err     error
}

func parseVerifyTargets(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		p = strings.TrimPrefix(p, "https://")
		p = strings.TrimPrefix(p, "http://")
		p = strings.TrimSuffix(p, "/")
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		out = []string{"youtube.com", "facebook.com"}
	}
	return out
}

// socks5Dial opens a TCP connection to addr through a SOCKS5 proxy
// (RFC 1928, optional username/password auth RFC 1929, domain names are
// resolved by the proxy so DNS filtering cannot fake a result).
func socks5Dial(ctx context.Context, proxyAddr, user, pass, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: 10 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, fmt.Errorf("proxy dial: %w", err)
	}
	deadline := time.Now().Add(15 * time.Second)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)
	fail := func(err error) (net.Conn, error) {
		conn.Close()
		return nil, err
	}
	methods := []byte{0x00}
	if user != "" {
		methods = []byte{0x00, 0x02}
	}
	if _, err := conn.Write(append([]byte{0x05, byte(len(methods))}, methods...)); err != nil {
		return fail(err)
	}
	buf := make([]byte, 512)
	if _, err := readFull(conn, buf[:2]); err != nil {
		return fail(err)
	}
	if buf[0] != 0x05 || buf[1] == 0xff {
		return fail(fmt.Errorf("socks5: no acceptable auth method"))
	}
	if buf[1] == 0x02 {
		if len(user) > 255 || len(pass) > 255 {
			return fail(fmt.Errorf("socks5: credentials too long"))
		}
		req := []byte{0x01, byte(len(user))}
		req = append(req, user...)
		req = append(req, byte(len(pass)))
		req = append(req, pass...)
		if _, err := conn.Write(req); err != nil {
			return fail(err)
		}
		if _, err := readFull(conn, buf[:2]); err != nil {
			return fail(err)
		}
		if buf[1] != 0x00 {
			return fail(fmt.Errorf("socks5: auth rejected"))
		}
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return fail(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || len(host) > 255 {
		return fail(fmt.Errorf("bad target %q", addr))
	}
	req := []byte{0x05, 0x01, 0x00, 0x03, byte(len(host))}
	req = append(req, host...)
	req = append(req, byte(port>>8), byte(port))
	if _, err := conn.Write(req); err != nil {
		return fail(err)
	}
	if _, err := readFull(conn, buf[:4]); err != nil {
		return fail(err)
	}
	if buf[0] != 0x05 || buf[1] != 0x00 {
		return fail(fmt.Errorf("socks5: connect rejected (code %d)", buf[1]))
	}
	// Consume bound address.
	var skip int
	switch buf[3] {
	case 0x01:
		skip = 4 + 2
	case 0x03:
		if _, err := readFull(conn, buf[:1]); err != nil {
			return fail(err)
		}
		skip = int(buf[0]) + 2
	case 0x04:
		skip = 16 + 2
	default:
		return fail(fmt.Errorf("socks5: bad bound address type %d", buf[3]))
	}
	if _, err := readFull(conn, buf[:skip]); err != nil {
		return fail(err)
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

func readFull(conn net.Conn, buf []byte) (int, error) {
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

// checkSite loads https://target/ through the proxy and reports whether
// the site really answered (2xx/3xx). A filtering block page, TLS
// interception failure, or a dead tunnel all count as failure.
func checkSite(ctx context.Context, proxyAddr, user, pass, target string) verifyResult {
	start := time.Now()
	res := verifyResult{Target: target}
	host := target
	if !strings.Contains(host, ":") {
		host = net.JoinHostPort(target, "443")
	}
	serverName, _, _ := net.SplitHostPort(host)
	conn, err := socks5Dial(ctx, proxyAddr, user, pass, host)
	if err != nil {
		res.Err = err
		res.Latency = time.Since(start)
		return res
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	tlsConn := tls.Client(conn, tlsConfigForVerify(serverName))
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		res.Err = fmt.Errorf("tls: %w", err)
		res.Latency = time.Since(start)
		return res
	}
	req := "GET / HTTP/1.1\r\nHost: " + serverName + "\r\nUser-Agent: Mozilla/5.0\r\nAccept: text/html\r\nConnection: close\r\n\r\n"
	if _, err := tlsConn.Write([]byte(req)); err != nil {
		res.Err = err
		res.Latency = time.Since(start)
		return res
	}
	line, err := bufio.NewReader(tlsConn).ReadString('\n')
	if err != nil {
		res.Err = fmt.Errorf("read response: %w", err)
		res.Latency = time.Since(start)
		return res
	}
	// HTTP/1.1 200 OK
	parts := strings.SplitN(strings.TrimSpace(line), " ", 3)
	if len(parts) < 2 {
		res.Err = fmt.Errorf("bad response %q", strings.TrimSpace(line))
		res.Latency = time.Since(start)
		return res
	}
	res.Status, _ = strconv.Atoi(parts[1])
	res.Latency = time.Since(start)
	res.OK = res.Status >= 200 && res.Status < 400
	if !res.OK {
		res.Err = fmt.Errorf("http status %d", res.Status)
	}
	return res
}

// checkAllSites checks every target in parallel; all must pass.
func checkAllSites(ctx context.Context, proxyAddr, user, pass string, targets []string) []verifyResult {
	// Sequential (v17): parallel checks open several SOCKS channels
	// at once on a fragile meek data channel; Android has no verify
	// traffic at all, so keep ours minimal and status-only.
	results := make([]verifyResult, len(targets))
	for i, t := range targets {
		cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		results[i] = checkSite(cctx, proxyAddr, user, pass, t)
		cancel()
	}
	return results
}

func allVerified(results []verifyResult) bool {
	if len(results) == 0 {
		return false
	}
	for _, r := range results {
		if !r.OK {
			return false
		}
	}
	return true
}
