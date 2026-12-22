//go:build !windows

package app

import "navi/internal/state"

// gracefulStop is a no-op where SIGTERM already makes mihomo clean up.
func gracefulStop(*state.State) {}
