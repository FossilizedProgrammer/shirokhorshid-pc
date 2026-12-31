//go:build linux

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
)

// userError carries an i18n key so the GUI can show the failure in the
// user's language while logs keep the technical detail.
type userError struct {
	key    string
	detail string
}

func (e *userError) Error() string {
	if e.detail != "" {
		return e.key + ": " + e.detail
	}
	return e.key
}

var errNeedElevation = &userError{key: "err_admin"}

func isElevated() bool { return os.Geteuid() == 0 }

// preflightElevation asks for the admin password up front (like Android's
// VPN permission dialog at connect time) instead of relaunching the whole
// GUI as root. v3 relaunched itself via pkexec and exited immediately;
// when pkexec then failed (no polkit agent, cancelled, root GUI cannot
// open the display) the app simply vanished. Now only zeptun is elevated
// and any failure is reported in the UI with the app staying open.
func preflightElevation() error {
	if isElevated() {
		return nil
	}
	pkexec, err := exec.LookPath("pkexec")
	if err != nil {
		return &userError{key: "err_no_pkexec", detail: "pkexec not found in PATH"}
	}
	// Prompt now; polkit's auth_admin_keep normally caches this for the
	// zeptun helper launch a short while later.
	cmd := exec.Command(pkexec, "/bin/true")
	out, err := cmd.CombinedOutput()
	if err != nil {
		code := -1
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
		return &userError{key: "err_admin_denied",
			detail: fmt.Sprintf("pkexec exit %d: %s", code, strings.TrimSpace(string(out)))}
	}
	return nil
}

// zeptunCommand builds the zeptun process: directly when already root,
// otherwise via pkexec running this binary's --zeptun-helper as root.
// The returned stdin pipe is the disconnect channel (close = stop).
func zeptunCommand(ctx context.Context, bin, cfgPath string) (*exec.Cmd, io.WriteCloser, error) {
	var cmd *exec.Cmd
	if isElevated() {
		cmd = exec.CommandContext(ctx, bin, "run", "-c", cfgPath)
	} else {
		pkexec, err := exec.LookPath("pkexec")
		if err != nil {
			return nil, nil, &userError{key: "err_no_pkexec", detail: "pkexec not found in PATH"}
		}
		self, err := os.Executable()
		if err != nil {
			return nil, nil, err
		}
		cmd = exec.CommandContext(ctx, pkexec, self, "--zeptun-helper", bin, cfgPath)
	}
	prepareCmd(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	return cmd, stdin, nil
}

// mapZeptunExit translates pkexec exit codes (126 = auth dismissed,
// 127 = not authorized / no agent) into a user-facing error.
func mapZeptunExit(err error) error {
	if err == nil {
		return nil
	}
	if ee, ok := err.(*exec.ExitError); ok && !isElevated() {
		if ee.ExitCode() == 126 || ee.ExitCode() == 127 {
			return &userError{key: "err_admin_denied",
				detail: fmt.Sprintf("pkexec exit %d", ee.ExitCode())}
		}
	}
	return err
}

// trayAvailable reports whether a StatusNotifier watcher exists; without
// one fyne.io/systray only prints an error, so skip the tray quietly.
func trayAvailable() bool {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return false
	}
	conn, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	var has bool
	err = conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0,
		"org.kde.StatusNotifierWatcher").Store(&has)
	if err == nil && has {
		return true
	}
	// Some desktops use the freedesktop name.
	err = conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0,
		"org.freedesktop.StatusNotifierWatcher").Store(&has)
	return err == nil && has
}

func signalChild(cmd *exec.Cmd) {
	if cmd != nil && cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	}
}

func prepareCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func stopCmd(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	done := make(chan struct{})
	go func() { _, _ = cmd.Process.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
