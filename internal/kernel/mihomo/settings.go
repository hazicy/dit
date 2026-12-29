package mihomo

import (
	"dit/internal/model"
	"errors"
	"reflect"
	"strings"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener"
	mlog "github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
	"go.yaml.in/yaml/v3"
)

func overlay(raw string, o model.Overrides, vpn bool) (string, error) {
	if reflect.DeepEqual(o, model.Overrides{}) {
		return raw, nil
	}
	var root map[string]any
	if err := yaml.Unmarshal([]byte(raw), &root); err != nil {
		return "", err
	}
	if root == nil {
		return "", errors.New("empty profile")
	}
	field := func(section, key string, v any) {
		if section == "" {
			root[key] = v
			return
		}
		fields, _ := root[section].(map[string]any)
		if fields == nil {
			fields = map[string]any{}
			root[section] = fields
		}
		fields[key] = v
	}
	flag := func(section, key string, v *bool) {
		if v != nil {
			field(section, key, *v)
		}
	}
	flag("", "tcp-concurrent", o.TCP)
	flag("", "unified-delay", o.Unified)
	flag("dns", "enable", o.DNS)
	flag("dns", "ipv6", o.IPv6)
	flag("sniffer", "enable", o.Sniffer)
	flag("sniffer", "override-destination", o.Override)
	if o.Log != "" {
		root["log-level"] = o.Log
	}
	if len(o.Servers) > 0 {
		field("dns", "nameserver", o.Servers)
	}
	if o.Fake != nil {
		mode := "redir-host"
		if *o.Fake {
			mode = "fake-ip"
		}
		field("dns", "enhanced-mode", mode)
	}
	if !vpn {
		if o.Stack != "" {
			field("tun", "stack", o.Stack)
		}
		if o.MTU != 0 {
			field("tun", "mtu", o.MTU)
		}
	}
	b, err := yaml.Marshal(root)
	return string(b), err
}

func (e *EmbeddedEngine) Inspect() (model.Runtime, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		return model.Runtime{}, errors.New("kernel is offline")
	}
	cfg, err := config.UnmarshalRawConfig([]byte(e.raw))
	if err != nil {
		return model.Runtime{}, err
	}
	d := cfg.DNS
	t := listener.GetTunConf()
	return model.Runtime{Mode: tunnel.Mode().String(), Log: mlog.Level().String(), MixedPort: listener.GetPorts().MixedPort,
		TCP: dialer.GetTcpConcurrent(), Unified: adapter.UnifiedDelay.Load(), VPN: e.opts.VPN,
		Stack: strings.ToLower(t.Stack.String()), MTU: int(t.MTU), Hijack: append([]string{}, t.DNSHijack...),
		DNSMode: d.EnhancedMode.String(), Servers: len(d.NameServer), Upstreams: append([]string{}, d.NameServer...), FakeRange: d.FakeIPRange,
		TestURL: e.testURLLocked(),
		DNS:     d.Enable, IPv6: d.IPv6, Fake: d.EnhancedMode == constant.DNSFakeIP,
		Sniffer: tunnel.IsSniffing(), Override: cfg.Sniffer.OverrideDest}, nil
}

func (e *EmbeddedEngine) Configure(o model.Overrides) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		e.overrides = o
		return nil
	}
	raw, err := overlay(e.base, o, e.opts.VPN)
	if err != nil {
		return err
	}
	cfg, err := config.UnmarshalRawConfig([]byte(raw))
	if err != nil {
		return err
	}
	prev, err := config.UnmarshalRawConfig([]byte(e.raw))
	if err != nil {
		return err
	}
	prevMode := tunnel.Mode()
	reconfigured := false
	if !reflect.DeepEqual(prev.DNS, cfg.DNS) || !reflect.DeepEqual(prev.Sniffer, cfg.Sniffer) {
		if err := e.reconfigureLocked(raw); err != nil {
			return err
		}
		tunnel.SetMode(prevMode)
		reconfigured = true
	}
	if !e.opts.VPN && (prev.Tun.Stack != cfg.Tun.Stack || prev.Tun.MTU != cfg.Tun.MTU) {
		old := listener.LastTunConf
		next := old
		next.Stack = cfg.Tun.Stack
		next.MTU = cfg.Tun.MTU
		listener.ReCreateTun(next, tunnel.Tunnel)
		if next.Enable && !listener.LastTunConf.Enable {
			listener.ReCreateTun(old, tunnel.Tunnel)
			if reconfigured {
				if rollbackErr := e.reconfigureLocked(e.raw); rollbackErr != nil {
					return errors.Join(errors.New("failed to start TUN"), rollbackErr)
				}
				tunnel.SetMode(prevMode)
			}
			return errors.New("failed to start TUN")
		}
	}
	mlog.SetLevel(cfg.LogLevel)
	dialer.SetTcpConcurrent(cfg.TCPConcurrent)
	adapter.UnifiedDelay.Store(cfg.UnifiedDelay)
	e.raw = raw
	e.overrides = o
	return nil
}

func (e *EmbeddedEngine) reconfigureLocked(raw string) error {
	saved := map[string]string{}
	for name, p := range tunnel.Proxies() {
		if m, ok := parseGroupMeta(p); ok {
			if p.Type() == constant.Selector {
				saved[name] = m.Now
			} else {
				saved[name] = m.Fixed
			}
		}
	}
	var disabled []int
	for i, r := range tunnel.Rules() {
		if w, ok := r.(constant.RuleWrapper); ok && w.IsDisabled() {
			disabled = append(disabled, i)
		}
	}
	if err := e.applyLocked(raw, saved, true); err != nil {
		return err
	}
	rules := tunnel.Rules()
	for _, i := range disabled {
		if i < len(rules) {
			if w, ok := rules[i].(constant.RuleWrapper); ok {
				w.SetDisabled(true)
			}
		}
	}
	return nil
}
