// Package sysproxy snapshots, applies and restores the operating system's
// proxy settings for sessions that are not using TUN.
package sysproxy

import "errors"

var ErrUnsupported = errors.New("system proxy is not supported on this platform")

// Snapshot is the serializable previous proxy configuration. It is stored in
// navi's state file so `navi stop` or `navi cleanup` can restore it even
// when the original process is gone.
type Snapshot struct {
	Platform string           `json:"platform"`
	Windows  *WindowsSnapshot `json:"windows,omitempty"`
}

// WindowsSnapshot mirrors HKCU\...\Internet Settings values. Had* fields
// distinguish an absent value from an empty one.
type WindowsSnapshot struct {
	ProxyEnable      uint32 `json:"proxy_enable"`
	ProxyServer      string `json:"proxy_server,omitempty"`
	ProxyOverride    string `json:"proxy_override,omitempty"`
	AutoConfigURL    string `json:"auto_config_url,omitempty"`
	HadProxyServer   bool   `json:"had_proxy_server"`
	HadProxyOverride bool   `json:"had_proxy_override"`
	HadAutoConfigURL bool   `json:"had_auto_config_url"`
}
