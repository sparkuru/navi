//go:build linux

package cli

import "syscall"

// daemonSysProcAttr detaches the background daemon from the terminal.
func daemonSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
