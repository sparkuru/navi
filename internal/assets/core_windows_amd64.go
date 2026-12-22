//go:build bundled

package assets

import "embed"

//go:embed core/mihomo-windows-amd64.exe
var coreFS embed.FS
