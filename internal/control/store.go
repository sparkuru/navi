package control

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"navi/internal/proto"
)

var (
	ErrTokenInvalid  = errors.New("invalid token")
	ErrTokenExpired  = errors.New("token expired")
	ErrTokenRevoked  = errors.New("token revoked")
	ErrTokenGone     = errors.New("token no longer valid")
	ErrSessionGone   = errors.New("session not found or inactive")
	ErrLeaseInvalid  = errors.New("invalid lease secret")
	ErrTokenNotFound = errors.New("token not found")
)

type Token struct {
	ID        string     `json:"id"`
	Hash      string     `json:"hash"`
	Note      string     `json:"note,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

type Session struct {
	ID        string          `json:"id"`
	TokenID   string          `json:"token_id"`
	LeaseHash string          `json:"lease_hash"`
	Relay     proto.RelayInfo `json:"relay"`
	CreatedAt time.Time       `json:"created_at"`
	LastLease time.Time       `json:"last_lease"`
	ExpiresAt time.Time       `json:"expires_at"`
	ClosedAt  *time.Time      `json:"closed_at,omitempty"`
	Status    string          `json:"status"` // active, closed, revoked, expired, replaced
}

type data struct {
	Tokens   map[string]*Token   `json:"tokens"`
	Sessions map[string]*Session `json:"sessions"`
}

type Store struct {
	mu   sync.Mutex
	path string
	data data
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	s := &Store{
		path: path,
		data: data{Tokens: map[string]*Token{}, Sessions: map[string]*Session{}},
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.data); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if s.data.Tokens == nil {
		s.data.Tokens = map[string]*Token{}
	}
	if s.data.Sessions == nil {
		s.data.Sessions = map[string]*Session{}
	}
	return s, nil
}

func (s *Store) Issue(ttl time.Duration, note string) (id, raw string, expiresAt time.Time, err error) {
	if ttl <= 0 {
		return "", "", time.Time{}, errors.New("ttl must be positive")
	}
	raw = NewSecret("navi_", 32)
	now := time.Now()
	t := &Token{
		ID:        newID("tk"),
		Hash:      Hash(raw),
		Note:      note,
		CreatedAt: now,
		ExpiresAt: now.Add(ttl),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Tokens[t.ID] = t
	if err := s.saveLocked(); err != nil {
		delete(s.data.Tokens, t.ID)
		return "", "", time.Time{}, err
	}
	return t.ID, raw, t.ExpiresAt, nil
}

func (s *Store) ListTokens() []proto.TokenView {
	s.mu.Lock()
	defer s.mu.Unlock()
	active := map[string]int{}
	for _, sess := range s.data.Sessions {
		if sess.Status == "active" {
			active[sess.TokenID]++
		}
	}
	out := make([]proto.TokenView, 0, len(s.data.Tokens))
	for _, t := range s.data.Tokens {
		out = append(out, proto.TokenView{
			ID:             t.ID,
			Note:           t.Note,
			CreatedAt:      t.CreatedAt,
			ExpiresAt:      t.ExpiresAt,
			RevokedAt:      t.RevokedAt,
			ActiveSessions: active[t.ID],
		})
	}
	return out
}

// TokenByRaw returns the token matching raw if it is usable.
func (s *Store) TokenByRaw(raw string) (*Token, error) {
	h := Hash(raw)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.data.Tokens {
		if subtleEqual(t.Hash, h) {
			switch {
			case t.RevokedAt != nil:
				return nil, ErrTokenRevoked
			case !time.Now().Before(t.ExpiresAt):
				return nil, ErrTokenExpired
			}
			return t.clone(), nil
		}
	}
	return nil, ErrTokenInvalid
}

func (s *Store) TokenByID(id string) (*Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.data.Tokens[id]
	if !ok {
		return nil, ErrTokenNotFound
	}
	return t.clone(), nil
}

// Revoke marks the token revoked and returns its active sessions.
func (s *Store) Revoke(id string) ([]*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.data.Tokens[id]
	if !ok {
		return nil, ErrTokenNotFound
	}
	if t.RevokedAt == nil {
		now := time.Now()
		t.RevokedAt = &now
	}
	var sessions []*Session
	for _, sess := range s.data.Sessions {
		if sess.TokenID == id && sess.Status == "active" {
			sessions = append(sessions, sess.clone())
		}
	}
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return sessions, nil
}

func (s *Store) CreateSession(id, tokenID string, relay proto.RelayInfo, leaseHash string, expiresAt time.Time) (*Session, error) {
	now := time.Now()
	sess := &Session{
		ID:        id,
		TokenID:   tokenID,
		LeaseHash: leaseHash,
		Relay:     relay,
		CreatedAt: now,
		LastLease: now,
		ExpiresAt: expiresAt,
		Status:    "active",
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Sessions[sess.ID] = sess
	if err := s.saveLocked(); err != nil {
		delete(s.data.Sessions, sess.ID)
		return nil, err
	}
	return sess.clone(), nil
}

func (s *Store) SessionByID(id string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.data.Sessions[id]
	if !ok {
		return nil, ErrSessionGone
	}
	return sess.clone(), nil
}

// Lease validates the session lease and refreshes last_lease. When the
// session's token is no longer valid it returns the session together with
// ErrTokenGone so the caller can tear it down.
func (s *Store) Lease(id, leaseSecret string) (*Session, error) {
	h := Hash(leaseSecret)
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.data.Sessions[id]
	if !ok || sess.Status != "active" {
		return nil, ErrSessionGone
	}
	if !subtleEqual(sess.LeaseHash, h) {
		return nil, ErrLeaseInvalid
	}
	tok := s.data.Tokens[sess.TokenID]
	if tok == nil || tok.RevokedAt != nil || !time.Now().Before(tok.ExpiresAt) {
		return sess.clone(), ErrTokenGone
	}
	sess.LastLease = time.Now()
	sess.ExpiresAt = tok.ExpiresAt
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return sess.clone(), nil
}

// VerifySession checks a session's lease secret without refreshing it.
func (s *Store) VerifySession(id, leaseSecret string) (*Session, error) {
	h := Hash(leaseSecret)
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.data.Sessions[id]
	if !ok || sess.Status != "active" {
		return nil, ErrSessionGone
	}
	if !subtleEqual(sess.LeaseHash, h) {
		return nil, ErrLeaseInvalid
	}
	return sess.clone(), nil
}

func (s *Store) CloseSession(id, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.data.Sessions[id]
	if !ok {
		return ErrSessionGone
	}
	if sess.Status == "active" {
		now := time.Now()
		sess.Status = status
		sess.ClosedAt = &now
	}
	return s.saveLocked()
}

func (s *Store) CloseAllActive(status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for _, sess := range s.data.Sessions {
		if sess.Status == "active" {
			sess.Status = status
			sess.ClosedAt = &now
		}
	}
	return s.saveLocked()
}

func (s *Store) ActiveSessions() []*Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*Session
	for _, sess := range s.data.Sessions {
		if sess.Status == "active" {
			out = append(out, sess.clone())
		}
	}
	return out
}

func (s *Store) ActiveSessionsForToken(tokenID string) []*Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*Session
	for _, sess := range s.data.Sessions {
		if sess.TokenID == tokenID && sess.Status == "active" {
			out = append(out, sess.clone())
		}
	}
	return out
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), "state-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}

func (t *Token) clone() *Token {
	c := *t
	return &c
}

func (s *Session) clone() *Session {
	c := *s
	return &c
}

func NewSecret(prefix string, n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return prefix + base64.RawURLEncoding.EncodeToString(b)
}

func newID(prefix string) string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return prefix + "_" + hex.EncodeToString(b)
}

func Hash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func subtleEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
