package relay

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"

	"navi/internal/proto"
)

// Provisioner creates and destroys a per-session relay endpoint.
type Provisioner interface {
	Create(ctx context.Context, sessionID string) (proto.RelayInfo, error)
	Destroy(ctx context.Context, sessionID string) error
	Close() error
}

// PortPool hands out ports from an allowed range and skips ports that are
// already bound by another process.
type PortPool struct {
	min  int
	max  int
	mu   sync.Mutex
	used map[int]bool
}

func NewPortPool(min, max int) (*PortPool, error) {
	if min <= 0 || max < min || max > 65535 {
		return nil, fmt.Errorf("invalid port range %d-%d", min, max)
	}
	return &PortPool{min: min, max: max, used: map[int]bool{}}, nil
}

func ParsePortRange(spec string) (int, int, error) {
	parts := strings.SplitN(spec, "-", 2)
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid port range %q, want MIN-MAX", spec)
	}
	min, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, err
	}
	max, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, err
	}
	if min <= 0 || max < min || max > 65535 {
		return 0, 0, fmt.Errorf("invalid port range %d-%d", min, max)
	}
	return min, max, nil
}

func (p *PortPool) Acquire() (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for port := p.min; port <= p.max; port++ {
		if p.used[port] {
			continue
		}
		l, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
		if err != nil {
			continue
		}
		l.Close()
		p.used[port] = true
		return port, nil
	}
	return 0, fmt.Errorf("no free port in range %d-%d", p.min, p.max)
}

func (p *PortPool) Release(port int) {
	p.mu.Lock()
	delete(p.used, port)
	p.mu.Unlock()
}

func (p *PortPool) Used() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.used)
}
