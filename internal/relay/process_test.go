package relay

import (
	"context"
	"net"
	"path/filepath"
	"strconv"
	"testing"

	"navi/internal/core"
)

func TestProcessProvisioner(t *testing.T) {
	if !core.Available() {
		t.Skip("mihomo core not available")
	}
	dir := t.TempDir()
	corePath, err := core.Resolve(filepath.Join(dir, "core"))
	if err != nil {
		t.Fatal(err)
	}
	ports, err := NewPortPool(33000, 33050)
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewProcess(ProcessOptions{
		CorePath: corePath,
		Host:     "127.0.0.1",
		Ports:    ports,
		WorkDir:  filepath.Join(dir, "relays"),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	ctx := context.Background()
	info, err := p.Create(ctx, "session-1")
	if err != nil {
		t.Fatal(err)
	}
	if info.Type != "shadowsocks" || info.Port == 0 || info.Password == "" {
		t.Fatalf("unexpected relay info %+v", info)
	}
	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(info.Port)))
	if err != nil {
		t.Fatalf("relay port is not reachable: %v", err)
	}
	conn.Close()

	if err := p.Destroy(ctx, "session-1"); err != nil {
		t.Fatal(err)
	}
	if ports.Used() != 0 {
		t.Fatalf("port pool still has %d used ports", ports.Used())
	}
	if l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(info.Port))); err == nil {
		l.Close()
	} else {
		t.Fatalf("relay port %d was not released: %v", info.Port, err)
	}
}
