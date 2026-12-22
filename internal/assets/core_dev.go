//go:build !bundled

package assets

import "embed"

//go:embed core
var coreFS embed.FS
