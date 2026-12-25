package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"navi/internal/control"
	"navi/internal/core"
	"navi/internal/proto"
	"navi/internal/relay"
	"navi/internal/session"
)

func serveCmd(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	listen := fs.String("listen", "0.0.0.0:9443", "HTTP listen address")
	dataDir := fs.String("data", "./navi-data", "data directory (state, core, relays)")
	adminToken := fs.String("admin-token", os.Getenv("NAVI_ADMIN_TOKEN"), "admin bearer token")
	relayHost := fs.String("relay-host", "", "public host/IP clients use for relays (required)")
	relayPorts := fs.String("relay-ports", "9440-9480", "relay port range MIN-MAX")
	relayProfile := fs.String("relay-profile", "", "mihomo profile for relay instances (proxies/rules)")
	leaseInterval := fs.Duration("lease-interval", 60*time.Second, "client lease interval")
	sessionGrace := fs.Duration("session-grace", 3*time.Minute, "how long a session survives without a lease")
	sweepInterval := fs.Duration("sweep-interval", 15*time.Second, "expiry sweep interval")
	tlsCert := fs.String("tls-cert", "", "TLS certificate file")
	tlsKey := fs.String("tls-key", "", "TLS key file")
	corePath := fs.String("core", "", "mihomo core path (default: embedded core)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *adminToken == "" {
		return errors.New("--admin-token or NAVI_ADMIN_TOKEN is required")
	}
	if *relayHost == "" {
		return errors.New("--relay-host is required")
	}
	if (*tlsCert == "") != (*tlsKey == "") {
		return errors.New("--tls-cert and --tls-key must be given together")
	}
	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		return err
	}

	cp := *corePath
	if cp == "" {
		var err error
		cp, err = core.Resolve(filepath.Join(*dataDir, "core"))
		if err != nil {
			return err
		}
	}

	minPort, maxPort, err := relay.ParsePortRange(*relayPorts)
	if err != nil {
		return err
	}
	ports, err := relay.NewPortPool(minPort, maxPort)
	if err != nil {
		return err
	}

	var baseProfile []byte
	if *relayProfile != "" {
		baseProfile, err = os.ReadFile(*relayProfile)
		if err != nil {
			return err
		}
	}
	prov, err := relay.NewProcess(relay.ProcessOptions{
		CorePath:    cp,
		Host:        *relayHost,
		Ports:       ports,
		WorkDir:     filepath.Join(*dataDir, "relays"),
		BaseProfile: baseProfile,
		Method:      relay.DefaultMethod,
	})
	if err != nil {
		return err
	}

	store, err := control.Open(filepath.Join(*dataDir, "state.json"))
	if err != nil {
		return err
	}
	ctl, err := control.NewServer(control.ServerOptions{
		Store:         store,
		Relay:         prov,
		AdminToken:    *adminToken,
		LeaseInterval: *leaseInterval,
		SessionGrace:  *sessionGrace,
	})
	if err != nil {
		return err
	}
	if err := ctl.Reconcile(); err != nil {
		return err
	}

	httpSrv := &http.Server{
		Addr:              *listen,
		Handler:           ctl.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go ctl.Sweep(ctx, *sweepInterval)

	errCh := make(chan error, 1)
	go func() {
		var err error
		if *tlsCert != "" {
			err = httpSrv.ListenAndServeTLS(*tlsCert, *tlsKey)
		} else {
			fmt.Fprintln(os.Stderr, "navi: WARNING: serving plain HTTP; use TLS in production")
			err = httpSrv.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	fmt.Fprintf(os.Stderr, "navi: listening on %s (relay %s:%s)\n", *listen, *relayHost, *relayPorts)
	select {
	case err := <-errCh:
		if err != nil {
			return err
		}
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
	return ctl.Shutdown(shutdownCtx)
}

type adminOpts struct {
	server string
	token  string
	ca     string
}

func addAdminFlags(fs *flag.FlagSet) *adminOpts {
	o := &adminOpts{}
	fs.StringVar(&o.server, "server", "http://127.0.0.1:9443", "control server base URL")
	fs.StringVar(&o.token, "admin-token", os.Getenv("NAVI_ADMIN_TOKEN"), "admin bearer token")
	fs.StringVar(&o.ca, "ca", "", "extra CA certificate (PEM)")
	return o
}

func (o *adminOpts) request(ctx context.Context, method, path string, in, out any) error {
	if o.token == "" {
		return errors.New("--admin-token or NAVI_ADMIN_TOKEN is required")
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(o.server, "/")+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+o.token)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client, err := session.NewHTTPClient(o.ca)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		var e proto.Error
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			return fmt.Errorf("%s (HTTP %d)", e.Error, resp.StatusCode)
		}
		return fmt.Errorf("%s (HTTP %d)", strings.TrimSpace(string(data)), resp.StatusCode)
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

func issueCmd(args []string) error {
	fs := flag.NewFlagSet("issue", flag.ContinueOnError)
	o := addAdminFlags(fs)
	ttl := fs.Duration("ttl", 24*time.Hour, "token lifetime")
	tun := fs.Bool("tun", false, "default to TUN mode in the exported configuration (requires --output)")
	output := fs.String("output", "", "write portable JSON to a new file (requires HTTPS)")
	note := fs.String("note", "", "free-form note")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *tun && *output == "" {
		return errors.New("--tun requires --output")
	}
	var out *os.File
	var cfg portableConfig
	if *output != "" {
		if !validEndpoint(o.server) {
			return errors.New("--output requires an HTTPS --server")
		}
		cfg.Server = o.server
		cfg.Mode = "auto"
		if *tun {
			cfg.Mode = "tun"
		}
		if o.ca != "" {
			data, err := os.ReadFile(o.ca)
			if err != nil {
				return err
			}
			if bytes.Contains(data, []byte("PRIVATE KEY")) {
				return errors.New("use a certificate-only CA file")
			}
			cfg.CA = string(data)
		}
		f, err := os.OpenFile(*output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		out = f
		defer func() {
			if out != nil {
				out.Close()
				os.Remove(*output)
			}
		}()
	}
	var resp proto.IssueResponse
	if err := o.request(context.Background(), http.MethodPost, "/v1/admin/tokens",
		proto.IssueRequest{TTLSeconds: int(ttl.Seconds()), Note: *note}, &resp); err != nil {
		return err
	}
	if out != nil {
		cfg.Token = resp.Token
		if err := json.NewEncoder(out).Encode(cfg); err != nil {
			return fmt.Errorf("write config failed, revoke %s: %w", resp.ID, err)
		}
		if err := out.Close(); err != nil {
			return fmt.Errorf("close config failed, revoke %s: %w", resp.ID, err)
		}
		out = nil
		fmt.Printf("config: %s\nid: %s\nexpires: %s\n", *output, resp.ID, resp.ExpiresAt.Local().Format(time.RFC3339))
		return nil
	}
	fmt.Printf("token:   %s\nid:      %s\nexpires: %s\n", resp.Token, resp.ID, resp.ExpiresAt.Local().Format(time.RFC3339))
	fmt.Fprintln(os.Stderr, "The token is shown once. Store it securely.")
	return nil
}

func listCmd(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	o := addAdminFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	var tokens []proto.TokenView
	if err := o.request(context.Background(), http.MethodGet, "/v1/admin/tokens", nil, &tokens); err != nil {
		return err
	}
	fmt.Printf("%-20s %-19s %-19s %-6s %s\n", "ID", "EXPIRES", "REVOKED", "SESS", "NOTE")
	for _, t := range tokens {
		revoked := "-"
		if t.RevokedAt != nil {
			revoked = t.RevokedAt.Local().Format("2006-01-02 15:04:05")
		}
		fmt.Printf("%-20s %-19s %-19s %-6d %s\n",
			t.ID, t.ExpiresAt.Local().Format("2006-01-02 15:04:05"), revoked, t.ActiveSessions, t.Note)
	}
	return nil
}

func revokeCmd(args []string) error {
	fs := flag.NewFlagSet("revoke", flag.ContinueOnError)
	o := addAdminFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: navi revoke [flags] <token-id>")
	}
	if err := o.request(context.Background(), http.MethodPost,
		"/v1/admin/tokens/"+fs.Arg(0)+"/revoke", nil, nil); err != nil {
		return err
	}
	fmt.Println("revoked", fs.Arg(0))
	return nil
}
