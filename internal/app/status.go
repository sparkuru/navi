package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"navi/internal/credentials"
	"navi/internal/state"
)

// Status prints the state of the running instance and any saved login.
func Status(w io.Writer) error {
	s, err := state.Load()
	if errors.Is(err, os.ErrNotExist) {
		printLogin(w)
		fmt.Fprintln(w, "navi: not running")
		return nil
	}
	if err != nil {
		return err
	}
	if !s.Alive() {
		fmt.Fprintf(w, "navi: stale state (pid %d not running); run `navi cleanup`\n", s.PID)
		printLogin(w)
		return nil
	}

	fmt.Fprintf(w, "running: pid=%d mode=%s started=%s\n", s.PID, s.Mode, s.StartedAt.Format(time.RFC3339))
	if s.Server != "" {
		fmt.Fprintf(w, "server: %s\n", s.Server)
	}
	if !s.ExpiresAt.IsZero() {
		fmt.Fprintf(w, "expires: %s (%s remaining)\n",
			s.ExpiresAt.Local().Format(time.RFC3339),
			time.Until(s.ExpiresAt).Round(time.Second))
	}
	if s.MixedPort > 0 {
		fmt.Fprintf(w, "mixed proxy: 127.0.0.1:%d\n", s.MixedPort)
	}
	fmt.Fprintf(w, "controller: %s\n", s.Controller)
	fmt.Fprintf(w, "work dir: %s\n", s.RunDir)
	fmt.Fprintf(w, "log: %s\n", s.LogPath)
	if v, err := controllerVersion(s.Controller, s.Secret, 2*time.Second); err == nil {
		fmt.Fprintf(w, "mihomo: %s\n", v)
	} else {
		fmt.Fprintf(w, "mihomo: not answering (%v)\n", err)
	}
	return nil
}

func printLogin(w io.Writer) {
	path, err := credentials.DefaultPath()
	if err != nil {
		return
	}
	f, err := credentials.Load(path)
	if err != nil {
		return
	}
	p, ok := f.Get(credentials.DefaultProfile)
	if !ok {
		return
	}
	fmt.Fprintf(w, "logged in: %s (token %s)\n", p.Server, credentials.Mask(p.Token))
}

// IsRunning reports whether a live session is recorded in the state file.
func IsRunning() bool {
	s, err := state.Load()
	return err == nil && s.Alive()
}
