package core

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"navi/internal/assets"
)

func coreName() string {
	name := "mihomo-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

func Bundled() bool { return assets.HasCore(coreName()) }

// Available reports whether a core can be resolved without extracting one.
func Available() bool {
	if Bundled() {
		return true
	}
	if p := os.Getenv("MIHOMO_CORE"); p != "" {
		_, err := os.Stat(p)
		return err == nil
	}
	_, err := exec.LookPath("mihomo")
	return err == nil
}

// Resolve returns a mihomo core path, extracting an embedded core into dir
// when one is bundled. MIHOMO_CORE and PATH are used as fallbacks.
func Resolve(dir string) (string, error) {
	name := coreName()
	if data, ok := assets.Core(name); ok {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", fmt.Errorf("extract embedded core: %w", err)
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o700); err != nil {
			return "", fmt.Errorf("extract embedded core: %w", err)
		}
		return p, nil
	}
	if p := os.Getenv("MIHOMO_CORE"); p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("MIHOMO_CORE: %w", err)
		}
		return p, nil
	}
	p, err := exec.LookPath("mihomo")
	if err != nil {
		return "", errors.New("no mihomo core: run `make core-linux-amd64`, set MIHOMO_CORE, or install mihomo in PATH")
	}
	return p, nil
}
