//go:build windows

package credentials

import (
	"fmt"
	"os"
)

// checkPermissions only validates the file type on Windows. The file lives
// under %AppData%, which inherits the user's private profile ACL; inspecting
// the DACL is not implemented yet.
func checkPermissions(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}
	return nil
}
