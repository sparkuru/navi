//go:build linux

package app

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func sysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}

func isElevated() bool {
	return os.Getuid() == 0
}

func terminate(p *os.Process) error {
	return p.Signal(syscall.SIGTERM)
}

// isGracefulExit reports whether the child was stopped by a deliberate signal.
func isGracefulExit(err error) bool {
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		return false
	}
	ws, ok := ee.Sys().(syscall.WaitStatus)
	if !ok || !ws.Signaled() {
		return false
	}
	return ws.Signal() == syscall.SIGTERM || ws.Signal() == syscall.SIGINT
}
