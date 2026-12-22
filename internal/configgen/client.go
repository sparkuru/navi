package configgen

import (
	"bytes"
	"fmt"

	"gopkg.in/yaml.v3"

	"navi/internal/proto"
)

// ClientProfile builds a minimal mihomo profile whose only outbound is the
// token relay returned by the control server.
func ClientProfile(r proto.RelayInfo) ([]byte, error) {
	var proxy map[string]any
	switch r.Type {
	case "shadowsocks", "ss":
		proxy = map[string]any{
			"name":     "navi-relay",
			"type":     "ss",
			"server":   r.Server,
			"port":     r.Port,
			"cipher":   r.Method,
			"password": r.Password,
			"udp":      true,
		}
	case "http":
		proxy = map[string]any{
			"name":   "navi-relay",
			"type":   "http",
			"server": r.Server,
			"port":   r.Port,
		}
		if r.Username != "" {
			proxy["username"] = r.Username
			proxy["password"] = r.Password
		}
	default:
		return nil, fmt.Errorf("unsupported relay type %q", r.Type)
	}

	doc := map[string]any{
		"mode":      "rule",
		"log-level": "warning",
		"proxies":   []any{proxy},
		"rules":     []any{"MATCH,navi-relay"},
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
