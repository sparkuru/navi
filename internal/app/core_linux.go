//go:build linux

package app

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"navi/internal/core"
)

// Keep state and configuration in the usual location even when /run is noexec.
func coreDir(runDir string) (string, error) {
	var fs unix.Statfs_t
	if err := unix.Statfs(runDir, &fs); err != nil {
		return "", err
	}
	if fs.Flags&unix.ST_NOEXEC == 0 {
		return runDir, nil
	}
	if !core.Bundled() {
		return runDir, nil
	}
	for _, base := range []string{os.TempDir(), "/tmp", "/var/tmp"} {
		if !filepath.IsAbs(base) || unix.Statfs(base, &fs) != nil || fs.Flags&unix.ST_NOEXEC != 0 {
			continue
		}
		if dir, err := os.MkdirTemp(base, "navi-core-"); err == nil {
			return dir, nil
		}
	}
	return "", fmt.Errorf("%s is mounted noexec; set TMPDIR to a writable directory that allows execution", runDir)
}
