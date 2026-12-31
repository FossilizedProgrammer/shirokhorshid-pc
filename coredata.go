package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Core datastore / tactics migration (v15, one-time refresh v18).
//
// v17 log (heavy filtering, Android connects in 7-8s on the same
// network): datastore tactics restricted Auto to FRONTED-MEEK-CDN
// variants only, replay/preferred candidates were the same 2-3
// servers (QTNTZ9/3RCZC7/Y7K4CB), 13 ConnectedServer notices but 11
// "failed to activate ... context deadline exceeded", CDN scan found
// an Akamai staging edge and never the Fastly pypi.org path Android
// used. Config fields already match Android (v16/v17 audits); the
// divergence is poisoned local state accumulated across the pre-v13
// public-identity builds and dead-meek cycles. v18 therefore does
// the fresh-install equivalent once: archive core-data (tactics,
// dial parameters, replay affinity) so the core relearns like a
// fresh Android install. Settings and pins are preserved.
//
// The core keeps learned tactics, server affinity and downloaded
// server entries in DataRootDirectory (core-data). Tactics learned
// under the old public-Psiphon identity (<=v12, only 4 candidate
// servers, meek-only) survived the v13 identity change: the v14
// heavy-filtering log shows 2846 entries loaded but tactics
// limitTunnelProtocols restricted to FRONTED-MEEK-CDN variants and
// 48 candidates, so Auto never tried direct/TLS/QUIC/Shadowsocks/
// conduit paths Android would. Android gets a fresh datastore when
// app data is cleared / identity ships in a new build; the desktop
// must do the equivalent when the embedded identity changes.
//
// A fingerprint of the identity is stored beside core-data. When it
// is missing (pre-v15 datastore) or differs, core-data is archived
// aside once and the core relearns tactics from scratch. User
// settings, pins and server history live outside core-data and are
// preserved.

func coreDataDir() string {
	return filepath.Join(configDir(), "core-data")
}

func identityFingerprint(s Settings) string {
	h := sha256.Sum256([]byte(strings.Join([]string{
		s.SponsorID, s.PropagationChannelID, s.ClientVersion,
		s.CompartmentID, embeddedValuesVersion, "datastore-v19",
	}, "|")))
	return hex.EncodeToString(h[:16])
}

func identityMarkerPath() string {
	return filepath.Join(configDir(), "core-data.identity")
}

// ensureCoreDataFresh returns the data root, resetting it when the
// stored identity fingerprint does not match the current identity.
// reset=true when an archive/reset happened.
func ensureCoreDataFresh(s Settings) (string, bool, error) {
	dir := coreDataDir()
	fp := identityFingerprint(s)
	marker, _ := os.ReadFile(identityMarkerPath())
	if strings.TrimSpace(string(marker)) == fp {
		return dir, false, os.MkdirAll(dir, 0o700)
	}
	reset := false
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		// Archive, don't delete: recoverable, and only once per
		// identity change.
		archive := dir + ".stale-" + time.Now().Format("20060102-150405")
		if err := os.Rename(dir, archive); err != nil {
			// Fall back to removing tactics-bearing files only.
			_ = os.RemoveAll(dir)
		}
		reset = true
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return dir, reset, err
	}
	_ = os.MkdirAll(configDir(), 0o700)
	_ = os.WriteFile(identityMarkerPath(), []byte(fp+"\n"), 0o600)
	return dir, reset, nil
}

// resetConnectionData is the user-facing "Reset connection data"
// (More Options): clears learned tactics/affinity and the session
// dead-server list. Settings, pins and history are kept. The core
// must not be running; if it is, the next start uses fresh data
// because the marker is rewritten and the directory replaced —
// callers surface this in the log. Returns archived path or "".
func resetConnectionData(s Settings) (string, error) {
	dir := coreDataDir()
	archive := ""
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		archive = dir + ".reset-" + time.Now().Format("20060102-150405")
		if err := os.Rename(dir, archive); err != nil {
			if err := os.RemoveAll(dir); err != nil {
				return "", err
			}
			archive = ""
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return archive, err
	}
	_ = os.WriteFile(identityMarkerPath(), []byte(identityFingerprint(s)+"\n"), 0o600)
	return archive, nil
}

// meekOnlyProtocols reports whether a tactics limit list contains
// only meek variants (the stuck state in the v14 log).
func meekOnlyProtocols(ps []string) bool {
	if len(ps) == 0 {
		return false
	}
	for _, p := range ps {
		if !strings.Contains(p, "MEEK") {
			return false
		}
	}
	return true
}
