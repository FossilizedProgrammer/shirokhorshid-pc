package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Desktop Save log (v32), like Android v5: write the visible log to a
// timestamped file in the user's Downloads folder (falling back to
// the home folder) so it can be sent for diagnosis without copying.
func saveLogToDownloads(text string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", fmt.Errorf("home folder not found")
	}
	dir := filepath.Join(home, "Downloads")
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		dir = home
	}
	name := "shir-o-khorshid-log-" + time.Now().Format("20060102-150405") + ".txt"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text+"\n"), 0o600); err != nil {
		return "", err
	}
	return path, nil
}
