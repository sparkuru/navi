package configgen

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func decode(t *testing.T, out []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatalf("decode generated config: %v", err)
	}
	return doc
}

func TestGenerateTUN(t *testing.T) {
	profile := []byte(`
allow-lan: true
port: 7890
socks-port: 7891
mixed-port: 7892
mode: rule
tun:
  stack: gvisor
dns:
  nameserver:
    - https://example.com/dns-query
rules:
  - MATCH,DIRECT
`)
	out, err := Generate(profile, Options{TUN: true, ControllerPort: 19090, Secret: "s3cr3t"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	doc := decode(t, out)

	if doc["allow-lan"] != false {
		t.Errorf("allow-lan = %v, want false", doc["allow-lan"])
	}
	for _, key := range []string{"port", "socks-port", "mixed-port"} {
		if _, ok := doc[key]; ok {
			t.Errorf("%s should be removed", key)
		}
	}
	if got := doc["external-controller"]; got != "127.0.0.1:19090" {
		t.Errorf("external-controller = %v", got)
	}
	if got := doc["secret"]; got != "s3cr3t" {
		t.Errorf("secret = %v", got)
	}

	tun, _ := doc["tun"].(map[string]any)
	if tun["enable"] != true {
		t.Errorf("tun.enable = %v, want true", tun["enable"])
	}
	if tun["stack"] != "gvisor" {
		t.Errorf("tun.stack = %v, want gvisor preserved", tun["stack"])
	}
	if tun["auto-route"] != true {
		t.Errorf("tun.auto-route = %v, want true", tun["auto-route"])
	}
	if _, ok := tun["dns-hijack"]; !ok {
		t.Error("tun.dns-hijack missing")
	}

	dns, _ := doc["dns"].(map[string]any)
	if dns["enable"] != true {
		t.Errorf("dns.enable = %v, want true", dns["enable"])
	}
	if _, ok := dns["nameserver"]; !ok {
		t.Error("profile dns.nameserver was dropped")
	}

	rules, _ := doc["rules"].([]any)
	if len(rules) != 1 || rules[0] != "MATCH,DIRECT" {
		t.Errorf("rules = %v", rules)
	}
}

func TestGenerateTUNAddsDNS(t *testing.T) {
	out, err := Generate([]byte("mode: rule\n"), Options{TUN: true, ControllerPort: 19091, Secret: "x"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	doc := decode(t, out)
	dns, _ := doc["dns"].(map[string]any)
	if dns["enable"] != true {
		t.Errorf("dns.enable = %v, want true", dns["enable"])
	}
	if dns["enhanced-mode"] != "fake-ip" {
		t.Errorf("dns.enhanced-mode = %v", dns["enhanced-mode"])
	}
}

func TestGenerateMixed(t *testing.T) {
	out, err := Generate([]byte("port: 7890\n"), Options{MixedPort: 17890, ControllerPort: 19092, Secret: "x", LogLevel: "debug"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	doc := decode(t, out)
	if doc["mixed-port"] != 17890 {
		t.Errorf("mixed-port = %v", doc["mixed-port"])
	}
	if _, ok := doc["port"]; ok {
		t.Error("port should be removed")
	}
	if _, ok := doc["tun"]; ok {
		t.Error("tun should not be injected in mixed mode")
	}
	if doc["log-level"] != "debug" {
		t.Errorf("log-level = %v", doc["log-level"])
	}
}

func TestGenerateInvalidProfile(t *testing.T) {
	if _, err := Generate([]byte("a: [\n"), Options{}); err == nil {
		t.Fatal("expected error for invalid yaml")
	}
}
