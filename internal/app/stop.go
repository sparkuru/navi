package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"navi/internal/state"
	"navi/internal/sysproxy"
)

// Stop terminates the running instance recorded in the state file and
// removes its runtime directory unless it was started with --keep.
func Stop() error {
	s, err := state.Load()
	if errors.Is(err, os.ErrNotExist) {
		fmt.Println("navi: not running")
		return nil
	}
	if err != nil {
		return err
	}
	defer os.Remove(state.BaseDir())
	if !s.Alive() {
		restoreSystemProxy(s)
		if err := state.Remove(); err != nil {
			return err
		}
		if s.RunDir != "" && !s.Keep {
			if err := removeAllRetry(s.RunDir); err != nil {
				return err
			}
		}
		fmt.Printf("navi: stale state for pid %d; cleaned\n", s.PID)
		return nil
	}

	fmt.Printf("navi: stopping pid %d (%s)\n", s.PID, s.Mode)
	if s.RunDir != "" {
		// Lets the wrapper distinguish an external stop from a crash.
		_ = os.WriteFile(filepath.Join(s.RunDir, "stopping"), nil, 0o600)
	}
	gracefulStop(s)
	proc, err := os.FindProcess(s.PID)
	if err != nil {
		return err
	}
	_ = terminate(proc)
	if !waitDead(s.PID, 10*time.Second) {
		fmt.Fprintf(os.Stderr, "navi: pid %d did not exit, killing\n", s.PID)
		_ = proc.Kill()
		if !waitDead(s.PID, 5*time.Second) {
			return fmt.Errorf("pid %d is still running", s.PID)
		}
	}
	// Let the wrapper exit and clean up first, so it can observe the
	// stopping marker and release its files.
	if s.RunnerPID > 0 && s.RunnerPID != os.Getpid() {
		waitDead(s.RunnerPID, 10*time.Second)
	}
	restoreSystemProxy(s)

	if err := state.Remove(); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(state.BaseDir(), "daemon.ready"))
	if s.RunDir != "" {
		if s.Keep {
			fmt.Printf("navi: kept runtime directory %s\n", s.RunDir)
		} else if err := removeAllRetry(s.RunDir); err != nil {
			return err
		}
	}
	fmt.Println("navi: stopped")
	return nil
}

// Cleanup stops any instance and removes leftover runtime directories.
func Cleanup() error {
	if _, err := state.Load(); err == nil {
		if err := Stop(); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	base := state.BaseDir()
	entries, err := os.ReadDir(base)
	if errors.Is(err, os.ErrNotExist) {
		fmt.Println("navi: nothing to clean")
		return nil
	}
	if err != nil {
		return err
	}
	removed := 0
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "run-") {
			if err := removeAllRetry(filepath.Join(base, e.Name())); err != nil {
				return err
			}
			removed++
		}
	}
	_ = os.Remove(filepath.Join(base, "daemon.ready"))
	_ = os.Remove(filepath.Join(base, "daemon.log"))
	_ = os.Remove(base)
	fmt.Printf("navi: cleaned %d runtime dir(s)\n", removed)
	return nil
}

func waitDead(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !state.IsAlive(pid) {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return !state.IsAlive(pid)
}

// restoreSystemProxy reverts the OS proxy settings saved at startup.
func restoreSystemProxy(s *state.State) {
	if s == nil || s.SystemProxy == nil {
		return
	}
	if err := sysproxy.Restore(s.SystemProxy); err != nil {
		fmt.Fprintf(os.Stderr, "navi: restore system proxy: %v\n", err)
		return
	}
	s.SystemProxy = nil
}

// removeAllRetry tolerates Windows holding file handles briefly after a
// process is terminated.
func removeAllRetry(path string) error {
	var err error
	for i := 0; i < 10; i++ {
		err = os.RemoveAll(path)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return err
}
