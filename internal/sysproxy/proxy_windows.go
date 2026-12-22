//go:build windows

package sysproxy

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const regPath = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

func Supported() bool { return true }

func Capture() (*Snapshot, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, regPath, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()

	ws := &WindowsSnapshot{}
	if v, _, err := k.GetIntegerValue("ProxyEnable"); err == nil {
		ws.ProxyEnable = uint32(v)
	}
	if v, _, err := k.GetStringValue("ProxyServer"); err == nil {
		ws.ProxyServer, ws.HadProxyServer = v, true
	}
	if v, _, err := k.GetStringValue("ProxyOverride"); err == nil {
		ws.ProxyOverride, ws.HadProxyOverride = v, true
	}
	if v, _, err := k.GetStringValue("AutoConfigURL"); err == nil {
		ws.AutoConfigURL, ws.HadAutoConfigURL = v, true
	}
	return &Snapshot{Platform: "windows", Windows: ws}, nil
}

// Apply points the system proxy at server (host:port).
func Apply(server string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, regPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.SetDWordValue("ProxyEnable", 1); err != nil {
		return err
	}
	if err := k.SetStringValue("ProxyServer", server); err != nil {
		return err
	}
	// A PAC script would take precedence over the manual proxy.
	if err := k.DeleteValue("AutoConfigURL"); err != nil && err != registry.ErrNotExist {
		return err
	}
	notify()
	return nil
}

func Restore(s *Snapshot) error {
	if s == nil || s.Windows == nil {
		return nil
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, regPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	w := s.Windows
	if err := k.SetDWordValue("ProxyEnable", w.ProxyEnable); err != nil {
		return err
	}
	if err := setOrDelete(k, "ProxyServer", w.ProxyServer, w.HadProxyServer); err != nil {
		return err
	}
	if err := setOrDelete(k, "ProxyOverride", w.ProxyOverride, w.HadProxyOverride); err != nil {
		return err
	}
	if err := setOrDelete(k, "AutoConfigURL", w.AutoConfigURL, w.HadAutoConfigURL); err != nil {
		return err
	}
	notify()
	return nil
}

func setOrDelete(k registry.Key, name, value string, present bool) error {
	if present {
		return k.SetStringValue(name, value)
	}
	if err := k.DeleteValue(name); err != nil && err != registry.ErrNotExist {
		return err
	}
	return nil
}

var (
	wininet               = windows.NewLazySystemDLL("wininet.dll")
	procInternetSetOption = wininet.NewProc("InternetSetOptionW")
)

const (
	internetOptionRefresh         = 37
	internetOptionSettingsChanged = 39
)

// notify makes running applications pick up the registry change.
func notify() {
	_, _, _ = procInternetSetOption.Call(0, internetOptionSettingsChanged, 0, 0)
	_, _, _ = procInternetSetOption.Call(0, internetOptionRefresh, 0, 0)
}
