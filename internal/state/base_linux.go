//go:build linux

package state

import (
	"fmt"
	"os"
	"path/filepath"
)

func BaseDir() string {
	if os.Getuid() == 0 {
		return "/run/navi"
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("navi-%d", os.Getuid()))
}
