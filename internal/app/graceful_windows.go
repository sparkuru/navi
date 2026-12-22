//go:build windows

package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"navi/internal/state"
)

// gracefulStop asks mihomo to tear down TUN through its controller before the
// process is killed. A hard kill would leave the TUN adapter and routes behind.
func gracefulStop(s *state.State) {
	if s == nil || s.ConfigPath == "" || s.Controller == "" {
		return
	}
	cfg, err := os.ReadFile(s.ConfigPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "navi: read config for TUN shutdown: %v\n", err)
		return
	}
	payload, changed, err := tunDisabledPayload(cfg)
	if err != nil || !changed {
		if err != nil {
			fmt.Fprintf(os.Stderr, "navi: build TUN shutdown payload: %v\n", err)
		}
		return
	}
	body, err := json.Marshal(map[string]string{"payload": string(payload)})
	if err != nil {
		return
	}
	req, err := http.NewRequest(http.MethodPut, "http://"+s.Controller+"/configs?force=true", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+s.Secret)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 45 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "navi: disable TUN: %v\n", err)
		return
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		fmt.Fprintf(os.Stderr, "navi: disable TUN: %s\n", resp.Status)
		return
	}
	// Give the TUN listener time to close and Windows time to drop its routes.
	time.Sleep(2 * time.Second)
	fmt.Fprintln(os.Stderr, "navi: TUN disabled")
}
