package assets

import (
	_ "embed"
	"io/fs"
)

// HasCore checks availability without loading a second copy of the binary.
func HasCore(name string) bool {
	info, err := fs.Stat(coreFS, "core/"+name)
	return err == nil && info.Size() > 0 && info.Mode().IsRegular()
}

//go:embed default.yaml
var DefaultProfile []byte

// Core returns an embedded mihomo core binary by name, if one was bundled
// at build time.
func Core(name string) ([]byte, bool) {
	data, err := coreFS.ReadFile("core/" + name)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	return data, true
}
