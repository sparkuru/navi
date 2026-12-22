//go:build linux

package state

import (
	"fmt"
	"os"
	"strings"
	"syscall"
)

// IsAlive reports whether pid is a live, non-zombie process.
func IsAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if err := syscall.Kill(pid, 0); err != nil {
		return err == syscall.EPERM
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return true
	}
	// The comm field may contain spaces, so parse after its closing paren.
	if i := strings.LastIndexByte(string(data), ')'); i >= 0 {
		fields := strings.Fields(string(data)[i+1:])
		if len(fields) > 0 && fields[0] == "Z" {
			return false
		}
	}
	return true
}
