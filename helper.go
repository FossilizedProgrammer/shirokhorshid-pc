package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

// Privileged zeptun helper (Linux, run via pkexec as root):
//
//	shir-o-khorshid --zeptun-helper <zeptun-binary> <config.toml>
//
// The GUI itself stays unprivileged. Only zeptun (TUN + routes) needs
// root. The helper owns zeptun and stops it when its stdin reaches EOF,
// so the unprivileged GUI can disconnect cleanly (it cannot signal a
// root process) and routes are restored even if the GUI dies.
func runZeptunHelper(bin, cfgPath string, stdin io.Reader, stdout io.Writer) int {
	if _, err := os.Stat(bin); err != nil {
		fmt.Fprintf(stdout, "helper: zeptun binary not found: %s\n", bin)
		return 127
	}
	if _, err := os.Stat(cfgPath); err != nil {
		fmt.Fprintf(stdout, "helper: zeptun config not found: %s\n", cfgPath)
		return 127
	}
	cmd := exec.Command(bin, "run", "-c", cfgPath)
	prepareCmd(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		fmt.Fprintf(stdout, "helper: %v\n", err)
		return 1
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(stdout, "helper: start zeptun: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, "helper: zeptun started")
	go func() {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			fmt.Fprintln(stdout, sc.Text())
		}
	}()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	stdinDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, stdin)
		close(stdinDone)
	}()
	select {
	case err := <-done:
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				return ee.ExitCode()
			}
			return 1
		}
		return 0
	case <-stdinDone:
		// GUI disconnected (or died): stop zeptun so it removes
		// TUN addresses/routes, then exit.
		signalChild(cmd)
		select {
		case <-done:
		default:
			// brief grace, then force
			for i := 0; i < 80; i++ {
				select {
				case <-done:
					return 0
				default:
				}
				time.Sleep(100 * time.Millisecond)
			}
			_ = cmd.Process.Kill()
			<-done
		}
		return 0
	}
}
