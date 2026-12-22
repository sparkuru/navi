package app

import (
	"strings"
	"testing"
)

func TestTunDisabledPayload(t *testing.T) {
	cfg := []byte("mode: rule\ntun:\n  enable: true\n  stack: mixed\nproxies: []\n")
	payload, changed, err := tunDisabledPayload(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected changed")
	}
	s := string(payload)
	if strings.Contains(s, "enable: true") || !strings.Contains(s, "enable: false") {
		t.Fatalf("tun not disabled:\n%s", s)
	}
	if !strings.Contains(s, "stack: mixed") {
		t.Fatalf("tun settings lost:\n%s", s)
	}

	if _, changed, err := tunDisabledPayload([]byte("mode: rule\n")); err != nil || changed {
		t.Fatalf("no-tun config: changed=%v err=%v", changed, err)
	}
	if _, _, err := tunDisabledPayload([]byte("a: [\n")); err == nil {
		t.Fatal("expected a parse error")
	}
}
