package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

// resolveBinary returns the configured path if set/exists, else extracts the
// embedded engine to <config>/bin (hash-checked) and returns that path.
func resolveBinary(configured, name string, embedded []byte) (string, error) {
	// A saved path pointing at our own extraction dir is a stale
	// leftover from an older version (v26 bug: an old core binary
	// built with an incompatible Go kept being used and panicked
	// at startup). Treat it as "embedded" so the hash-checked
	// extraction below replaces it with the bundled engine.
	if configured != "" && filepath.Dir(configured) == filepath.Join(configDir(), "bin") && filepath.Base(configured) == name {
		configured = ""
	}
	if configured != "" {
		if _, err := os.Stat(configured); err == nil {
			return configured, nil
		}
		return "", fmt.Errorf("configured binary not found: %s", configured)
	}
	dir := filepath.Join(configDir(), "bin")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	for extraName, data := range embeddedExtra {
		if err := extractIfNeeded(filepath.Join(dir, extraName), data); err != nil {
			return "", err
		}
	}
	dest := filepath.Join(dir, name)
	if err := extractIfNeeded(dest, embedded); err != nil {
		return "", err
	}
	return dest, nil
}

func extractIfNeeded(dest string, data []byte) error {
	if existing, err := os.ReadFile(dest); err == nil {
		if sha256.Sum256(existing) == sha256.Sum256(data) {
			return nil
		}
	}
	tmp := dest + ".tmp-" + hex.EncodeToString(func() []byte { h := sha256.Sum256(data); return h[:4] }())
	if err := os.WriteFile(tmp, data, 0o700); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}
