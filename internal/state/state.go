package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"navi/internal/sysproxy"
)

const Version = 1

type State struct {
	Version     int                `json:"version"`
	PID         int                `json:"pid"`
	RunnerPID   int                `json:"runner_pid,omitempty"`
	RunDir      string             `json:"run_dir"`
	ConfigPath  string             `json:"config_path"`
	LogPath     string             `json:"log_path"`
	Controller  string             `json:"controller"`
	Secret      string             `json:"secret"`
	Mode        string             `json:"mode"`
	MixedPort   int                `json:"mixed_port,omitempty"`
	CorePath    string             `json:"core_path"`
	StartedAt   time.Time          `json:"started_at"`
	ExpiresAt   time.Time          `json:"expires_at,omitzero"`
	Server      string             `json:"server,omitempty"`
	SystemProxy *sysproxy.Snapshot `json:"system_proxy,omitempty"`
	Keep        bool               `json:"keep,omitempty"`
}

func Path() string {
	return filepath.Join(BaseDir(), "state.json")
}

func Load() (*State, error) {
	data, err := os.ReadFile(Path())
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parse %s: %w", Path(), err)
	}
	if s.Version != Version {
		return nil, fmt.Errorf("unsupported state version %d in %s", s.Version, Path())
	}
	return &s, nil
}

func Save(s *State) error {
	dir := BaseDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "state-*.json")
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
	return os.Rename(tmp.Name(), Path())
}

func Remove() error {
	err := os.Remove(Path())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *State) Alive() bool {
	return s.PID > 0 && IsAlive(s.PID)
}
