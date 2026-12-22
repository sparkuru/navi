package assets

import _ "embed"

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
