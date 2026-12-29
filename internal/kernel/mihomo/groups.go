package mihomo

import (
	"crypto/sha256"
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
	"errors"
	"fmt"
	"path/filepath"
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
	if opts.ProfileID != "" {
		// Mihomo's global store-selected cache is keyed by group name, not by
		// subscription. Explicit profiles use Dit's scoped selection records.
		profile, _ := cfg["profile"].(map[string]any)
		if profile == nil {
			profile = map[string]any{}
		}
		profile["store-selected"] = false
		cfg["profile"] = profile
		// The same path in two remote provider configs must never read the
		// other profile's downloaded content. File providers remain explicit
		// local input, not writable HTTP caches.
		for _, kind := range []string{"proxy-providers", "rule-providers"} {
			providers, _ := cfg[kind].(map[string]any)
			for name, value := range providers {
				p, _ := value.(map[string]any)
				if p == nil || p["type"] != "http" {
					continue
				}
				url, _ := p["url"].(string)
				key := sha256.Sum256([]byte(name + "\x00" + url))
				p["path"] = filepath.ToSlash(filepath.Join("profiles", opts.ProfileID, kind, fmt.Sprintf("%x", key)))
			}
		}
	}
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
	return nil
}
