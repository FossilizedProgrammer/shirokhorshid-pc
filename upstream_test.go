package main

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Desktop v31 / Android v10: upstream proxy normalization. The field
// used to go verbatim into the core config, so bare host:port or a
// password with special characters silently never worked.

func TestNormalizeUpstreamProxy(t *testing.T) {
	cases := []struct{ in, want, redacted string }{
		{"", "", ""},
		{"   ", "", ""},
		// Bare host:port -> http:// (reference Android behaviour).
		{"1.2.3.4:8080", "http://1.2.3.4:8080", "http://1.2.3.4:8080"},
		{"  proxy.example.com:3128  ", "http://proxy.example.com:3128", "http://proxy.example.com:3128"},
		{"1.2.3.4 : 8080", "http://1.2.3.4:8080", "http://1.2.3.4:8080"},
		{"\"1.2.3.4:8080\"", "http://1.2.3.4:8080", "http://1.2.3.4:8080"},
		{"[2001:db8::1]:8080", "http://[2001:db8::1]:8080", "http://[2001:db8::1]:8080"},
		// Credentials without scheme -> http://, percent-encoded.
		{"user:pass@1.2.3.4:8080", "http://user:pass@1.2.3.4:8080", "http://1.2.3.4:8080 (with credentials)"},
		{"user@1.2.3.4:8080", "http://user@1.2.3.4:8080", "http://1.2.3.4:8080 (with credentials)"},
		{"user:p@ss@1.2.3.4:8080", "http://user:p%40ss@1.2.3.4:8080", "http://1.2.3.4:8080 (with credentials)"},
		{"user:p:ss/word#1?x@1.2.3.4:8080", "http://user:p%3Ass%2Fword%231%3Fx@1.2.3.4:8080", "http://1.2.3.4:8080 (with credentials)"},
		{"user:my pass@1.2.3.4:8080", "http://user:my%20pass@1.2.3.4:8080", "http://1.2.3.4:8080 (with credentials)"},
		{"user:100%pass@1.2.3.4:8080", "http://user:100%25pass@1.2.3.4:8080", "http://1.2.3.4:8080 (with credentials)"},
		{"me@example.com:pass@1.2.3.4:8080", "http://me%40example.com:pass@1.2.3.4:8080", "http://1.2.3.4:8080 (with credentials)"},
		// Provider format host:port:user:pass.
		{"1.2.3.4:8080:user:pass", "http://user:pass@1.2.3.4:8080", "http://1.2.3.4:8080 (with credentials)"},
		// Explicit schemes preserved; already-encoded credentials are
		// not double-encoded; trailing slash dropped.
		{"http://user:p%40ss@1.2.3.4:8080/", "http://user:p%40ss@1.2.3.4:8080", "http://1.2.3.4:8080 (with credentials)"},
		{"HTTP://1.2.3.4:8080", "http://1.2.3.4:8080", "http://1.2.3.4:8080"},
		{"socks5://user:pass@1.2.3.4:1080", "socks5://user:pass@1.2.3.4:1080", "socks5://1.2.3.4:1080 (with credentials)"},
		{"socks5://1.2.3.4:1080", "socks5://1.2.3.4:1080", "socks5://1.2.3.4:1080"},
		{"socks4a://1.2.3.4:1080", "socks4a://1.2.3.4:1080", "socks4a://1.2.3.4:1080"},
		{"socks://1.2.3.4:1080", "socks5://1.2.3.4:1080", "socks5://1.2.3.4:1080"},
	}
	for _, c := range cases {
		got, redacted, err := normalizeUpstreamProxy(c.in)
		if err != nil {
			t.Errorf("normalize(%q): unexpected error %v", c.in, err)
			continue
		}
		if got != c.want || redacted != c.redacted {
			t.Errorf("normalize(%q) = %q, %q; want %q, %q", c.in, got, redacted, c.want, c.redacted)
		}
		// The normalized value must round-trip through url.Parse the
		// way the core parses it.
		if got != "" {
			u, perr := url.Parse(got)
			if perr != nil || u.Host == "" {
				t.Errorf("normalize(%q) = %q does not parse: %v", c.in, got, perr)
			}
		}
	}
}

func TestNormalizeUpstreamProxyInvalid(t *testing.T) {
	invalid := []string{
		"1.2.3.4",                   // missing port
		"proxy.example.com",         // missing port
		"user:pass@1.2.3.4",         // missing port with credentials
		"1.2.3.4:0",                 // port out of range
		"1.2.3.4:65536",             // port out of range
		"1.2.3.4:abc",               // non-numeric port
		":8080",                     // missing host
		"http://",                   // nothing after scheme
		"https://1.2.3.4:8080",      // core has no https upstream dialer
		"ftp://1.2.3.4:21",          // unsupported scheme
		"::1:8080",                  // unbracketed IPv6
		"bad host!:8080",            // invalid host characters
		"@1.2.3.4:8080",             // empty username
		"socks5://user:secret@host", // missing port, must not leak secret
	}
	for _, in := range invalid {
		got, _, err := normalizeUpstreamProxy(in)
		if err == nil {
			t.Errorf("normalize(%q) = %q, want error", in, got)
			continue
		}
		if strings.Contains(err.Error(), "secret") {
			t.Errorf("normalize(%q) error leaks credentials: %v", in, err)
		}
	}
}

// The generated core config must carry the normalized URL for every
// preset, including Direct (the preset the upstream proxy is most
// likely combined with).
func TestCoreConfigNormalizesUpstreamForDirect(t *testing.T) {
	s := defaultSettings()
	s.Protocol = "direct"
	s.UpstreamProxyURL = " user:p@ss word@203.0.113.7:8080 "
	cfg, err := buildCoreConfig(s, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg["UpstreamProxyURL"]; got != "http://user:p%40ss%20word@203.0.113.7:8080" {
		t.Errorf("Direct UpstreamProxyURL = %v", got)
	}
	// Invalid values fail config build with a clear, credential-free
	// error instead of reaching the core.
	s.UpstreamProxyURL = "user:secret@203.0.113.7"
	if _, err := buildCoreConfig(s, t.TempDir()); err == nil ||
		strings.Contains(err.Error(), "secret") {
		t.Errorf("invalid upstream: err = %v", err)
	}
	// Empty stays absent.
	s.UpstreamProxyURL = "  "
	cfg, err = buildCoreConfig(s, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg["UpstreamProxyURL"]; ok {
		t.Error("empty upstream must be omitted from core config")
	}
	// validate() surfaces it before connect.
	s.UpstreamProxyURL = "203.0.113.7"
	found := false
	for _, e := range s.validate() {
		if e == "upstream" {
			found = true
		}
	}
	if !found {
		t.Error("validate() must flag invalid upstream proxy")
	}
}

// A fake local HTTP upstream must receive a CONNECT with the decoded
// credentials when dialing through the normalized URL — the exact
// path the core takes (url.Parse + Proxy-Authorization from userinfo).
func TestFakeHTTPUpstreamReceivesConnect(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	type req struct{ line, auth string }
	got := make(chan req, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		br := bufio.NewReader(c)
		var r req
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if r.line == "" {
				r.line = line
			}
			if strings.HasPrefix(strings.ToLower(line), "proxy-authorization:") {
				r.auth = strings.TrimSpace(line[len("proxy-authorization:"):])
			}
			if line == "" {
				break
			}
		}
		got <- r
		fmt.Fprint(c, "HTTP/1.1 200 Connection Established\r\n\r\n")
	}()

	// User typed bare credentials with special chars in the password.
	normalized, redacted, err := normalizeUpstreamProxy("user:p@ss word@" + ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(redacted, "p@ss") {
		t.Fatalf("redacted form leaks password: %s", redacted)
	}
	u, err := url.Parse(normalized)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp", u.Host, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	pass, _ := u.User.Password()
	auth := base64.StdEncoding.EncodeToString([]byte(u.User.Username() + ":" + pass))
	fmt.Fprintf(conn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\nProxy-Authorization: Basic %s\r\n\r\n", auth)
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	status, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || !strings.Contains(status, "200") {
		t.Fatalf("CONNECT status = %q, err %v", status, err)
	}
	select {
	case r := <-got:
		if r.line != "CONNECT example.com:443 HTTP/1.1" {
			t.Errorf("upstream saw request line %q", r.line)
		}
		dec, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(r.auth, "Basic "))
		if string(dec) != "user:p@ss word" {
			t.Errorf("upstream saw credentials %q, want decoded original", dec)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("fake upstream received no CONNECT")
	}
}

// Same for SOCKS5: greeting + username/password auth + CONNECT must
// arrive at a fake local socks5 upstream using the normalized URL.
func TestFakeSocks5UpstreamReceivesConnect(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	type res struct {
		user, pass string
		addr       string
	}
	got := make(chan res, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		buf := make([]byte, 512)
		readN := func(n int) []byte {
			b := buf[:n]
			if _, err := io.ReadFull(c, b); err != nil {
				return nil
			}
			return b
		}
		greet := readN(2)
		if greet == nil || greet[0] != 5 {
			return
		}
		methods := readN(int(greet[1]))
		_ = methods
		c.Write([]byte{5, 2}) // username/password
		authHead := readN(2)
		if authHead == nil {
			return
		}
		user := string(readN(int(authHead[1])))
		plen := readN(1)
		pass := string(readN(int(plen[0])))
		c.Write([]byte{1, 0})
		reqHead := readN(4)
		if reqHead == nil || reqHead[1] != 1 {
			return
		}
		var addr string
		switch reqHead[3] {
		case 3: // domain
			l := readN(1)
			addr = string(readN(int(l[0])))
		case 1:
			addr = net.IP(readN(4)).String()
		}
		portB := readN(2)
		port := int(portB[0])<<8 | int(portB[1])
		got <- res{user, pass, fmt.Sprintf("%s:%d", addr, port)}
		c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	}()

	normalized, _, err := normalizeUpstreamProxy("socks5://user:p@ss@" + ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(normalized)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp", u.Host, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	conn.Write([]byte{5, 1, 2})
	reply := make([]byte, 2)
	if _, err := io.ReadFull(conn, reply); err != nil || reply[1] != 2 {
		t.Fatalf("socks greeting reply %v err %v", reply, err)
	}
	pass, _ := u.User.Password()
	auth := []byte{1, byte(len(u.User.Username()))}
	auth = append(auth, u.User.Username()...)
	auth = append(auth, byte(len(pass)))
	auth = append(auth, pass...)
	conn.Write(auth)
	if _, err := io.ReadFull(conn, reply); err != nil || reply[1] != 0 {
		t.Fatalf("socks auth reply %v err %v", reply, err)
	}
	host := "example.com"
	req := []byte{5, 1, 0, 3, byte(len(host))}
	req = append(req, host...)
	req = append(req, 0x01, 0xbb) // 443
	conn.Write(req)
	resp := make([]byte, 10)
	if _, err := io.ReadFull(conn, resp); err != nil || resp[1] != 0 {
		t.Fatalf("socks connect reply %v err %v", resp, err)
	}
	select {
	case r := <-got:
		if r.user != "user" || r.pass != "p@ss" || r.addr != "example.com:443" {
			t.Errorf("fake socks5 saw %+v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("fake socks5 upstream received no CONNECT")
	}
}
