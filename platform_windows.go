//go:build windows

package main

import (
	"context"
	"io"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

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

func isElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// On Windows the GUI must run as Administrator for wintun/routes; report
// that in the UI and stay open instead of relaunching and vanishing.
func preflightElevation() error {
	if isElevated() {
		return nil
	}
	return &userError{key: "err_admin_windows"}
}

func zeptunCommand(ctx context.Context, bin, cfgPath string) (*exec.Cmd, io.WriteCloser, error) {
	if !isElevated() {
		return nil, nil, &userError{key: "err_admin_windows"}
	}
	cmd := exec.CommandContext(ctx, bin, "run", "-c", cfgPath)
	prepareCmd(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	return cmd, stdin, nil
}

func mapZeptunExit(err error) error { return err }

func trayAvailable() bool { return true }

func signalChild(cmd *exec.Cmd) {
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.Signal(windows.CTRL_BREAK_EVENT))
	}
}

func prepareCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
		HideWindow:    true,
	}
}

func stopCmd(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Signal(syscall.Signal(windows.CTRL_BREAK_EVENT))
	done := make(chan struct{})
	go func() { _, _ = cmd.Process.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		_ = cmd.Process.Kill()
	}
}

// Windows icon comes from the embedded .ico resource.
func installDesktopEntry() {}

func handlePlatformEvent(e any) {}
