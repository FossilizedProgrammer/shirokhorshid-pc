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

// Bundled country GeoIP database so InproxyRejectProxyCountryCodes
// actually applies out of the box, like Android's bundled
// GeoLite2-Country.mmdb. Android's MaxMind file is injected at build
// time with a private MAXMIND_LICENSE_KEY and is not in the public
// repo; this is the compatible public DB-IP Country Lite database
// (CC BY 4.0, see assets/geoip/LICENSE-dbip.txt), same MaxMind DB
// format with country.iso_code records that core geoip.go reads.
// Stored gzipped (4.1 MB) and extracted on first connect.
//
//go:embed assets/geoip/dbip-country-lite.mmdb.gz
var embeddedGeoIPGz []byte

// ensureGeoIPPath returns the GeoIP database path to pass to the core:
// the user's configured path if set, else the bundled database
// extracted under the config dir (hash-checked, refreshed on update).
func ensureGeoIPPath(configured string) (string, error) {
	if strings.TrimSpace(configured) != "" {
		return configured, nil
	}
	zr, err := gzip.NewReader(bytes.NewReader(embeddedGeoIPGz))
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(zr)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(configDir(), "geoip")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, "dbip-country-lite.mmdb")
	if err := extractIfNeeded(dest, data); err != nil {
		return "", err
	}
	return dest, nil
}
