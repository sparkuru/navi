//go:build windows

package state

import (
	"os"
	"path/filepath"
)

// BaseDir is %LocalAppData%\navi on Windows.
func BaseDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "navi")
	}
	return filepath.Join(dir, "navi")
}
