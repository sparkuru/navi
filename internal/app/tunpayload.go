package app

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// tunDisabledPayload rewrites a mihomo config so that TUN is disabled while
// everything else stays intact. changed is false when there is no TUN block.
func tunDisabledPayload(config []byte) (payload []byte, changed bool, err error) {
	var doc map[string]any
	if err := yaml.Unmarshal(config, &doc); err != nil {
		return nil, false, fmt.Errorf("parse config: %w", err)
	}
	tun, _ := doc["tun"].(map[string]any)
	if tun == nil || tun["enable"] != true {
		return nil, false, nil
	}
	tun["enable"] = false
	doc["tun"] = tun
	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}
