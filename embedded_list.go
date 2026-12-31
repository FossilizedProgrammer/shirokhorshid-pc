package main

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Embedded server entry list from the official Android APK (see
// embedded_values.go for provenance): 2447 entries, gzipped, extracted
// under the config dir on first connect and passed to the core with
// -serverList, exactly the bootstrap Android starts from.
//
//go:embed assets/embedded/server_entries.txt.gz
var embeddedServerEntriesGz []byte

func ensureEmbeddedServerListPath(configured string) (string, error) {
	if strings.TrimSpace(configured) != "" {
		return configured, nil
	}
	zr, err := gzip.NewReader(bytes.NewReader(embeddedServerEntriesGz))
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(zr)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(configDir(), "embedded")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, "server_entries.txt")
	if err := extractIfNeeded(dest, data); err != nil {
		return "", err
	}
	return dest, nil
}
