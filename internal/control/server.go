package control

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"navi/internal/proto"
	"navi/internal/relay"
)

var ErrRelayUnavailable = errors.New("relay unavailable")

type ServerOptions struct {
	Store         *Store
	Relay         relay.Provisioner
	AdminToken    string
	LeaseInterval time.Duration
	SessionGrace  time.Duration
}

type Server struct {
	store         *Store
	relay         relay.Provisioner
	adminToken    string
	leaseInterval time.Duration
	grace         time.Duration
	opMu          sync.Mutex
}

func NewServer(o ServerOptions) (*Server, error) {
	if o.Store == nil {
		return nil, errors.New("control: nil store")
	}
	if o.Relay == nil {
		return nil, errors.New("control: nil relay provisioner")
	}
	if o.AdminToken == "" {
		return nil, errors.New("control: empty admin token")
	}
	if o.LeaseInterval <= 0 {
		o.LeaseInterval = 60 * time.Second
	}
	if o.SessionGrace <= 0 {
		o.SessionGrace = 3 * time.Minute
	}
	return &Server{
		store:         o.Store,
		relay:         o.Relay,
		adminToken:    o.AdminToken,
		leaseInterval: o.LeaseInterval,
		grace:         o.SessionGrace,
	}, nil
}

// Reconcile closes sessions left active by a previous process. Relay
// children are bound to the old process lifetime, so they are gone.
func (s *Server) Reconcile() error {
	return s.store.CloseAllActive("orphaned")
}

func (s *Server) Redeem(ctx context.Context, rawToken, _ string) (*proto.RedeemResponse, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	tok, err := s.store.TokenByRaw(rawToken)
	if err != nil {
		return nil, err
	}
	for _, old := range s.store.ActiveSessionsForToken(tok.ID) {
		_ = s.relay.Destroy(ctx, old.ID)
		_ = s.store.CloseSession(old.ID, "replaced")
	}

	sessionID := newID("ss")
	leaseSecret := NewSecret("", 32)
	info, err := s.relay.Create(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRelayUnavailable, err)
	}
	sess, err := s.store.CreateSession(sessionID, tok.ID, info, Hash(leaseSecret), tok.ExpiresAt)
	if err != nil {
		_ = s.relay.Destroy(ctx, sessionID)
		return nil, err
	}
	return &proto.RedeemResponse{
		SessionID:       sess.ID,
		LeaseSecret:     leaseSecret,
		Relay:           info,
		ExpiresAt:       sess.ExpiresAt,
		LeaseIntervalMS: s.leaseInterval.Milliseconds(),
		ServerTime:      time.Now(),
	}, nil
}

func (s *Server) Lease(ctx context.Context, sessionID, leaseSecret string) (*proto.LeaseResponse, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	sess, err := s.store.Lease(sessionID, leaseSecret)
	if errors.Is(err, ErrTokenGone) {
		_ = s.relay.Destroy(ctx, sessionID)
		_ = s.store.CloseSession(sessionID, "expired")
		return nil, ErrTokenGone
	}
	if err != nil {
		return nil, err
	}
	return &proto.LeaseResponse{ExpiresAt: sess.ExpiresAt, ServerTime: time.Now()}, nil
}

func (s *Server) Close(ctx context.Context, sessionID, leaseSecret string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if _, err := s.store.VerifySession(sessionID, leaseSecret); err != nil {
		return err
	}
	_ = s.relay.Destroy(ctx, sessionID)
	return s.store.CloseSession(sessionID, "closed")
}

func (s *Server) RevokeToken(ctx context.Context, id string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	sessions, err := s.store.Revoke(id)
	if err != nil {
		return err
	}
	for _, sess := range sessions {
		_ = s.relay.Destroy(ctx, sess.ID)
		_ = s.store.CloseSession(sess.ID, "revoked")
	}
	return nil
}

// Sweep expires sessions whose token expired or whose client stopped
// renewing its lease.
func (s *Server) Sweep(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.sweepOnce(ctx)
		}
	}
}

func (s *Server) sweepOnce(ctx context.Context) {
	now := time.Now()
	for _, sess := range s.store.ActiveSessions() {
		if now.Before(sess.ExpiresAt) && now.Sub(sess.LastLease) < s.grace {
			continue
		}
		s.expireSession(ctx, sess.ID)
	}
}

func (s *Server) expireSession(ctx context.Context, id string) {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	sess, err := s.store.SessionByID(id)
	if err != nil || sess.Status != "active" {
		return
	}
	_ = s.relay.Destroy(ctx, id)
	_ = s.store.CloseSession(id, "expired")
}

// Shutdown closes all active sessions and their relay endpoints.
func (s *Server) Shutdown(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	var firstErr error
	for _, sess := range s.store.ActiveSessions() {
		if err := s.relay.Destroy(ctx, sess.ID); err != nil && firstErr == nil {
			firstErr = err
		}
		if err := s.store.CloseSession(sess.ID, "closed"); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if err := s.relay.Close(); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}
