//go:build windows

package app

import (
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

func sysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true}
}

// isElevated reports whether the current token has the Administrators group
// enabled (i.e. the process is elevated, not just a filtered admin token).
func isElevated() bool {
	sid, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return false
	}
	member, err := windows.GetCurrentProcessToken().IsMember(sid)
	return err == nil && member
}

// terminate hard-kills the child on Windows. A graceful shutdown needs a
// control channel, which is not implemented yet.
func terminate(p *os.Process) error {
	return p.Kill()
}

func isGracefulExit(error) bool {
	return false
}
