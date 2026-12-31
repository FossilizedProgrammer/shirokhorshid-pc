package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"
)

// ServerHistory mirrors Android ServerHistoryStore: history of servers
// this install connected to plus per-server preference (pinned / none /
// avoided). Privacy: only the salted 6-character code computed by
// tunnel-core is stored, with coarse region and protocol. Never an IP,
// server entry tag or diagnostic ID.
//
// The salt is generated once and persisted: codes are HMACs keyed by it,
// so a fresh salt per connect (the <=v8 behaviour when no manual salt
// was set) made every recorded code meaningless.
type ServerHistory struct {
	Salt    string          `json:"salt"` // base64, 32 random bytes
	Entries []ServerEntryHx `json:"entries"`
	// NextCode is the server the user explicitly chose to reconnect to
	// next (tapped in Options > Servers); tried ahead of pinned servers.
	NextCode string `json:"next_code,omitempty"`
	// CleanedV18 marks the one-time v18 cleanup of auto-recorded
	// recent servers: <=v17 recorded ConnectedServerHash for tunnels
	// that established but carried no traffic (heavy-filtering dead
	// meek tunnels), so AttemptOrder kept preferring those dead
	// servers first (v17 log: QTNTZ9/3RCZC7/Y7K4CB every cycle).
	// Pinned/avoided (explicit user choices) are kept.
	CleanedV18 bool `json:"cleaned_v18,omitempty"`
}

type ServerEntryHx struct {
	Code               string   `json:"code"`
	Region             string   `json:"region,omitempty"`
	Protocol           string   `json:"protocol,omitempty"`
	SupportedProtocols []string `json:"supported_protocols,omitempty"`
	LastUsed           int64    `json:"last_used,omitempty"` // unix seconds
	State              string   `json:"state,omitempty"`     // "" | pinned | avoided
	PinOrder           int      `json:"pin_order,omitempty"`
}

// Android ServerHistoryStore.MAX_RECENT: rolling limit on recent
// (no-preference) servers; pinned/avoided never trimmed.
const maxRecentServers = 100

var serverCodePattern = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{6}$`)

var serverHistoryMu sync.Mutex

func serverHistoryPath() string {
	return filepath.Join(configDir(), "server-history.json")
}

func newPreferenceSalt() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(b)
}

// loadServerHistory reads the store, creating and persisting a salt on
// first use. seedSalt (a manually configured settings salt) is adopted
// when the store has none yet, so codes recorded under it stay valid.
func loadServerHistory(seedSalt string) *ServerHistory {
	serverHistoryMu.Lock()
	defer serverHistoryMu.Unlock()
	return loadServerHistoryLocked(seedSalt)
}

func loadServerHistoryLocked(seedSalt string) *ServerHistory {
	h := &ServerHistory{}
	if data, err := os.ReadFile(serverHistoryPath()); err == nil {
		_ = json.Unmarshal(data, h)
	}
	if !h.CleanedV18 {
		kept := h.Entries[:0]
		for _, e := range h.Entries {
			if e.State == "pinned" || e.State == "avoided" {
				kept = append(kept, e)
			}
		}
		h.Entries = kept
		h.NextCode = ""
		h.CleanedV18 = true
		h.saveLocked()
	}
	if h.Salt == "" {
		if seedSalt != "" {
			h.Salt = seedSalt
		} else {
			h.Salt = newPreferenceSalt()
		}
		h.saveLocked()
	}
	return h
}

func (h *ServerHistory) saveLocked() {
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return
	}
	data, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return
	}
	tmp := serverHistoryPath() + ".tmp"
	if os.WriteFile(tmp, data, 0o600) == nil {
		_ = os.Rename(tmp, serverHistoryPath())
	}
}

// Preferred returns pinned codes in pin order (Android pinned()).
func (h *ServerHistory) Preferred() []string {
	var pinned []ServerEntryHx
	for _, e := range h.Entries {
		if e.State == "pinned" {
			pinned = append(pinned, e)
		}
	}
	sort.SliceStable(pinned, func(i, j int) bool { return pinned[i].PinOrder < pinned[j].PinOrder })
	out := make([]string, 0, len(pinned))
	for _, e := range pinned {
		out = append(out, e.Code)
	}
	return out
}

// Avoided returns avoided codes.
func (h *ServerHistory) Avoided() []string {
	var out []string
	for _, e := range h.Entries {
		if e.State == "avoided" {
			out = append(out, e.Code)
		}
	}
	return out
}

// PinnedEntries returns pinned servers in pin order.
func (h *ServerHistory) PinnedEntries() []ServerEntryHx {
	var out []ServerEntryHx
	for _, e := range h.Entries {
		if e.State == "pinned" {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].PinOrder < out[j].PinOrder })
	return out
}

// RecentEntries returns previously successful, non-pinned servers,
// most recent first (Options > Servers history list).
func (h *ServerHistory) RecentEntries() []ServerEntryHx {
	var out []ServerEntryHx
	for _, e := range h.Entries {
		if e.State != "pinned" {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].LastUsed > out[j].LastUsed })
	return out
}

// Entry returns the history entry for code, if any.
func (h *ServerHistory) Entry(code string) (ServerEntryHx, bool) {
	for _, e := range h.Entries {
		if e.Code == code {
			return e, true
		}
	}
	return ServerEntryHx{}, false
}

// IsPinned reports whether code is pinned.
func (h *ServerHistory) IsPinned(code string) bool {
	e, ok := h.Entry(code)
	return ok && e.State == "pinned"
}

// AttemptOrder is the connection attempt order handed to the core as
// PreferredServerEntryHashes: the user-chosen next server first, then
// pinned servers in pin order, then previously successful servers most
// recent first. The core tries preferred codes first, in list order, in
// the initial establishment round (config.go in psiphon-tunnel-core:
// "matching server entries are tried first, in list order, ahead of any
// server affinity candidate"), then searches the remaining servers.
// Avoided servers are never included.
func (h *ServerHistory) AttemptOrder() []string {
	seen := map[string]bool{}
	var out []string
	add := func(code string) {
		if code == "" || seen[code] {
			return
		}
		if e, ok := h.Entry(code); ok && e.State == "avoided" {
			return
		}
		seen[code] = true
		out = append(out, code)
	}
	add(h.NextCode)
	for _, e := range h.PinnedEntries() {
		add(e.Code)
	}
	// Android ServerHistoryStore.addToTunnelConfig sends ONLY pinned
	// codes as PreferredServerEntryHashes. Recent servers are shown
	// in the UI but never preferred: preferring them poisoned the
	// attempt order with dead servers recorded from tunnels that
	// established but carried no traffic (v21 log: same server
	// 78DBH4 first every cycle, zero bytes).
	return out
}

// setPinned pins/unpins a server and persists. Pinning a code not yet in
// history (the currently connected server before its record lands, or a
// manual code) creates the entry. New pins go after existing pins.
func setPinned(code string, pin bool) bool {
	if !serverCodePattern.MatchString(code) {
		return false
	}
	serverHistoryMu.Lock()
	defer serverHistoryMu.Unlock()
	h := loadServerHistoryLocked("")
	idx := -1
	maxOrder := 0
	for i, e := range h.Entries {
		if e.Code == code {
			idx = i
		}
		if e.State == "pinned" && e.PinOrder > maxOrder {
			maxOrder = e.PinOrder
		}
	}
	if idx < 0 {
		if !pin {
			return false
		}
		h.Entries = append(h.Entries, ServerEntryHx{Code: code})
		idx = len(h.Entries) - 1
	}
	if pin {
		if h.Entries[idx].State != "pinned" {
			h.Entries[idx].State = "pinned"
			h.Entries[idx].PinOrder = maxOrder + 1
		}
	} else {
		h.Entries[idx].State = ""
		h.Entries[idx].PinOrder = 0
	}
	h.saveLocked()
	return true
}

// setNextServer records the user's explicit reconnect choice ("" clears).
func setNextServer(code string) {
	serverHistoryMu.Lock()
	defer serverHistoryMu.Unlock()
	h := loadServerHistoryLocked("")
	h.NextCode = code
	h.saveLocked()
}

// recordConnectedServer handles a core ConnectedServerHash notice:
// {hash, region, protocol, supportedProtocols}. Records/refreshes the
// entry and trims recent history like Android onConnectedServerHash.
func recordConnectedServer(hash, region, protocol string, supported []string) {
	if !serverCodePattern.MatchString(hash) {
		return
	}
	serverHistoryMu.Lock()
	defer serverHistoryMu.Unlock()
	h := loadServerHistoryLocked("")
	now := time.Now().Unix()
	found := false
	for i := range h.Entries {
		if h.Entries[i].Code == hash {
			h.Entries[i].Region = region
			h.Entries[i].Protocol = protocol
			if supported != nil {
				h.Entries[i].SupportedProtocols = supported
			}
			h.Entries[i].LastUsed = now
			found = true
			break
		}
	}
	if !found {
		h.Entries = append(h.Entries, ServerEntryHx{
			Code: hash, Region: region, Protocol: protocol,
			SupportedProtocols: supported, LastUsed: now,
		})
	}
	// Trim recent (no-preference) entries beyond MAX_RECENT, oldest first.
	var recentIdx []int
	for i, e := range h.Entries {
		if e.State == "" {
			recentIdx = append(recentIdx, i)
		}
	}
	if len(recentIdx) > maxRecentServers {
		sort.Slice(recentIdx, func(a, b int) bool {
			return h.Entries[recentIdx[a]].LastUsed < h.Entries[recentIdx[b]].LastUsed
		})
		drop := map[int]bool{}
		for _, i := range recentIdx[:len(recentIdx)-maxRecentServers] {
			drop[i] = true
		}
		kept := h.Entries[:0]
		for i, e := range h.Entries {
			if !drop[i] {
				kept = append(kept, e)
			}
		}
		h.Entries = kept
	}
	h.saveLocked()
}
