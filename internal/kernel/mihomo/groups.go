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
		{Name: GroupProxy, Type: "select", Now: now, Proxies: proxyMembers},
		{Name: GroupAuto, Type: "url-test", Now: allNames[0], Proxies: allNames},
	}
}

// ParseYAMLGroups extracts proxy-groups in their original order from a Clash/Mihomo YAML subscription.
func ParseYAMLGroups(rawYAML string, saved map[string]string) []model.ProxyGroup {
	var doc struct {
		Groups []struct {
			Name    string   `yaml:"name"`
			Type    string   `yaml:"type"`
			Icon    string   `yaml:"icon"`
			Proxies []string `yaml:"proxies"`
		} `yaml:"proxy-groups"`
	}
	if err := yaml.Unmarshal([]byte(rawYAML), &doc); err != nil || len(doc.Groups) == 0 {
		return nil
	}
	out := make([]model.ProxyGroup, 0, len(doc.Groups))
	for _, g := range doc.Groups {
		if g.Name == "" {
			continue
		}
		now := ""
		if len(g.Proxies) > 0 {
			now = g.Proxies[0]
		}
		if saved != nil {
			if v, ok := saved[g.Name]; ok && (len(g.Proxies) == 0 || slices.Contains(g.Proxies, v)) {
				now = v
			}
		}
		out = append(out, model.ProxyGroup{
			Name:    g.Name,
			Type:    g.Type,
			Now:     now,
			Icon:    g.Icon,
			Proxies: g.Proxies,
		})
	}
	return out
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
	cfg["allow-lan"] = false
	cfg["bind-address"] = "127.0.0.1"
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
	} else {
		cfg["mixed-port"] = mixedPort
		if opts.DesktopTUN {
			cfg["tun"] = map[string]any{
				"enable":                true,
				"stack":                 "mixed",
				"auto-route":            true,
				"auto-detect-interface": true,
				"dns-hijack":            []string{"any:53"},
			}
		} else {
			delete(cfg, "tun")
		}
	}
	if opts.ControllerPort != 0 {
		if opts.ControllerPort < 1 || opts.ControllerPort > 65535 || opts.ControllerPort == mixedPort || len(opts.ControllerSecret) < 32 {
			return errors.New("invalid controller")
		}
		cfg["external-controller"] = fmt.Sprintf("127.0.0.1:%d", opts.ControllerPort)
		cfg["secret"] = opts.ControllerSecret
	}
	return nil
}
