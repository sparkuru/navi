package configgen

import (
	"bytes"
	"fmt"
	"net"
	"strconv"

	"gopkg.in/yaml.v3"
)

type Options struct {
	TUN            bool
	MixedPort      int
	ControllerPort int
	Secret         string
	LogLevel       string
}

// Generate merges a user profile with the settings navi needs: a private
// controller, no LAN exposure, no extra inbound ports, and optional TUN/DNS.
func Generate(profile []byte, o Options) ([]byte, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(profile, &doc); err != nil {
		return nil, fmt.Errorf("parse profile: %w", err)
	}
	if doc == nil {
		doc = map[string]any{}
	}

	doc["external-controller"] = net.JoinHostPort("127.0.0.1", strconv.Itoa(o.ControllerPort))
	doc["secret"] = o.Secret
	doc["allow-lan"] = false
	for _, key := range []string{"port", "socks-port", "redir-port", "tproxy-port", "mixed-port"} {
		delete(doc, key)
	}
	if o.MixedPort > 0 {
		doc["mixed-port"] = o.MixedPort
	}
	if o.LogLevel != "" {
		doc["log-level"] = o.LogLevel
	}
	if o.TUN {
		applyTUN(doc)
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}
	return buf.Bytes(), nil
}

func applyTUN(doc map[string]any) {
	tun, _ := doc["tun"].(map[string]any)
	if tun == nil {
		tun = map[string]any{}
	}
	tun["enable"] = true
	if _, ok := tun["stack"]; !ok {
		tun["stack"] = "mixed"
	}
	tun["auto-route"] = true
	if _, ok := tun["auto-detect-interface"]; !ok {
		tun["auto-detect-interface"] = true
	}
	tun["dns-hijack"] = []any{"any:53"}
	doc["tun"] = tun

	dns, _ := doc["dns"].(map[string]any)
	if dns == nil {
		dns = map[string]any{
			"enable":             true,
			"enhanced-mode":      "fake-ip",
			"fake-ip-range":      "198.18.0.1/16",
			"default-nameserver": []any{"223.5.5.5", "119.29.29.29"},
			"nameserver":         []any{"https://doh.pub/dns-query", "https://dns.alidns.com/dns-query"},
		}
	} else {
		dns["enable"] = true
	}
	doc["dns"] = dns
}
