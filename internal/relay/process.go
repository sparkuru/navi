package relay

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"navi/internal/childguard"
	"navi/internal/proto"
)

const DefaultMethod = "2022-blake3-aes-128-gcm"

type ProcessOptions struct {
	CorePath    string
	Host        string
	Ports       *PortPool
	WorkDir     string
	BaseProfile []byte
	Method      string
}

type Process struct {
	opts  ProcessOptions
	guard *childguard.Guard
	mu    sync.Mutex
	procs map[string]*relayProc
}

type relayProc struct {
	port int
	dir  string
	cmd  *exec.Cmd
	done chan struct{}
}

func NewProcess(opts ProcessOptions) (*Process, error) {
	if opts.CorePath == "" {
		return nil, errors.New("relay: empty core path")
	}
	if opts.Ports == nil {
		return nil, errors.New("relay: nil port pool")
	}
	if opts.WorkDir == "" {
		return nil, errors.New("relay: empty work dir")
	}
	if opts.Method == "" {
		opts.Method = DefaultMethod
	}
	if err := os.MkdirAll(opts.WorkDir, 0o700); err != nil {
		return nil, err
	}
	guard, err := childguard.New()
	if err != nil {
		return nil, err
	}
	return &Process{opts: opts, guard: guard, procs: map[string]*relayProc{}}, nil
}

func (p *Process) Create(ctx context.Context, sessionID string) (proto.RelayInfo, error) {
	port, err := p.opts.Ports.Acquire()
	if err != nil {
		return proto.RelayInfo{}, err
	}
	password, err := ssKey(p.opts.Method)
	if err != nil {
		p.opts.Ports.Release(port)
		return proto.RelayInfo{}, err
	}
	dir := filepath.Join(p.opts.WorkDir, sessionID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		p.opts.Ports.Release(port)
		return proto.RelayInfo{}, err
	}
	cfg, err := buildRelayConfig(p.opts.BaseProfile, port, p.opts.Method, password)
	if err != nil {
		p.opts.Ports.Release(port)
		_ = os.RemoveAll(dir)
		return proto.RelayInfo{}, err
	}
	configPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(configPath, cfg, 0o600); err != nil {
		p.opts.Ports.Release(port)
		_ = os.RemoveAll(dir)
		return proto.RelayInfo{}, err
	}
	logFile, err := os.OpenFile(filepath.Join(dir, "relay.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		p.opts.Ports.Release(port)
		_ = os.RemoveAll(dir)
		return proto.RelayInfo{}, err
	}

	cmd := exec.Command(p.opts.CorePath, "-d", dir, "-f", configPath)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = sysProcAttr()
	if err := cmd.Start(); err != nil {
		logFile.Close()
		p.opts.Ports.Release(port)
		_ = os.RemoveAll(dir)
		return proto.RelayInfo{}, fmt.Errorf("start relay: %w", err)
	}
	_ = p.guard.Attach(cmd.Process)
	logFile.Close()

	proc := &relayProc{port: port, dir: dir, cmd: cmd, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(proc.done)
	}()

	if err := waitPort(ctx, port, proc.done); err != nil {
		p.stopProc(proc)
		return proto.RelayInfo{}, fmt.Errorf("relay did not start: %w", err)
	}

	p.mu.Lock()
	p.procs[sessionID] = proc
	p.mu.Unlock()

	return proto.RelayInfo{
		Type:     "shadowsocks",
		Server:   p.opts.Host,
		Port:     port,
		Method:   p.opts.Method,
		Password: password,
	}, nil
}

func (p *Process) Destroy(_ context.Context, sessionID string) error {
	p.mu.Lock()
	proc, ok := p.procs[sessionID]
	if ok {
		delete(p.procs, sessionID)
	}
	p.mu.Unlock()
	if !ok {
		return nil
	}
	p.stopProc(proc)
	return nil
}

func (p *Process) Close() error {
	p.mu.Lock()
	procs := make([]*relayProc, 0, len(p.procs))
	for id, proc := range p.procs {
		procs = append(procs, proc)
		delete(p.procs, id)
	}
	p.mu.Unlock()
	for _, proc := range procs {
		p.stopProc(proc)
	}
	return p.guard.Close()
}

func (p *Process) stopProc(proc *relayProc) {
	if proc.cmd.Process != nil {
		_ = terminate(proc.cmd.Process)
		select {
		case <-proc.done:
		case <-time.After(5 * time.Second):
			_ = proc.cmd.Process.Kill()
			select {
			case <-proc.done:
			case <-time.After(5 * time.Second):
			}
		}
	}
	p.opts.Ports.Release(proc.port)
	_ = os.RemoveAll(proc.dir)
}

func waitPort(ctx context.Context, port int, done <-chan struct{}) error {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			return errors.New("relay exited during startup")
		case <-deadline.C:
			return errors.New("timeout waiting for relay port")
		case <-ticker.C:
			conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond)
			if err == nil {
				conn.Close()
				return nil
			}
		}
	}
}

func buildRelayConfig(base []byte, port int, method, password string) ([]byte, error) {
	doc := map[string]any{}
	if len(base) > 0 {
		if err := yaml.Unmarshal(base, &doc); err != nil {
			return nil, fmt.Errorf("parse relay profile: %w", err)
		}
	}
	if doc == nil {
		doc = map[string]any{}
	}
	for _, key := range []string{
		"port", "socks-port", "redir-port", "tproxy-port", "mixed-port",
		"external-controller", "secret", "tun", "listeners", "authentication",
	} {
		delete(doc, key)
	}
	doc["mode"] = "rule"
	if _, ok := doc["log-level"]; !ok {
		doc["log-level"] = "warning"
	}
	doc["listeners"] = []any{
		map[string]any{
			"name":     "token-relay",
			"type":     "shadowsocks",
			"listen":   "0.0.0.0",
			"port":     strconv.Itoa(port),
			"cipher":   method,
			"password": password,
			"udp":      true,
		},
	}
	if _, ok := doc["rules"]; !ok {
		doc["rules"] = []any{"MATCH,DIRECT"}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func ssKey(method string) (string, error) {
	var n int
	switch method {
	case "2022-blake3-aes-128-gcm":
		n = 16
	case "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305":
		n = 32
	default:
		return "", fmt.Errorf("unsupported shadowsocks method %q", method)
	}
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b), nil
}
