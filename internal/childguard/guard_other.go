//go:build !windows

package childguard

import "os"

func New() (*Guard, error) {
	return &Guard{}, nil
}

func (g *Guard) Attach(*os.Process) error {
	return nil
}

func (g *Guard) Close() error {
	return nil
}
