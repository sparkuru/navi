package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	ModeTUN   = "tun"
	ModeMixed = "mixed"
)

type Info struct {
	Mode       string
	MixedPort  int
	Controller string
	LogPath    string
	RunDir     string
}

type RunOptions struct {
	Profile     []byte
	ProfileName string
	ForceTUN    bool
	ForceMixed  bool
	MixedPort   int
	LogLevel    string
	Keep        bool
	SystemProxy bool
	Server      string
	ExpiresAt   time.Time
	OnReady     func(Info)
}

func randomSecret() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func controllerVersion(controller, secret string, timeout time.Duration) (string, error) {
	req, err := http.NewRequest(http.MethodGet, "http://"+controller+"/version", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("controller returned %s", resp.Status)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return strings.TrimSpace(string(body)), nil
}

func waitReady(ctx context.Context, controller, secret string, childDone <-chan struct{}) error {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	var lastErr error
	for {
		select {
		case <-ctx.Done():
			if lastErr != nil {
				return fmt.Errorf("mihomo did not become ready: %w", lastErr)
			}
			return errors.New("mihomo did not become ready in time")
		case <-childDone:
			return errors.New("mihomo exited during startup")
		case <-ticker.C:
			if _, err := controllerVersion(controller, secret, 2*time.Second); err == nil {
				return nil
			} else {
				lastErr = err
			}
		}
	}
}

func tailFile(path string, lines int) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	all := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	return strings.Join(all, "\n")
}
