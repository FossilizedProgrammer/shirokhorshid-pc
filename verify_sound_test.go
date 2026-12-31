package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeSocks5 is a minimal SOCKS5 server forwarding to a fixed target,
// standing in for the Psiphon core's local proxy.
func fakeSocks5(t *testing.T, target string) string {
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
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 512)
				if _, err := readFull(c, buf[:2]); err != nil {
					return
				}
				if _, err := readFull(c, buf[:int(buf[1])]); err != nil {
					return
				}
				c.Write([]byte{0x05, 0x00})
				if _, err := readFull(c, buf[:4]); err != nil {
					return
				}
				var skip int
				switch buf[3] {
				case 0x01:
					skip = 6
				case 0x03:
					if _, err := readFull(c, buf[:1]); err != nil {
						return
					}
					skip = int(buf[0]) + 2
				case 0x04:
					skip = 18
				}
				if _, err := readFull(c, buf[:skip]); err != nil {
					return
				}
				up, err := net.Dial("tcp", target)
				if err != nil {
					c.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
					return
				}
				defer up.Close()
				c.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0})
				go io.Copy(up, c)
				io.Copy(c, up)
			}(c)
		}
	}()
	return ln.Addr().String()
}

func TestVerifyThroughSocks(t *testing.T) {
	// Local HTTPS site; checkSite uses ServerName=target host, so use
	// the test server's cert via InsecureSkipVerify path: instead test
	// with a plain target host "127.0.0.1:port" and a TLS server whose
	// cert is for 127.0.0.1 (httptest cert has IP SANs).
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		fmt.Fprint(w, "ok")
	}))
	defer srv.Close()
	target := strings.TrimPrefix(srv.URL, "https://")
	proxy := fakeSocks5(t, target)

	// httptest cert is self-signed: temporarily trust it.
	orig := tlsConfigForVerify
	tlsConfigForVerify = func(name string) *tls.Config {
		return &tls.Config{ServerName: name, InsecureSkipVerify: true} //nolint:gosec // test only
	}
	defer func() { tlsConfigForVerify = orig }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res := checkSite(ctx, proxy, "", "", target)
	if !res.OK || res.Status != 200 {
		t.Fatalf("expected OK 200, got %+v err=%v", res, res.Err)
	}
	// Dead proxy must fail.
	res = checkSite(ctx, "127.0.0.1:1", "", "", target)
	if res.OK {
		t.Fatalf("dead proxy reported OK: %+v", res)
	}
	if !allVerified([]verifyResult{{OK: true}, {OK: true}}) ||
		allVerified([]verifyResult{{OK: true}, {OK: false}}) {
		t.Fatal("allVerified logic wrong")
	}
	if got := parseVerifyTargets(""); len(got) != 2 || got[0] != "youtube.com" {
		t.Fatalf("default targets %v", got)
	}
}

func TestChimeWAVAndPlayer(t *testing.T) {
	wav := chimeWAV(true)
	if string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" || len(wav) < 10000 {
		t.Fatalf("bad wav header/len %d", len(wav))
	}
	if string(chimeWAV(false)[:4]) != "RIFF" {
		t.Fatal("disconnect wav bad")
	}
	// Fake player captures invocation via SHIR_SOUND_PLAYER.
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	marker := filepath.Join(dir, "played.txt")
	player := filepath.Join(dir, "fake-player.sh")
	script := "#!/bin/sh\necho \"$1\" > " + marker + "\n"
	if err := os.WriteFile(player, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHIR_SOUND_PLAYER", player)
	var logs []string
	playChime(true, func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) })
	data, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("player not invoked: %v logs=%v", err, logs)
	}
	if !strings.Contains(string(data), "chime-connected.wav") {
		t.Fatalf("player got %q", data)
	}
	if len(logs) == 0 || !strings.Contains(logs[0], "chime played") {
		t.Fatalf("logs %v", logs)
	}
}
