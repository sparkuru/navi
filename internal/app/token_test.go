package app

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"navi/internal/control"
	"navi/internal/core"
	"navi/internal/proto"
	"navi/internal/relay"
)

// TestTokenRunRevoke runs the whole chain: token server -> per-token relay ->
// navi client mihomo -> local upstream. Revoking the token must stop the
// client and release the relay.
func TestTokenRunRevoke(t *testing.T) {
	if !core.Available() {
		t.Skip("mihomo core not available")
	}
	t.Setenv("TMPDIR", t.TempDir())
	dataDir := t.TempDir()

	corePath, err := core.Resolve(filepath.Join(dataDir, "core"))
	if err != nil {
		t.Fatal(err)
	}
	ports, err := relay.NewPortPool(34000, 34050)
	if err != nil {
		t.Fatal(err)
	}
	prov, err := relay.NewProcess(relay.ProcessOptions{
		CorePath: corePath,
		Host:     "127.0.0.1",
		Ports:    ports,
		WorkDir:  filepath.Join(dataDir, "relays"),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer prov.Close()

	store, err := control.Open(filepath.Join(dataDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	ctl, err := control.NewServer(control.ServerOptions{
		Store:         store,
		Relay:         prov,
		AdminToken:    "admin",
		LeaseInterval: 200 * time.Millisecond,
		SessionGrace:  2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(ctl.Handler())
	defer ts.Close()

	tokenID, token, _, err := store.Issue(time.Hour, "integration")
	if err != nil {
		t.Fatal(err)
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "hello through the token relay")
	}))
	defer upstream.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	type readyInfo struct {
		info Info
		rr   *proto.RedeemResponse
	}
	ready := make(chan readyInfo, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- RunWithToken(ctx, TokenRunOptions{
			Server:     ts.URL,
			Token:      token,
			ForceMixed: true,
			OnReady: func(i Info, rr *proto.RedeemResponse) {
				ready <- readyInfo{info: i, rr: rr}
			},
		})
	}()

	var got readyInfo
	select {
	case got = <-ready:
	case err := <-errCh:
		t.Fatalf("token run failed: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("timeout waiting for token run")
	}
	if got.info.MixedPort == 0 {
		t.Fatal("mixed port was not reported")
	}

	proxyURL, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", got.info.MixedPort))
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
	}
	resp, err := client.Get(upstream.URL)
	if err != nil {
		t.Fatalf("request through token relay: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "hello through the token relay" {
		t.Fatalf("unexpected body %q", body)
	}

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/v1/admin/tokens/"+tokenID+"/revoke", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer admin")
	adminResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("revoke request: %v", err)
	}
	adminResp.Body.Close()
	if adminResp.StatusCode != http.StatusOK {
		t.Fatalf("revoke returned %s", adminResp.Status)
	}

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("client stopped without reporting the revoked token")
		}
	case <-time.After(15 * time.Second):
		t.Fatal("client did not stop after revoke")
	}

	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(got.rr.Relay.Port)))
	if err != nil {
		t.Fatalf("relay port %d was not released: %v", got.rr.Relay.Port, err)
	}
	l.Close()
}
