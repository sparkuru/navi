package credentials

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	Version        = 1
	DefaultProfile = "default"
	DefaultName    = "credentials.json"
)

type Profile struct {
	Server  string    `json:"server"`
	Token   string    `json:"token"`
	SavedAt time.Time `json:"saved_at"`
}

type File struct {
	Version  int                `json:"version"`
	Profiles map[string]Profile `json:"profiles"`
}

func Empty() *File {
	return &File{Version: Version, Profiles: map[string]Profile{}}
}

// DefaultPath is $XDG_CONFIG_HOME/navi/credentials.json on Unix and
// %AppData%\navi\credentials.json on Windows.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "navi", DefaultName), nil
}

// Load reads and validates a credentials file. The file must be owned by the
// current user and not readable by group or others.
func Load(path string) (*File, error) {
	if err := checkPermissions(path); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if f.Version != Version {
		return nil, fmt.Errorf("unsupported credentials version %d in %s", f.Version, path)
	}
	if f.Profiles == nil {
		f.Profiles = map[string]Profile{}
	}
	return &f, nil
}

func LoadOrEmpty(path string) (*File, error) {
	f, err := Load(path)
	if errors.Is(err, os.ErrNotExist) {
		return Empty(), nil
	}
	return f, err
}

// Save writes the file atomically with mode 0600 and a 0700 parent directory.
func Save(path string, f *File) error {
	if f.Version == 0 {
		f.Version = Version
	}
	if f.Profiles == nil {
		f.Profiles = map[string]Profile{}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".credentials-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (f *File) Get(profile string) (Profile, bool) {
	p, ok := f.Profiles[profile]
	return p, ok
}

func (f *File) Set(profile string, p Profile) {
	if f.Profiles == nil {
		f.Profiles = map[string]Profile{}
	}
	f.Profiles[profile] = p
}

func (f *File) Remove(profile string) bool {
	_, ok := f.Profiles[profile]
	delete(f.Profiles, profile)
	return ok
}

// Mask keeps a token identifiable without revealing it.
func Mask(token string) string {
	if len(token) <= 8 {
		return "****"
	}
	return token[:8] + "…"
}
