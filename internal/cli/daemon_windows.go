//go:build windows

package cli

import (
	"syscall"

	"golang.org/x/sys/windows"
)

// daemonSysProcAttr detaches the background daemon from the SSH console.
func daemonSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
		HideWindow:    true,
	}
}
