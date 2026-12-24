package app

import (
	"context"
	"fmt"
	"os"
	"time"

	"navi/internal/configgen"
	"navi/internal/proto"
	"navi/internal/session"
)

type TokenRunOptions struct {
	Server      string
	Token       string
	CAFile      string
	CAPEM       []byte
	ForceTUN    bool
	ForceMixed  bool
	MixedPort   int
	LogLevel    string
	Keep        bool
	SystemProxy bool
	OnReady     func(Info, *proto.RedeemResponse)
}

// RunWithToken redeems a token, runs mihomo against the issued relay, keeps
// the session alive with leases, and tears everything down on exit.
func RunWithToken(ctx context.Context, o TokenRunOptions) error {
	// Reject before redeeming: a new login would replace an existing session.
	if o.ForceTUN && !isElevated() {
		return fmt.Errorf("TUN 模式需要 root 或管理员权限，或使用 --no-tun")
	}
	client, err := session.NewWithCA(o.Server, o.CAFile, o.CAPEM)
	if err != nil {
		return err
	}
	rr, err := client.Redeem(ctx, o.Token)
	if err != nil {
		return fmt.Errorf("redeem token: %w", err)
	}

	profile, err := configgen.ClientProfile(rr.Relay)
	if err != nil {
		closeSession(client, rr)
		return err
	}

	leaseCtx, cancel := context.WithCancel(ctx)
	leaseErr := make(chan error, 1)
	go func() {
		err := leaseLoop(leaseCtx, client, rr)
		if err != nil {
			cancel()
		}
		leaseErr <- err
	}()

	runErr := Run(leaseCtx, RunOptions{
		Profile:     profile,
		ProfileName: "token",
		ForceTUN:    o.ForceTUN,
		ForceMixed:  o.ForceMixed,
		MixedPort:   o.MixedPort,
		LogLevel:    o.LogLevel,
		Keep:        o.Keep,
		SystemProxy: o.SystemProxy,
		Server:      o.Server,
		ExpiresAt:   rr.ExpiresAt,
		OnReady: func(i Info) {
			if o.OnReady != nil {
				snapshot := *rr
				o.OnReady(i, &snapshot)
			}
		},
	})
	cancel()
	closeSession(client, rr)

	if runErr != nil {
		return runErr
	}
	select {
	case err := <-leaseErr:
		return err
	case <-time.After(2 * time.Second):
		return nil
	}
}

func leaseLoop(ctx context.Context, c *session.Client, rr *proto.RedeemResponse) error {
	interval := time.Duration(rr.LeaseIntervalMS) * time.Millisecond
	if interval <= 0 {
		interval = 60 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			lr, err := c.Lease(ctx, rr.SessionID, rr.LeaseSecret)
			if err == nil {
				rr.ExpiresAt = lr.ExpiresAt
				continue
			}
			if session.IsGone(err) || session.IsUnauthorized(err) {
				return fmt.Errorf("token is no longer valid: %w", err)
			}
			if time.Now().After(rr.ExpiresAt) {
				return fmt.Errorf("token expired: %w", err)
			}
			fmt.Fprintf(os.Stderr, "navi: lease failed, retrying: %v\n", err)
		}
	}
}

func closeSession(c *session.Client, rr *proto.RedeemResponse) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Close(ctx, rr.SessionID, rr.LeaseSecret); err != nil &&
		!session.IsGone(err) && !session.IsUnauthorized(err) {
		fmt.Fprintf(os.Stderr, "navi: close session: %v\n", err)
	}
}
