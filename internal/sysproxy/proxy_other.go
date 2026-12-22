//go:build !windows

package sysproxy

func Supported() bool { return false }

func Capture() (*Snapshot, error) { return nil, ErrUnsupported }

func Apply(string) error { return ErrUnsupported }

func Restore(s *Snapshot) error { return nil }
