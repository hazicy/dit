package mihomo

import (
	"dit/internal/routing"
	"errors"

	"github.com/metacubex/mihomo/listener"
	"github.com/metacubex/mihomo/tunnel"
)

func (e *EmbeddedEngine) SetMode(mode routing.Mode) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		return nil
	}
	switch mode {
	case routing.ModeDirect:
		tunnel.SetMode(tunnel.Direct)
	case routing.ModeGlobal:
		tunnel.SetMode(tunnel.Global)
	default:
		tunnel.SetMode(tunnel.Rule)
	}
	return nil
}

func (e *EmbeddedEngine) SetTUN(enabled bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		return nil
	}
	tunConf := listener.LastTunConf
	tunConf.Enable = enabled
	if enabled {
		tunConf.AutoRoute = true
		tunConf.AutoDetectInterface = true
		if len(tunConf.DNSHijack) == 0 {
			tunConf.DNSHijack = []string{"any:53"}
		}
	}
	listener.ReCreateTun(tunConf, tunnel.Tunnel)
	if enabled && !listener.LastTunConf.Enable {
		return errors.New("failed to start TUN, check kernel logs")
	}
	e.opts.DesktopTUN = enabled
	return nil
}

func (e *EmbeddedEngine) SetAllowLAN(enabled bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		return nil
	}
	port := listener.GetPorts().MixedPort
	listener.SetAllowLan(enabled)
	if enabled {
		listener.SetBindAddress("*")
	} else {
		listener.SetBindAddress("127.0.0.1")
	}
	if port > 0 {
		listener.ReCreateMixed(port, tunnel.Tunnel)
	}
	e.opts.AllowLAN = enabled
	return nil
}

func (e *EmbeddedEngine) SetMixedPort(port int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		return nil
	}
	old := listener.GetPorts().MixedPort
	listener.ReCreateMixed(port, tunnel.Tunnel)
	if listener.GetPorts().MixedPort != port {
		if old > 0 {
			listener.ReCreateMixed(old, tunnel.Tunnel)
		}
		return errors.New("mixed port unavailable")
	}
	e.opts.MixedPort = port
	return nil
}

func (e *EmbeddedEngine) FlushDNS() error {
	if !e.Active() {
		return nil
	}
	return errors.Join(e.ClearDNS(), e.ClearFakeIP())
}
