//go:build windows

package relay

import (
	"os"
	"syscall"
)

func sysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true}
}

func terminate(p *os.Process) error {
	return p.Kill()
}
