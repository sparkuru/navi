package proto

import "time"

type RelayInfo struct {
	Type     string `json:"type"` // "shadowsocks" or "http"
	Server   string `json:"server"`
	Port     int    `json:"port"`
	Method   string `json:"method,omitempty"`
	Password string `json:"password,omitempty"`
	Username string `json:"username,omitempty"`
}

type IssueRequest struct {
	TTLSeconds int    `json:"ttl_seconds,omitempty"`
	TTL        string `json:"ttl,omitempty"`
	Note       string `json:"note,omitempty"`
}

type IssueResponse struct {
	ID        string    `json:"id"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type TokenView struct {
	ID             string     `json:"id"`
	Note           string     `json:"note,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	ExpiresAt      time.Time  `json:"expires_at"`
	RevokedAt      *time.Time `json:"revoked_at,omitempty"`
	ActiveSessions int        `json:"active_sessions"`
}

type RedeemRequest struct {
	Token  string `json:"token"`
	Client string `json:"client,omitempty"`
}

type RedeemResponse struct {
	SessionID       string    `json:"session_id"`
	LeaseSecret     string    `json:"lease_secret"`
	Relay           RelayInfo `json:"relay"`
	ExpiresAt       time.Time `json:"expires_at"`
	LeaseIntervalMS int64     `json:"lease_interval_ms"`
	ServerTime      time.Time `json:"server_time"`
}

type LeaseRequest struct {
	SessionID   string `json:"session_id"`
	LeaseSecret string `json:"lease_secret"`
}

type LeaseResponse struct {
	ExpiresAt  time.Time `json:"expires_at"`
	ServerTime time.Time `json:"server_time"`
}

type CloseRequest struct {
	SessionID   string `json:"session_id"`
	LeaseSecret string `json:"lease_secret"`
}

type Error struct {
	Error string `json:"error"`
}
