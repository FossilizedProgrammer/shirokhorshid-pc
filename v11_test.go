package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Android BeastModeWorkersPreference range is 10..250 (default 30);
// v14 restored the full range with the Android slider.
func TestBeastWorkerMigrationV11(t *testing.T) {
	s := defaultSettings()
	s.BeastWorkers = 60
	s.applyEmbeddedDefaults()
	if s.BeastWorkers != 60 {
		t.Fatalf("workers 60 changed to %d, want kept 60 (Android range)", s.BeastWorkers)
	}
	s.BeastWorkers = 30
	cfg, err := buildCoreConfig(s, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if cfg["ConnectionWorkerPoolSize"] != 30 || cfg["ConnectionWorkerPoolMaxSize"] != 30 {
		t.Fatalf("config workers = %v/%v, want 30/30",
			cfg["ConnectionWorkerPoolSize"], cfg["ConnectionWorkerPoolMaxSize"])
	}
	// Even a hand-edited settings value above the cap is clamped in
	// the generated config.
	s.BeastWorkers = 999
	cfg, _ = buildCoreConfig(s, t.TempDir())
	if cfg["ConnectionWorkerPoolSize"] != 250 {
		t.Fatalf("config workers = %v, want capped 250", cfg["ConnectionWorkerPoolSize"])
	}
}

func TestBackoffV11(t *testing.T) {
	if nextBackoff(2*time.Second) != 4*time.Second || nextBackoff(20*time.Second) != 30*time.Second {
		t.Fatal("backoff wrong")
	}
}

// Fake core crashes after establishing a tunnel (like the v10 fatal
// sync unlock); the supervisor must restart it and return to
// Connected instead of leaving a dead app.
func TestCoreCrashSupervisionV11(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	counter := filepath.Join(dir, "runs")
	script := filepath.Join(dir, "fake-core.sh")
	body := "#!/bin/sh\n" +
		"n=$(cat " + counter + " 2>/dev/null || echo 0); n=$((n+1)); echo $n > " + counter + "\n" +
		"echo '{\"noticeType\":\"ListeningSocksProxyPort\",\"data\":{\"port\":1080}}'\n" +
		"echo '{\"noticeType\":\"Tunnels\",\"data\":{\"count\":1}}'\n" +
		"if [ \"$n\" = \"1\" ]; then sleep 0.3; echo 'fatal error: sync: unlock of unlocked mutex' >&2; exit 2; fi\n" +
		"while true; do sleep 1; done\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var logs []string
	eng := NewEngine(func(l string) {
		mu.Lock()
		logs = append(logs, l)
		mu.Unlock()
	}, func(EngineState) {}, func(error) {})
	s := defaultSettings()
	s.TunnelMode = "proxy"
	s.CorePath = script
	s.DisableVerify = true
	s.NotifySound = false
	if err := eng.Start(s); err != nil {
		t.Fatal(err)
	}
	defer eng.Stop()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		data, _ := os.ReadFile(counter)
		if strings.TrimSpace(string(data)) == "2" && eng.State() == StateOn {
			mu.Lock()
			joined := strings.Join(logs, "\n")
			mu.Unlock()
			if !strings.Contains(joined, "restarting core") {
				t.Fatalf("no restart logged:\n%s", joined)
			}
			return // restarted and Connected again
		}
		time.Sleep(100 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	t.Fatalf("core not restarted/reconnected; state=%v logs:\n%s", eng.State(), strings.Join(logs, "\n"))
}
