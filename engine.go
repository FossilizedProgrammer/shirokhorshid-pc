package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type EngineState int

const (
	StateOff EngineState = iota
	StateStarting
	StateOn
)

type Engine struct {
	mu         sync.Mutex
	state      EngineState
	startedAt  time.Time
	cancel     context.CancelFunc
	coreProc   *exec.Cmd
	coreCancel context.CancelFunc
	// coreDone receives the core process exit (crash or stop) for the
	// current attempt; the supervisor restarts the core on unexpected
	// death instead of leaving a dead app (v10 heavy-filtering log:
	// core fatal sync unlock, app sat in verify loop forever).
	coreDone chan error
	// tunnelCount is the core's active tunnel count (Tunnels notice).
	// Android reflects onConnecting/onConnected as tunnels come and go;
	// the desktop must not sit green, or in the verify loop, on a dead
	// tunnel while the core reconnects underneath.
	tunnelCount   int
	tunnelChanged chan struct{}
	zepProc       *exec.Cmd
	zepStdin      io.WriteCloser
	zepDone       chan struct{}
	zepErr        error
	onLog         func(string)
	onState       func(EngineState)
	onError       func(error)
	onNotice      func(string) // i18n key, "" clears
	phase         string       // connecting | verifying
	verified      bool
	notifySnd     bool
	sent          int64
	received      int64
	// connected is the server of the active tunnel, from the core
	// ConnectedServerHash notice (code/region/protocol only — the core
	// deliberately emits no IP, tag or diagnostic ID there).
	connected ConnectedServerInfo
	onServer  func() // connected server changed; GUI refresh
	// v15 recovery: tactics limit from CandidateServers notice and
	// dead-tunnel restart count drive fresh-tactics / no-tactics
	// attempts when Auto is stuck on meek-only dead paths.
	tacticsLimit []string
	// sessionExclude: server codes skipped via "Try other servers"
	// this connection session (v24); reset on each fresh Start so a
	// normal reconnect returns to Android pinned priority.
	sessionExclude []string
	// deadCode/deadFails: v28 dead-server loop guard. Core affinity
	// reconnects the same server after every tunnel loss; if that
	// server repeatedly fails verification (John's log: XH6P6W SSH,
	// tunnel lost ~every 90s, same server again), session-exclude it
	// and restart establishment instead of looping forever.
	deadCode  string
	deadFails int
	// restartReq asks verifyAndServe to return so the supervisor
	// restarts the core (user pressed "Try other servers").
	restartReq    chan struct{}
	userStop      bool
	lostSndPlayed bool
}

// ConnectedServerInfo is what the core reports about the active
// tunnel's server: salted 6-char code, region, protocol.
type ConnectedServerInfo struct {
	Code     string
	Region   string
	Protocol string
}

func NewEngine(onLog func(string), onState func(EngineState), onError func(error)) *Engine {
	return &Engine{onLog: onLog, onState: onState, onError: onError,
		tunnelChanged: make(chan struct{}, 1), restartReq: make(chan struct{}, 1)}
}

// setTunnelCount records the core Tunnels notice. Losing the last
// tunnel after verification reverts Connected -> Connecting (Android
// onConnecting) until a tunnel returns and sites verify again.
func (e *Engine) setTunnelCount(n int) {
	e.mu.Lock()
	was := e.tunnelCount
	e.tunnelCount = n
	verified := e.verified
	if n == 0 && verified {
		e.verified = false
		e.phase = "verifying"
	}
	if n == 0 {
		e.connected = ConnectedServerInfo{}
	}
	e.mu.Unlock()
	if was > 0 && n == 0 {
		e.logf("core: tunnel lost; core is reconnecting")
		if verified {
			e.setState(StateStarting)
			e.mu.Lock()
			play := e.notifySnd && !e.userStop && !e.lostSndPlayed
			if play {
				e.lostSndPlayed = true
			}
			e.mu.Unlock()
			if play {
				go playLostChime(e.logf)
			}
		}
	}
	select {
	case e.tunnelChanged <- struct{}{}:
	default:
	}
}

func (e *Engine) coreDoneChan() chan error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.coreDone
}

// coreExited non-blockingly reports whether the core process died.
// Note: consuming the exit here is fine; stopCore tolerates it.
func (e *Engine) coreExited() (error, bool) {
	ch := e.coreDoneChan()
	if ch == nil {
		return nil, false
	}
	select {
	case err := <-ch:
		return err, true
	default:
		return nil, false
	}
}

func (e *Engine) tunnelsActive() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.tunnelCount > 0
}

// ConnectedServer returns the active tunnel's server, if known.
func (e *Engine) ConnectedServer() ConnectedServerInfo {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.connected
}

// TryOtherServers implements the v24 home button: the user is
// connected but unhappy with speed, so exclude the current server
// (plus every server already skipped this session) and restart core
// establishment to land on another server. Pressing again after the
// next connection skips that server too, walking through fresh
// servers batch by batch. Pinned priority is ignored for these
// attempts (see coreAttemptOpts.sessionExclude); pins/history on
// disk are not modified. Returns false when not connected to a known
// server (button is only shown then, this is belt-and-braces).
func (e *Engine) TryOtherServers() bool {
	e.mu.Lock()
	code := e.connected.Code
	if e.state == StateOff || code == "" {
		e.mu.Unlock()
		return false
	}
	found := false
	for _, c := range e.sessionExclude {
		if c == code {
			found = true
		}
	}
	if !found {
		e.sessionExclude = append(e.sessionExclude, code)
	}
	excluded := append([]string{}, e.sessionExclude...)
	e.mu.Unlock()
	e.logf("user: try other servers; excluding %v this session, restarting core establishment", excluded)
	e.setState(StateStarting)
	select {
	case e.restartReq <- struct{}{}:
	default:
	}
	return true
}

// sessionExcluded returns a copy of the skipped-server list.
func (e *Engine) sessionExcluded() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string{}, e.sessionExclude...)
}

// noteVerifyOutcome tracks consecutive failed verification rounds on
// the same server. Returns the code to rotate away from once it has
// failed 3 rounds in a row without a full verification success.
func (e *Engine) noteVerifyOutcome(code string, ok bool) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ok || code == "" {
		e.deadCode, e.deadFails = "", 0
		return ""
	}
	if e.deadCode == code {
		e.deadFails++
	} else {
		e.deadCode, e.deadFails = code, 1
	}
	if e.deadFails >= 3 {
		e.deadCode, e.deadFails = "", 0
		found := false
		for _, c := range e.sessionExclude {
			if c == code {
				found = true
			}
		}
		if !found {
			e.sessionExclude = append(e.sessionExclude, code)
		}
		return code
	}
	return ""
}

func (e *Engine) setConnectedServer(info ConnectedServerInfo) {
	e.mu.Lock()
	changed := e.connected != info
	e.connected = info
	cb := e.onServer
	e.mu.Unlock()
	if changed && cb != nil {
		cb()
	}
}

// coreDeadPeek reports core death without consuming coreDone.
func (e *Engine) coreDeadPeek() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.coreProc != nil && e.coreProc.ProcessState != nil
}

// waitTunnel blocks until a tunnel is active, ctx ends, or the core
// dies (then verifyAndServe's coreExited check triggers restart).
func (e *Engine) waitTunnel(ctx context.Context) bool {
	for {
		if e.tunnelsActive() {
			return true
		}
		if e.coreDeadPeek() {
			return true // let caller see coreExited and restart
		}
		select {
		case <-ctx.Done():
			return false
		case <-e.tunnelChanged:
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// Phase is "verifying" while the tunnel is up but YouTube/Facebook have
// not yet been confirmed to load through it.
func (e *Engine) Phase() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.phase
}

func (e *Engine) setPhase(p string) {
	e.mu.Lock()
	e.phase = p
	e.mu.Unlock()
}

func (e *Engine) notice(key string) {
	if e.onNotice != nil {
		e.onNotice(key)
	}
}

// fail logs a connect failure and surfaces it in the UI. The app must
// never exit or vanish on a connect error.
func (e *Engine) fail(err error) {
	e.logf("connect failed: %v", err)
	if e.onError != nil {
		e.onError(err)
	}
}

func (e *Engine) logf(format string, args ...any) {
	e.onLog(fmt.Sprintf(format, args...))
}

func (e *Engine) setState(st EngineState) {
	e.mu.Lock()
	e.state = st
	if st == StateOn {
		e.startedAt = time.Now()
	}
	if st == StateOff {
		e.startedAt = time.Time{}
	}
	e.mu.Unlock()
	e.onState(st)
}

func (e *Engine) State() EngineState {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state
}

// Stats returns cumulative bytes from core BytesTransferred notices.
func (e *Engine) Stats() (sent, received int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.sent, e.received
}

func (e *Engine) Uptime() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.startedAt.IsZero() {
		return 0
	}
	return time.Since(e.startedAt)
}

// Start runs: [psiphon core -> local SOCKS5] -> zeptun TUN.
// External mode skips the core and points zeptun at the given SOCKS5.
func (e *Engine) Start(s Settings) error {
	s.applyEmbeddedDefaults() // connect-time heal, whatever the caller read
	if e.State() != StateOff {
		return nil
	}
	if errs := s.validate(); len(errs) > 0 {
		return fmt.Errorf("invalid settings: %s", strings.Join(errs, ", "))
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.mu.Lock()
	e.cancel = cancel
	e.tunnelCount = 0
	e.connected = ConnectedServerInfo{}
	e.sessionExclude = nil
	e.userStop, e.lostSndPlayed = false, false
	e.notifySnd = s.NotifySound
	e.deadCode, e.deadFails = "", 0
	e.mu.Unlock()
	select {
	case <-e.restartReq:
	default:
	}
	e.setState(StateStarting)
	go e.run(ctx, s)
	return nil
}

func (e *Engine) run(ctx context.Context, s Settings) {
	defer func() {
		if r := recover(); r != nil {
			e.fail(fmt.Errorf("internal error (recovered): %v", r))
		}
		e.mu.Lock()
		wasVerified, notify := e.verified, e.notifySnd
		e.verified, e.phase = false, ""
		e.mu.Unlock()
		e.stopProcs()
		e.setState(StateOff)
		if wasVerified && notify {
			if ctx.Err() != nil {
				go playChime(false, e.logf) // user disconnect/cancel
			} else {
				e.mu.Lock()
				played := e.lostSndPlayed
				e.mu.Unlock()
				if !played {
					go playLostChime(e.logf)
				} // unexpected loss
			}
		}
	}()
	// VPN mode: ask for the admin password now (only zeptun is elevated;
	// the GUI stays unprivileged and open whatever happens).
	// Proxy-only mode: no TUN, no routes, no elevation at all.
	if !s.ProxyOnly() {
		if err := preflightElevation(); err != nil {
			e.fail(err)
			return
		}
	} else {
		e.logf("proxy-only mode: no TUN, no route changes, no admin prompt")
	}

	host, port, user, pass := s.Host, s.Port, s.Username, s.Password
	if s.Mode != "psiphon" {
		e.setTunnelCount(1)
		if s.ProxyOnly() {
			e.logf("proxy ready: SOCKS5 %s:%d, HTTP 127.0.0.1:%d", host, port, s.LocalHTTPPort)
		} else if err := e.startZeptun(ctx, s, host, port, user, pass); err != nil {
			if ctx.Err() == nil {
				e.fail(err)
			}
			return
		}
		e.verifyAndServe(ctx, s, host, port, user, pass)
		return
	}

	if missing := s.missingCoreRequirements(); len(missing) > 0 {
		e.logf("core not configured; missing: %s", strings.Join(missing, "; "))
		e.fail(&userError{key: "missing_core", detail: strings.Join(missing, "; ")})
		return
	}
	// v33/v12: probe the upstream itself (parallel, log-only) and
	// repeat its status every minute so a truncated log still shows
	// whether an upstream was set and whether it answered.
	e.startUpstreamPreflight(ctx, s)
	go e.repeatUpstreamStatus(ctx)
	// Supervised core loop (Android keeps its tunnel service alive and
	// reconnects; the desktop core is a child process that can crash —
	// v10 log fatal sync unlock under heavy filtering — or establish a
	// tunnel that carries no traffic). Restart the core with backoff on
	// death/dead tunnel; zeptun stays up pointing at the same local
	// SOCKS port. Status returns to Connecting, never a dead app.
	zeptunStarted := false
	backoff := 2 * time.Second
	consecutiveFailures := 0
	for {
		if ctx.Err() != nil {
			return
		}
		e.setState(StateStarting)
		socksPort, err := e.startCore(ctx, s)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			consecutiveFailures++
			e.logf("core: start failed (%v); retry %d in %s", err, consecutiveFailures, backoff)
			if consecutiveFailures >= 10 {
				e.fail(fmt.Errorf("core: %w", err))
				return
			}
			if !sleepCtx(ctx, backoff) {
				return
			}
			backoff = nextBackoff(backoff)
			continue
		}
		consecutiveFailures = 0
		host, port, user, pass = "127.0.0.1", socksPort, "", ""
		if s.ShareLAN && s.ShareUsername != "" {
			user, pass = s.ShareUsername, s.SharePassword
		}
		if !zeptunStarted {
			if s.ProxyOnly() {
				e.logf("proxy ready: SOCKS5 %s:%d, HTTP 127.0.0.1:%d", host, port, s.LocalHTTPPort)
			} else if err := e.startZeptun(ctx, s, host, port, user, pass); err != nil {
				if ctx.Err() == nil {
					e.fail(err)
				}
				return
			}
			zeptunStarted = true
		}
		reason := e.verifyAndServe(ctx, s, host, port, user, pass)
		if ctx.Err() != nil || reason == "" {
			return
		}
		// Core died or tunnel is dead: clean restart, new server round
		// with full protocol diversity (Auto/tactics, conduit fallback
		// re-evaluated in startCore, server list refresh by the core).
		if strings.HasPrefix(reason, "user:") || strings.HasPrefix(reason, "rotate:") {
			// User asked for other servers / dead-server rotation:
			// restart promptly, no
			// failure backoff growth.
			e.logf("core: %s; restarting core now", reason)
			e.mu.Lock()
			e.verified = false
			e.phase = "verifying"
			e.mu.Unlock()
			e.setState(StateStarting)
			e.stopCore()
			e.setTunnelCount(0)
			if !sleepCtx(ctx, 500*time.Millisecond) {
				return
			}
			continue
		}
		e.logf("core: %s; restarting core in %s", reason, backoff)
		e.mu.Lock()
		e.verified = false
		e.phase = "verifying"
		e.mu.Unlock()
		e.setState(StateStarting)
		e.stopCore()
		e.setTunnelCount(0)
		if !sleepCtx(ctx, backoff) {
			return
		}
		backoff = nextBackoff(backoff)
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

func nextBackoff(d time.Duration) time.Duration {
	d *= 2
	if d > 30*time.Second {
		d = 30 * time.Second
	}
	return d
}

// stopCore stops only the core process (zeptun/routes stay), waiting
// briefly for exit so the local SOCKS port is free for the restart.
func (e *Engine) stopCore() {
	e.mu.Lock()
	core, cancel, done := e.coreProc, e.coreCancel, e.coreDone
	e.coreProc, e.coreCancel, e.coreDone = nil, nil, nil
	e.mu.Unlock()
	stopCmd(core)
	if cancel != nil {
		cancel()
	}
	if done != nil && (core == nil || core.ProcessState == nil) {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	}
}

// verifyAndServe: a tunnel being up is not success — filtering can let
// a VPN connect while nothing loads. State stays Connecting (gold)
// until YouTube and Facebook really open through the SOCKS5 proxy;
// only then Connected (green) + chime. Failures keep retrying with the
// tunnel up and a notice shown; after success, re-check every 2 minutes
// and warn (without tearing down) if the sites stop opening.
// verifyAndServe returns "" when ctx ends, or a restart reason when
// the core died / the tunnel is dead (psiphon mode supervisor).
func (e *Engine) verifyAndServe(ctx context.Context, s Settings, host string, port int, user, pass string) string {
	e.mu.Lock()
	e.notifySnd = s.NotifySound
	e.mu.Unlock()
	if s.DisableVerify {
		e.logf("connectivity verification disabled in settings")
		for {
			if !e.waitTunnel(ctx) {
				return ""
			}
			if err, died := e.coreExited(); died && ctx.Err() == nil {
				return fmt.Sprintf("core process exited (%v)", err)
			}
			e.markConnected(s)
			// Stay honest if the tunnel dies: back to Connecting
			// until the core reconnects (Android onConnecting).
			for e.tunnelsActive() {
				select {
				case <-ctx.Done():
					return ""
				case err := <-e.coreDoneChan():
					if ctx.Err() == nil {
						return fmt.Sprintf("core process exited (%v)", err)
					}
					return ""
				case <-e.tunnelChanged:
				case <-e.restartReq:
					return "user: try other servers"
				}
			}
			if ctx.Err() != nil {
				return ""
			}
		}
	}
	targets := parseVerifyTargets(s.VerifyTargets)
	proxyAddr := fmt.Sprintf("%s:%d", host, port)
	e.setPhase("verifying")
	for {
		if !e.waitTunnel(ctx) {
			return ""
		}
		if err, died := e.coreExited(); died && ctx.Err() == nil {
			return fmt.Sprintf("core process exited (%v)", err)
		}
		results := checkAllSites(ctx, proxyAddr, user, pass, targets)
		for _, r := range results {
			if r.OK {
				e.logf("verify: %s OK (HTTP %d, %s)", r.Target, r.Status, r.Latency.Round(time.Millisecond))
			} else {
				e.logf("verify: %s FAILED (%s): %v", r.Target, r.Latency.Round(time.Millisecond), r.Err)
			}
		}
		if ctx.Err() != nil {
			return ""
		}
		if err, died := e.coreExited(); died {
			return fmt.Sprintf("core process exited (%v)", err)
		}
		e.mu.Lock()
		verified := e.verified
		e.mu.Unlock()
		if allVerified(results) {
			e.notice("")
			if !verified {
				e.markConnected(s)
			}
		}
		if rotate := e.noteVerifyOutcome(e.ConnectedServer().Code, allVerified(results)); rotate != "" {
			e.logf("core: server %s failed verification 3 rounds in a row; excluding it this session and trying other servers", rotate)
			return "rotate: dead server " + rotate
		}
		// Status only (v17, Android parity): verification never
		// restarts the core or avoids servers; the core recovers
		// tunnels itself like Android. Retry in 30s until verified,
		// re-check every 2 minutes after.
		wait := 30 * time.Second
		e.mu.Lock()
		if e.verified {
			wait = 2 * time.Minute
		}
		e.mu.Unlock()
		select {
		case <-ctx.Done():
			return ""
		case err := <-e.coreDoneChan():
			if ctx.Err() == nil {
				return fmt.Sprintf("core process exited (%v)", err)
			}
			return ""
		case <-e.tunnelChanged:
		case <-e.restartReq:
			return "user: try other servers"
		case <-time.After(wait):
		}
	}
}

func (e *Engine) markConnected(s Settings) {
	e.setPhase("")
	e.mu.Lock()
	e.verified = true
	e.lostSndPlayed = false
	e.mu.Unlock()
	e.setState(StateOn)
	if s.NotifySound {
		go playChime(true, e.logf)
	}
}

// startCore runs the embedded ConsoleClient and waits for the first
// tunnel. Conduit+Auto mirrors Android's fallback timer: if no tunnel
// within ConduitTimeoutSeconds (default 180), the compartment is
// dropped and the core restarts on public conduits.
func (e *Engine) startCore(ctx context.Context, s Settings) (int, error) {
	// Bundled GeoIP by default so censored-country rejection applies
	// (Android bundles GeoLite2-Country.mmdb the same way).
	if path, err := ensureGeoIPPath(s.GeoIPPath); err != nil {
		e.logf("geoip: bundled database unavailable (%v); censored-country rejection inactive", err)
	} else {
		if s.GeoIPPath == "" {
			e.logf("geoip: using bundled country database %s", path)
		}
		s.GeoIPPath = path
	}
	if conduitInUse(s) && s.ConduitMode == "auto" && !conduitFallbackApplies(s) {
		e.logf("conduit auto: no compartment ID configured (not published); already on public conduits")
	}
	// Android has NO establishment deadline: the core keeps trying
	// (on heavy filtering Android connects slowly, well past 180s).
	// The desktop used to kill and restart the core every 180s,
	// resetting tactics/DSL progress each time (v15 log: restarts at
	// ~2-minute intervals, never connecting). Now an attempt runs
	// until it connects or the user cancels, with two bounded
	// exceptions: the Android conduit-fallback timer, and one
	// meek-stuck recovery restart (below).
	if conduitFallbackApplies(s) {
		timeout := time.Duration(s.ConduitTimeoutSeconds) * time.Second
		port, err, timedOut := e.startCoreAttempt(ctx, s, false, timeout, false)
		if err == nil {
			return port, nil
		}
		if !timedOut || ctx.Err() != nil {
			return 0, err
		}
		e.logf("conduit: no tunnel within %s on compartment conduits; falling back to public conduits (Android fallback)", timeout)
		port, err, _ = e.startCoreAttempt(ctx, s, true, 0, false)
		return port, err
	}
	port, err, _ := e.startCoreAttempt(ctx, s, false, 0, false)
	return port, err
}

// startCoreAttempt launches one core process. timedOut reports that
// the deadline hit with no tunnel (conduit fallback trigger), as
// opposed to a hard failure.
// settingsForAttempt re-reads the user's disable-timeouts choice from
// persisted settings before EVERY connection attempt (first try,
// reconnect, core restart, conduit fallback), so toggling it in
// Options takes effect on the next attempt without restarting the app.
func settingsForAttempt(s Settings) Settings {
	s.DisableTimeouts = loadSettings().DisableTimeouts
	return s
}

func (e *Engine) startCoreAttempt(ctx context.Context, s Settings, conduitFallback bool, timeout time.Duration, meekWatchdog bool) (int, error, bool) {
	s = settingsForAttempt(s)
	bin, err := resolveBinary(s.CorePath, embeddedCoreName, embeddedCore)
	if err != nil {
		return 0, err, false
	}
	dir := configDir()
	dataRoot, reset, err := ensureCoreDataFresh(s)
	if err != nil {
		return 0, err, false
	}
	if reset {
		e.logf("core: identity changed since connection data was learned; stale tactics/affinity archived, tactics will relearn")
	}
	cfgJSON, err := marshalCoreConfigOpts(s, dataRoot, coreAttemptOpts{conduitFallback: conduitFallback, disableTactics: false, sessionExclude: e.sessionExcluded()})
	if err != nil {
		return 0, err, false
	}
	if _, redacted, err := effectiveUpstreamProxy(s); err == nil && redacted != "" {
		e.logf("upstream proxy: %s", redacted)
	} else if err == nil {
		e.logf("upstream proxy: none (direct connection)")
	}
	cfgPath := filepath.Join(dir, "psiphon-core.json")
	if err := os.WriteFile(cfgPath, cfgJSON, 0o600); err != nil {
		return 0, err, false
	}
	args := []string{"-config", cfgPath, "-dataRootDirectory", dataRoot}
	if listPath, err := ensureEmbeddedServerListPath(s.EmbeddedServerListFile); err == nil && listPath != "" {
		args = append(args, "-serverList", listPath)
	} else if err != nil {
		e.logf("embedded server list unavailable: %v", err)
	}
	e.logf("$ %s %s", bin, strings.Join(args, " "))
	attemptCtx, attemptCancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(attemptCtx, bin, args...)
	prepareCmd(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		attemptCancel()
		return 0, err, false
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		attemptCancel()
		return 0, err, false
	}
	e.mu.Lock()
	e.coreProc = cmd
	e.coreCancel = attemptCancel
	e.mu.Unlock()

	var portMu sync.Mutex
	socksPort := s.LocalSocksPort
	if s.ShareLAN && s.ShareSocksPort > 0 {
		socksPort = s.ShareSocksPort
	}
	getPort := func() int { portMu.Lock(); defer portMu.Unlock(); return socksPort }
	ready := make(chan struct{}, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := sc.Text()
			n, ok := parseNotice(line)
			if !ok {
				if strings.TrimSpace(line) != "" {
					e.logf("core: %s", line)
				}
				continue
			}
			switch n.NoticeType {
			case "ListeningSocksProxyPort":
				if p, ok := n.Data["port"].(float64); ok {
					portMu.Lock()
					socksPort = int(p)
					portMu.Unlock()
				}
				e.logf("core: SOCKS5 listening on 127.0.0.1:%d", getPort())
			case "Tunnels":
				if c, ok := n.Data["count"].(float64); ok {
					e.setTunnelCount(int(c))
					if c >= 1 {
						e.logf("core: tunnel established")
						select {
						case ready <- struct{}{}:
						default:
						}
					}
				}
			case "CandidateServers":
				if arr, ok := n.Data["limitTunnelProtocols"].([]any); ok {
					var ps []string
					for _, v := range arr {
						if str, ok := v.(string); ok {
							ps = append(ps, str)
						}
					}
					e.mu.Lock()
					e.tacticsLimit = ps
					e.mu.Unlock()
					if meekOnlyProtocols(ps) {
						e.logf("core: tactics limit protocols to meek variants %v", ps)
					}
				}
				e.logf("core: %s", line)
			case "BytesTransferred":
				e.mu.Lock()
				if v, ok := n.Data["sent"].(float64); ok {
					e.sent += int64(v)
				}
				if v, ok := n.Data["received"].(float64); ok {
					e.received += int64(v)
				}
				e.mu.Unlock()
			case "ConnectedServerHash":
				// Android ServerHistoryStore.onConnectedServerHash.
				hash, _ := n.Data["hash"].(string)
				region, _ := n.Data["region"].(string)
				protocol, _ := n.Data["protocol"].(string)
				var supported []string
				if arr, ok := n.Data["supportedProtocols"].([]any); ok {
					for _, v := range arr {
						if str, ok := v.(string); ok {
							supported = append(supported, str)
						}
					}
				}
				// Always record: history/pins are the Servers UI, and
				// Android keeps server history unconditionally.
				recordConnectedServer(hash, region, protocol, supported)
				e.setConnectedServer(ConnectedServerInfo{Code: hash, Region: region, Protocol: protocol})
				e.logf("core: connected server %s region %s protocol %s", hash, region, protocol)
			case "ConnectedServerRegion":
				if r, ok := n.Data["serverRegion"].(string); ok && r != "" {
					cur := e.ConnectedServer()
					if cur.Code != "" && cur.Region == "" {
						cur.Region = r
						e.setConnectedServer(cur)
					}
				}
			case "ActiveTunnel":
				if pr, ok := n.Data["protocol"].(string); ok && pr != "" {
					cur := e.ConnectedServer()
					if cur.Code != "" && cur.Protocol == "" {
						cur.Protocol = pr
						e.setConnectedServer(cur)
					}
				}
				e.logf("core: %s", line)
			case "AvailableEgressRegions":
				// Android onAvailableEgressRegions: region selector is
				// populated from the core, not a hard-coded short list
				// (upstream issue #88: not all countries shown).
				if arr, ok := n.Data["regions"].([]any); ok {
					var regs []string
					for _, v := range arr {
						if str, ok := v.(string); ok && str != "" {
							regs = append(regs, str)
						}
					}
					if len(regs) > 0 {
						saveAvailableRegions(regs)
					}
				}
				e.logf("core: %s", line)
			case "EstablishedTunnel":
				e.logf("core: established tunnel %v", n.Data)
			default:
				e.logf("core: %s", line)
			}
		}
	}()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	e.mu.Lock()
	e.coreDone = done
	e.mu.Unlock()

	var deadline <-chan time.Time
	if timeout > 0 {
		deadline = time.After(timeout)
	}
	for {
		select {
		case <-ready:
			return getPort(), nil, false
		case err := <-done:
			attemptCancel()
			if ctx.Err() != nil {
				return 0, ctx.Err(), false
			}
			return 0, fmt.Errorf("core exited before tunnel established (%v); see logs", err), false
		case <-ctx.Done():
			attemptCancel()
			return 0, ctx.Err(), false
		case <-deadline:
			attemptCancel() // kill this attempt; fallback may restart public
			<-done
			e.setTunnelCount(0)
			return 0, fmt.Errorf("timed out waiting for Psiphon tunnel (%s); see logs", timeout), true
		}
	}
}

func (e *Engine) startZeptun(ctx context.Context, s Settings, host string, port int, user, pass string) error {
	bin, err := resolveBinary(s.ZeptunPath, embeddedZeptunName, embeddedZeptun)
	if err != nil {
		return err
	}
	// wintun.dll must sit next to zeptun.exe on Windows; extraction does that.
	cfgPath := filepath.Join(configDir(), "zeptun.toml")
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(cfgPath, []byte(renderZeptunTOML(s, host, port, user, pass)), 0o600); err != nil {
		return err
	}
	if isElevated() {
		e.logf("$ %s run -c %s", bin, cfgPath)
	} else {
		e.logf("$ pkexec <app> --zeptun-helper %s %s (only zeptun runs as root)", bin, cfgPath)
	}
	cmd, stdin, err := zeptunCommand(ctx, bin, cfgPath)
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	e.mu.Lock()
	e.zepProc, e.zepStdin, e.zepDone, e.zepErr = cmd, stdin, done, nil
	e.mu.Unlock()
	ready := make(chan struct{}, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			line := sc.Text()
			if strings.Contains(line, "helper: zeptun started") {
				select {
				case ready <- struct{}{}:
				default:
				}
				continue
			}
			e.logf("zeptun: %s", line)
		}
	}()
	go func() {
		err := cmd.Wait()
		e.mu.Lock()
		e.zepErr = err
		e.mu.Unlock()
		close(done)
	}()
	// Give zeptun a moment to fail fast (bad config / auth denied).
	// pkexec auth can take a while if the password prompt reappears, so
	// wait longer when unelevated; the prompt itself is the feedback.
	if !isElevated() {
		// Wait for the helper to actually start zeptun (password prompt
		// may take a while), then apply the short fail-fast window.
		select {
		case <-ready:
		case <-done:
			e.mu.Lock()
			err := e.zepErr
			e.mu.Unlock()
			if mapped := mapZeptunExit(err); mapped != err {
				return mapped
			}
			return fmt.Errorf("zeptun exited immediately: %v", err)
		case <-time.After(180 * time.Second):
			return &userError{key: "err_admin_denied", detail: "timed out waiting for admin authorization"}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	select {
	case <-done:
		e.mu.Lock()
		err := e.zepErr
		e.mu.Unlock()
		if mapped := mapZeptunExit(err); mapped != err {
			return mapped
		}
		return fmt.Errorf("zeptun exited immediately: %v", err)
	case <-time.After(1500 * time.Millisecond):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (e *Engine) Stop() {
	e.mu.Lock()
	e.userStop = true
	e.mu.Unlock()
	e.notice("") // cancel clears any banner immediately
	e.mu.Lock()
	cancel := e.cancel
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	e.stopProcs()
}

func (e *Engine) stopProcs() {
	e.mu.Lock()
	zep, core, stdin, done := e.zepProc, e.coreProc, e.zepStdin, e.zepDone
	coreCancel := e.coreCancel
	e.zepProc, e.coreProc, e.zepStdin, e.zepDone, e.coreCancel, e.coreDone = nil, nil, nil, nil, nil, nil
	e.mu.Unlock()
	// zeptun first: it removes TUN addresses/routes on shutdown. When it
	// runs as root via the helper we cannot signal it; closing stdin
	// tells the helper to stop it.
	if stdin != nil {
		_ = stdin.Close()
	}
	if zep != nil && done != nil {
		select {
		case <-done:
		case <-time.After(8 * time.Second):
			stopCmd(zep)
		}
	} else {
		stopCmd(zep)
	}
	stopCmd(core)
	if coreCancel != nil {
		coreCancel()
	}
}
