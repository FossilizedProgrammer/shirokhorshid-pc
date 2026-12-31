package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// File log so a user can send diagnostics after a failure. Written to the
// config dir (always writable); path is shown in the Logs tab at startup.
var (
	logMu   sync.Mutex
	logPath string
)

func initFileLog() string {
	dir := configDir()
	_ = os.MkdirAll(dir, 0o700)
	logPath = filepath.Join(dir, "shir-o-khorshid.log")
	// Rotate crudely at ~1MB.
	if st, err := os.Stat(logPath); err == nil && st.Size() > 1<<20 {
		_ = os.Rename(logPath, logPath+".old")
	}
	fileLogf("=== shir-o-khorshid %s started (pid %d, elevated=%v) ===", appVersion, os.Getpid(), isElevated())
	return logPath
}

func fileLogf(format string, args ...any) {
	if logPath == "" {
		return
	}
	logMu.Lock()
	defer logMu.Unlock()
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
}
