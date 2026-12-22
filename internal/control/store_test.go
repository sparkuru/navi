package control

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"navi/internal/proto"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestIssueLookupRevoke(t *testing.T) {
	s := newStore(t)
	id, raw, expiresAt, err := s.Issue(time.Hour, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(raw, "navi_") {
		t.Fatalf("token %q lacks navi_ prefix", raw)
	}
	if !expiresAt.After(time.Now()) {
		t.Fatal("expiry is not in the future")
	}

	tok, err := s.TokenByRaw(raw)
	if err != nil {
		t.Fatal(err)
	}
	if tok.ID != id || tok.Note != "laptop" {
		t.Fatalf("unexpected token %+v", tok)
	}
	if _, err := s.TokenByRaw("navi_wrong"); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("wrong token error = %v", err)
	}

	if _, err := s.Revoke(id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TokenByRaw(raw); !errors.Is(err, ErrTokenRevoked) {
		t.Fatalf("revoked token error = %v", err)
	}
	if _, err := s.Revoke("tk_missing"); !errors.Is(err, ErrTokenNotFound) {
		t.Fatalf("missing token error = %v", err)
	}
}

func TestTokenExpiry(t *testing.T) {
	s := newStore(t)
	_, raw, _, err := s.Issue(50*time.Millisecond, "")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(80 * time.Millisecond)
	if _, err := s.TokenByRaw(raw); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("expired token error = %v", err)
	}
}

func TestSessionLease(t *testing.T) {
	s := newStore(t)
	tokenID, _, expiresAt, err := s.Issue(time.Hour, "")
	if err != nil {
		t.Fatal(err)
	}
	sess, err := s.CreateSession("ss_test", tokenID, proto.RelayInfo{Type: "shadowsocks", Server: "127.0.0.1", Port: 1234}, Hash("lease"), expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Lease(sess.ID, "wrong"); !errors.Is(err, ErrLeaseInvalid) {
		t.Fatalf("wrong lease error = %v", err)
	}
	got, err := s.Lease(sess.ID, "lease")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != sess.ID {
		t.Fatalf("lease returned %q", got.ID)
	}
	if _, err := s.VerifySession(sess.ID, "lease"); err != nil {
		t.Fatal(err)
	}
	if err := s.CloseSession(sess.ID, "closed"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Lease(sess.ID, "lease"); !errors.Is(err, ErrSessionGone) {
		t.Fatalf("closed session error = %v", err)
	}
}
