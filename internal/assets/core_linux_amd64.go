//go:build bundled

package assets

import "embed"

//go:embed core/mihomo-linux-amd64
var coreFS embed.FS
