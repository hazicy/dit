package mihomo

import (
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	GroupProxy = "PROXY"
	GroupAuto  = "AUTO"
)

// UniqueNodeNames assigns human-readable, collision-free Mihomo proxy names to nodes.
func UniqueNodeNames(nodes []model.Node) []string {
	seen := make(map[string]int, len(nodes))
	names := make([]string, len(nodes))
	for i, n := range nodes {
		base := strings.TrimSpace(n.Name)
		if base == "" {
			base = n.Server
		}
		seen[base]++
		if seen[base] == 1 {
			names[i] = base
		} else {
			names[i] = fmt.Sprintf("%s #%d", base, seen[base])
		}
	}
	return names
}

// BuildGroups constructs the minimal fallback groups (PROXY + AUTO) when no Clash YAML is present.
func BuildGroups(nodes []model.Node, saved map[string]string) []model.ProxyGroup {
	if len(nodes) == 0 {
		return nil
	}
	allNames := UniqueNodeNames(nodes)
	proxyMembers := append([]string{GroupAuto}, allNames...)
	now := proxyMembers[0]
	if saved != nil {
		if v, ok := saved[GroupProxy]; ok && slices.Contains(proxyMembers, v) {
			now = v
		}
	}
	return []model.ProxyGroup{
		{Name: GroupProxy, Type: "select", TypeLabel: model.FormatProxyType("select"), Selectable: true, Now: now, Proxies: proxyMembers},
		{Name: GroupAuto, Type: "url-test", TypeLabel: model.FormatProxyType("url-test"), Selectable: true, Now: allNames[0], Proxies: allNames},
	}
}

// InjectRuntime preserves a Clash/Mihomo YAML subscription's proxies, proxy-groups, and rules,
// overriding only runtime inbound, controller, routing mode, and TUN settings.
func InjectRuntime(rawYAML string, route routing.Config, opts kernel.StartOptions) (string, error) {
	var cfg map[string]any
	if err := yaml.Unmarshal([]byte(rawYAML), &cfg); err != nil || cfg == nil {
		return "", errors.New("invalid Clash YAML")
	}
	if err := applyRuntime(cfg, route, opts); err != nil {
		return "", err
	}
	raw, err := yaml.Marshal(cfg)
	return string(raw), err
}

func applyRuntime(cfg map[string]any, route routing.Config, opts kernel.StartOptions) error {
	mixedPort := opts.MixedPort
	if mixedPort == 0 {
		mixedPort = 2080
	}
	mode := "rule"
	switch route.Mode {
	case routing.ModeDirect:
		mode = "direct"
	case routing.ModeGlobal:
		mode = "global"
	}
	cfg["mode"] = mode
	cfg["allow-lan"] = opts.AllowLAN
	if opts.AllowLAN {
		cfg["bind-address"] = "*"
	} else {
		cfg["bind-address"] = "127.0.0.1"
	}
	if opts.VPN {
		delete(cfg, "mixed-port")
		tun := map[string]any{
			"enable":                true,
			"stack":                 "gvisor",
			"auto-route":            false,
			"auto-detect-interface": false,
		}
		if opts.TunFD > 0 {
			tun["file-descriptor"] = int(opts.TunFD)
		}
		cfg["tun"] = tun
		ensureTUNDefaults(cfg)
	} else {
		cfg["mixed-port"] = mixedPort
		if opts.DesktopTUN {
			cfg["tun"] = map[string]any{
				"enable":                true,
				"stack":                 "mixed",
				"auto-route":            true,
				"auto-detect-interface": true,
				"dns-hijack":            []string{"any:53", "tcp://any:53"},
			}
			ensureTUNDefaults(cfg)
		} else {
			delete(cfg, "tun")
		}
	}
	return nil
}

func ensureTUNDefaults(cfg map[string]any) {
	dnsCfg, _ := cfg["dns"].(map[string]any)
	dnsEnabled, _ := dnsCfg["enable"].(bool)
	if !dnsEnabled {
		cfg["dns"] = map[string]any{
			"enable":        true,
			"enhanced-mode": "fake-ip",
			"fake-ip-range": "198.18.0.1/16",
			"nameserver":    []string{"223.5.5.5", "119.29.29.29", "1.1.1.1"},
		}
	}
	if _, exists := cfg["sniffer"]; !exists {
		cfg["sniffer"] = map[string]any{
			"enable":               true,
			"override-destination": true,
			"sniff": map[string]any{
				"HTTP": map[string]any{"ports": []any{80, "8080-8880"}},
				"TLS":  map[string]any{"ports": []any{443, 8443}},
				"QUIC": map[string]any{"ports": []any{443, 8443}},
			},
		}
	}
}
