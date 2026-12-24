package session

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"navi/internal/proto"
)

type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s (HTTP %d)", e.Message, e.Status)
}

func IsGone(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status == http.StatusGone
}

func IsUnauthorized(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status == http.StatusUnauthorized
}

type Client struct {
	base string
	http *http.Client
}

func New(baseURL, caFile string) (*Client, error) {
	return NewWithCA(baseURL, caFile, nil)
}

func NewWithCA(baseURL, caFile string, pem []byte) (*Client, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid server URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("invalid server URL %q: need http or https", baseURL)
	}

	hc, err := newHTTPClient(caFile, pem)
	if err != nil {
		return nil, err
	}
	return &Client{base: strings.TrimRight(baseURL, "/"), http: hc}, nil
}

// NewHTTPClient builds an HTTP client, optionally trusting an extra CA.
func NewHTTPClient(caFile string) (*http.Client, error) {
	return newHTTPClient(caFile, nil)
}

func newHTTPClient(caFile string, pem []byte) (*http.Client, error) {
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if caFile != "" {
		var err error
		pem, err = os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("read CA: %w", err)
		}
	}
	if pem != nil {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("invalid CA certificate")
		}
		tlsConfig.RootCAs = pool
	}
	return &http.Client{
		Timeout:   20 * time.Second,
		Transport: &http.Transport{TLSClientConfig: tlsConfig, Proxy: http.ProxyFromEnvironment},
	}, nil
}

func (c *Client) Redeem(ctx context.Context, token string) (*proto.RedeemResponse, error) {
	var resp proto.RedeemResponse
	err := c.do(ctx, http.MethodPost, "/v1/redeem", proto.RedeemRequest{Token: token}, &resp)
	return &resp, err
}

func (c *Client) Lease(ctx context.Context, sessionID, leaseSecret string) (*proto.LeaseResponse, error) {
	var resp proto.LeaseResponse
	err := c.do(ctx, http.MethodPost, "/v1/lease", proto.LeaseRequest{SessionID: sessionID, LeaseSecret: leaseSecret}, &resp)
	return &resp, err
}

func (c *Client) Close(ctx context.Context, sessionID, leaseSecret string) error {
	return c.do(ctx, http.MethodPost, "/v1/close", proto.CloseRequest{SessionID: sessionID, LeaseSecret: leaseSecret}, nil)
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		msg := strings.TrimSpace(string(data))
		var e proto.Error
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			msg = e.Error
		}
		return &APIError{Status: resp.StatusCode, Message: msg}
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}
