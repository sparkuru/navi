package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"navi/internal/childguard"
	"navi/internal/configgen"
	"navi/internal/core"
	"navi/internal/state"
	"navi/internal/sysproxy"
)

// Run starts mihomo, waits until it is ready, and blocks until ctx is
// canceled or the child exits. Runtime files are removed on return unless
// Keep is set.
func Run(ctx context.Context, o RunOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if o.ForceTUN && o.ForceMixed {
		return errors.New("--tun and --no-tun are mutually exclusive")
	}
	debugf := func(format string, args ...any) {
		if os.Getenv("NAVI_DEBUG") != "" {
			fmt.Fprintf(os.Stderr, "navi[debug]: "+format+"\n", args...)
		}
	}

	base := state.BaseDir()
	if err := os.MkdirAll(base, 0o700); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}

	// Run after per-session cleanup. Never remove other sessions or kept files.
	defer os.Remove(base)

	if prev, err := state.Load(); err == nil {
		if prev.Alive() {
			return fmt.Errorf("navi is already running (pid %d, mode %s); run `navi stop` first", prev.PID, prev.Mode)
		}
		fmt.Fprintf(os.Stderr, "navi: dropping stale state for pid %d\n", prev.PID)
		if err := state.Remove(); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	tun := isElevated()
	if o.ForceTUN {
		tun = true
	}
	if o.ForceMixed {
		tun = false
	}
	if tun && !isElevated() {
		return errors.New("TUN mode requires root/administrator; rerun elevated or use --no-tun")
	}
	debugf("mode: tun=%v elevated=%v", tun, isElevated())

	runDir, err := os.MkdirTemp(base, "run-")
	if err != nil {
		return fmt.Errorf("create runtime dir: %w", err)
	}
	debugf("runtime dir: %s", runDir)
	keepDir := o.Keep
	defer func() {
		if !keepDir {
			_ = removeAllRetry(runDir)
		}
	}()

	ctrlPort, err := freePort()
	if err != nil {
		return err
	}
	mixedPort := 0
	if !tun || o.MixedPort > 0 {
		if o.MixedPort > 0 {
			mixedPort = o.MixedPort
		} else if mixedPort, err = freePort(); err != nil {
			return err
		}
	}
	secret, err := randomSecret()
	if err != nil {
		return err
	}

	cfg, err := configgen.Generate(o.Profile, configgen.Options{
		TUN:            tun,
		MixedPort:      mixedPort,
		ControllerPort: ctrlPort,
		Secret:         secret,
		LogLevel:       o.LogLevel,
	})
	if err != nil {
		return err
	}
	configPath := filepath.Join(runDir, "config.yaml")
	if err := os.WriteFile(configPath, cfg, 0o600); err != nil {
		return err
	}
	debugf("config written: %s", configPath)

	extractDir, err := coreDir(runDir)
	if err != nil {
		return err
	}
	if extractDir != runDir {
		defer func() {
			if extractDir != "" {
				_ = removeAllRetry(extractDir)
			}
		}()
	}
	corePath, err := core.Resolve(extractDir)
	if err != nil {
		return err
	}
	debugf("core: %s", corePath)

	logPath := filepath.Join(runDir, "mihomo.log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()

	cmd := exec.Command(corePath, "-d", runDir, "-f", configPath)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	// The child must not outlive navi if navi is killed.
	cmd.SysProcAttr = sysProcAttr()
	guard, guardErr := childguard.New()
	if guardErr != nil {
		fmt.Fprintf(os.Stderr, "navi: job object: %v\n", guardErr)
	} else {
		defer guard.Close()
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start mihomo: %w", err)
	}
	// Linux keeps the running executable mapped after unlink.
	if extractDir != runDir && os.RemoveAll(extractDir) == nil {
		extractDir = ""
	}
	if guardErr == nil {
		if err := guard.Attach(cmd.Process); err != nil {
			fmt.Fprintf(os.Stderr, "navi: attach child to job: %v\n", err)
		}
	}
	debugf("child started: pid %d", cmd.Process.Pid)

	waitCh := make(chan error, 1)
	childDone := make(chan struct{})
	go func() {
		waitCh <- cmd.Wait()
		close(childDone)
	}()

	mode := ModeMixed
	if tun {
		mode = ModeTUN
	}
	st := &state.State{
		Version:    state.Version,
		PID:        cmd.Process.Pid,
		RunnerPID:  os.Getpid(),
		RunDir:     runDir,
		ConfigPath: configPath,
		LogPath:    logPath,
		Controller: "127.0.0.1:" + strconv.Itoa(ctrlPort),
		Secret:     secret,
		Mode:       mode,
		MixedPort:  mixedPort,
		CorePath:   corePath,
		StartedAt:  time.Now(),
		ExpiresAt:  o.ExpiresAt,
		Server:     o.Server,
		Keep:       o.Keep,
	}
	if err := state.Save(st); err != nil {
		gracefulStop(st)
		stopChild(cmd, waitCh)
		return fmt.Errorf("save state: %w", err)
	}
	debugf("state saved; waiting for controller %s", st.Controller)

	readyCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	readyErr := waitReady(readyCtx, st.Controller, st.Secret, childDone)
	cancel()
	if readyErr != nil {
		gracefulStop(st)
		stopChild(cmd, waitCh)
		_ = state.Remove()
		return fmt.Errorf("%w; see %s\n%s", readyErr, logPath, tailFile(logPath, 20))
	}
	debugf("mihomo ready")

	if o.SystemProxy && !tun && mixedPort > 0 && sysproxy.Supported() {
		if snap, err := sysproxy.Capture(); err != nil {
			fmt.Fprintf(os.Stderr, "navi: capture system proxy: %v\n", err)
		} else {
			st.SystemProxy = snap
			if err := state.Save(st); err != nil {
				fmt.Fprintf(os.Stderr, "navi: save system proxy snapshot: %v\n", err)
			}
			if err := sysproxy.Apply("127.0.0.1:" + strconv.Itoa(mixedPort)); err != nil {
				fmt.Fprintf(os.Stderr, "navi: apply system proxy: %v\n", err)
			} else {
				debugf("system proxy -> 127.0.0.1:%d", mixedPort)
			}
			defer restoreSystemProxy(st)
		}
	}

	if o.OnReady != nil {
		o.OnReady(Info{
			Mode:       mode,
			MixedPort:  mixedPort,
			Controller: st.Controller,
			LogPath:    logPath,
			RunDir:     runDir,
		})
	}

	var runErr error
	select {
	case <-ctx.Done():
		gracefulStop(st)
		stopChild(cmd, waitCh)
	case <-childDone:
		err := <-waitCh
		if _, statErr := os.Stat(filepath.Join(runDir, "stopping")); statErr == nil {
			fmt.Fprintln(os.Stderr, "navi: stopped by request")
			break
		}
		switch {
		case isGracefulExit(err):
			fmt.Fprintln(os.Stderr, "navi: mihomo stopped by signal")
		case err != nil:
			runErr = fmt.Errorf("mihomo exited: %w; see %s", err, logPath)
		default:
			fmt.Fprintln(os.Stderr, "navi: mihomo exited")
		}
	}

	if err := state.Remove(); err != nil && runErr == nil {
		runErr = err
	}
	if o.Keep {
		keepDir = true
		fmt.Fprintf(os.Stderr, "navi: kept runtime directory %s\n", runDir)
	}
	return runErr
}

func stopChild(cmd *exec.Cmd, waitCh <-chan error) {
	if cmd.Process == nil {
		return
	}
	_ = terminate(cmd.Process)
	select {
	case <-waitCh:
		return
	case <-time.After(10 * time.Second):
	}
	_ = cmd.Process.Kill()
	select {
	case <-waitCh:
	case <-time.After(5 * time.Second):
	}
}
