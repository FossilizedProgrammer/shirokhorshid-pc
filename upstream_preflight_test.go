package main

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

// v33/v12 upstream preflight: fake proxies only, no credentials in logs.

func fakeProxy(t *testing.T, handler func(net.Conn)) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go handler(c)
		}
	}()
	return ln.Addr().String()
}

func TestProbeHTTPConnectOKAnd407(t *testing.T) {
	okAddr := fakeProxy(t, func(c net.Conn) {
		defer c.Close()
		buf := make([]byte, 4096)
		_, _ = c.Read(buf)
		_, _ = c.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
	})
	res, reachable, authFailed := probeUpstreamProxy(context.Background(),
		"http://user:s3cr3tpass@"+okAddr)
	if !reachable || authFailed || !strings.Contains(res, "OK") {
		t.Errorf("200 proxy: res=%q reachable=%v authFailed=%v", res, reachable, authFailed)
	}
	if strings.Contains(res, "s3cr3tpass") || strings.Contains(res, "user") {
		t.Errorf("credentials leaked in probe result: %q", res)
	}

	authAddr := fakeProxy(t, func(c net.Conn) {
		defer c.Close()
		buf := make([]byte, 4096)
		_, _ = c.Read(buf)
		_, _ = c.Write([]byte("HTTP/1.1 407 Proxy Authentication Required\r\n\r\n"))
	})
	res, reachable, authFailed = probeUpstreamProxy(context.Background(), "http://"+authAddr)
	if !reachable || !authFailed || !strings.Contains(res, "407") {
		t.Errorf("407 proxy: res=%q reachable=%v authFailed=%v", res, reachable, authFailed)
	}
}

func TestProbeUnreachableAndSocks5(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close() // nothing listening now
	res, reachable, _ := probeUpstreamProxy(context.Background(), "http://"+addr)
	if reachable || !strings.Contains(res, "UNREACHABLE") {
		t.Errorf("closed port: res=%q reachable=%v", res, reachable)
	}

	socksAddr := fakeProxy(t, func(c net.Conn) {
		defer c.Close()
		buf := make([]byte, 512)
		n, _ := c.Read(buf) // greeting
		_ = n
		_, _ = c.Write([]byte{0x05, 0x00})
		_, _ = c.Read(buf) // CONNECT
		_, _ = c.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0})
		time.Sleep(50 * time.Millisecond)
	})
	res, reachable, authFailed := probeUpstreamProxy(context.Background(), "socks5://"+socksAddr)
	if !reachable || authFailed || !strings.Contains(res, "OK") {
		t.Errorf("socks5: res=%q reachable=%v authFailed=%v", res, reachable, authFailed)
	}
}

func TestSavedLogHeaderCarriesUpstreamStatus(t *testing.T) {
	setUpstreamStatus("upstream proxy: http://203.0.113.7:8080 (with credentials); preflight: UNREACHABLE")
	out := savedLogText([]string{"03:49:46 core: line"})
	if !strings.Contains(out, "upstream proxy: http://203.0.113.7:8080") ||
		!strings.Contains(out, appVersion) || !strings.Contains(out, "core: line") {
		t.Errorf("saved log header missing status/version:\n%s", out)
	}
	if strings.Index(out, "upstream proxy:") > strings.Index(out, "core: line") {
		t.Error("upstream status must head the saved log")
	}
	for _, lang := range []string{"fa", "en"} {
		for _, key := range []string{"upstream_unreachable", "upstream_auth_failed"} {
			if tr(lang, key) == key {
				t.Errorf("missing %s translation for %s", lang, key)
			}
		}
	}
}
