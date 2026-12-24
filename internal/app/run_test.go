package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"navi/internal/core"
)

func TestRunMixedProxy(t *testing.T) {
	if !core.Available() {
		t.Skip("mihomo core not available")
	}
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "hello through mihomo")
	}))
	defer upstream.Close()

	profile := []byte("mode: rule\nlog-level: warning\nrules:\n  - MATCH,DIRECT\n")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ready := make(chan Info, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- Run(ctx, RunOptions{
			Profile:    profile,
			ForceMixed: true,
			OnReady:    func(i Info) { ready <- i },
		})
	}()

	var info Info
	select {
	case info = <-ready:
	case err := <-errCh:
		t.Fatalf("run failed: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("timeout waiting for mihomo")
	}
	if info.MixedPort == 0 {
		t.Fatal("mixed port was not reported")
	}

	proxyURL, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", info.MixedPort))
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
	}
	resp, err := client.Get(upstream.URL)
	if err != nil {
		t.Fatalf("request through proxy: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "hello through mihomo" {
		t.Fatalf("unexpected body %q", body)
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("run returned error: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("timeout stopping mihomo")
	}
	if _, err := os.Stat(filepath.Dir(info.RunDir)); !os.IsNotExist(err) {
		t.Fatalf("runtime base still present after shutdown: %v", err)
	}
}
