package mihomo

import (
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
	"errors"
	"fmt"

	"go.yaml.in/yaml/v3"
)

type object = map[string]any

const (
	GroupProxy = "PROXY"
	GroupAuto  = "AUTO"
)

// ProxyName returns the deterministic Mihomo proxy identifier for a node.
func ProxyName(nodeID int64) string {
	return fmt.Sprintf("node-%d", nodeID)
}

// Compile translates a single model.Node into Mihomo YAML (used by CLI config/single-node tests).
func Compile(node model.Node, route routing.Config, opts kernel.StartOptions) (string, error) {
	proxy, err := compileProxy("proxy", node)
	if err != nil {
		return "", err
	}
	return compileDocument([]object{proxy}, nil, "proxy", route, opts)
}

// CompileAll translates all nodes into Mihomo YAML with PROXY (select) and AUTO (url-test) groups.
func CompileAll(nodes []model.Node, route routing.Config, opts kernel.StartOptions) (string, error) {
	if len(nodes) == 0 {
		return "", errors.New("no nodes available")
	}
	proxies := make([]object, 0, len(nodes))
	names := make([]string, 0, len(nodes))
	for _, n := range nodes {
		name := ProxyName(n.ID)
		p, err := compileProxy(name, n)
		if err != nil {
			return "", err
		}
		proxies = append(proxies, p)
		names = append(names, name)
	}
	selectMembers := append([]string{GroupAuto}, names...)
	groups := []object{
		{
			"name":    GroupProxy,
			"type":    "select",
			"proxies": selectMembers,
		},
		{
			"name":      GroupAuto,
			"type":      "url-test",
			"proxies":   names,
			"url":       "http://www.gstatic.com/generate_204",
			"interval":  300,
			"tolerance": 50,
		},
	}
	return compileDocument(proxies, groups, GroupProxy, route, opts)
}

func compileDocument(proxies []object, groups []object, target string, route routing.Config, opts kernel.StartOptions) (string, error) {
	mixedPort := opts.MixedPort
	if mixedPort == 0 {
		mixedPort = 2080
	}
	rules := []string{"MATCH," + target}
	mode := "rule"
	switch route.Mode {
	case routing.ModeDirect:
		mode = "direct"
	case routing.ModeRule:
		rules = []string{
			"IP-CIDR,127.0.0.0/8,DIRECT",
			"IP-CIDR,10.0.0.0/8,DIRECT",
			"IP-CIDR,172.16.0.0/12,DIRECT",
			"IP-CIDR,192.168.0.0/16,DIRECT",
			"MATCH," + target,
		}
	}
	cfg := object{
		"mode":         mode,
		"log-level":    "info",
		"allow-lan":    false,
		"ipv6":         true,
		"proxies":      proxies,
		"rules":        rules,
		"bind-address": "127.0.0.1",
	}
	if len(groups) > 0 {
		cfg["proxy-groups"] = groups
	}
	if opts.VPN {
		tun := object{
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
	}
	if opts.ControllerPort != 0 {
		if opts.ControllerPort < 1 || opts.ControllerPort > 65535 || opts.ControllerPort == mixedPort || len(opts.ControllerSecret) < 32 {
			return "", errors.New("invalid controller")
		}
		cfg["external-controller"] = fmt.Sprintf("127.0.0.1:%d", opts.ControllerPort)
		cfg["secret"] = opts.ControllerSecret
	}
	raw, err := yaml.Marshal(cfg)
	return string(raw), err
}

func compileProxy(name string, n model.Node) (object, error) {
	p := object{
		"name":   name,
		"server": n.Server,
		"port":   n.Port,
	}
	switch n.Protocol {
	case model.ProtocolShadowsocks:
		p["type"] = "ss"
		p["cipher"] = n.Method
		p["password"] = n.Password
	case model.ProtocolTrojan:
		p["type"] = "trojan"
		p["password"] = n.Password
		if n.TLS != nil && n.TLS.ServerName != "" {
			p["sni"] = n.TLS.ServerName
		}
	case model.ProtocolVLESS:
		p["type"] = "vless"
		p["uuid"] = n.UUID
		if n.TLS != nil && n.TLS.Enabled {
			p["tls"] = true
			if n.TLS.ServerName != "" {
				p["servername"] = n.TLS.ServerName
			}
		} else {
			p["tls"] = false
		}
	default:
		return nil, fmt.Errorf("unsupported protocol: %s", n.Protocol)
	}
	if n.Transport != nil && n.Transport.Type == "ws" {
		p["network"] = "ws"
		wsOpts := object{"path": n.Transport.Path}
		if n.Transport.Host != "" {
			wsOpts["headers"] = object{"Host": n.Transport.Host}
		}
		p["ws-opts"] = wsOpts
	}
	return p, nil
}
