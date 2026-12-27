package subscription

import (
	"dit/internal/model"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

type clashConfig struct {
	Proxies []clashProxy `yaml:"proxies"`
}

type clashProxy struct {
	Name       string        `yaml:"name"`
	Type       string        `yaml:"type"`
	Server     string        `yaml:"server"`
	Port       int           `yaml:"port"`
	Cipher     string        `yaml:"cipher"`
	Password   string        `yaml:"password"`
	UUID       string        `yaml:"uuid"`
	TLS        bool          `yaml:"tls"`
	SNI        string        `yaml:"sni"`
	ServerName string        `yaml:"servername"`
	Network    string        `yaml:"network"`
	WSOpts     *clashWSOpts  `yaml:"ws-opts"`
}

type clashWSOpts struct {
	Path    string            `yaml:"path"`
	Headers map[string]string `yaml:"headers"`
}

// IsClashYAML reports whether body looks like a Clash/Mihomo YAML subscription.
func IsClashYAML(body string) bool {
	return strings.Contains(body, "proxies:") && strings.Contains(body, "proxy-groups:")
}

// parseClashYAML attempts to parse a Clash/Mihomo YAML subscription.
// Returns (nil, false, nil) if body is not a Clash YAML document with a proxies list.
func parseClashYAML(body string) ([]model.Node, bool, error) {
	if !strings.Contains(body, "proxies:") {
		return nil, false, nil
	}
	var cfg clashConfig
	if err := yaml.Unmarshal([]byte(body), &cfg); err != nil {
		return nil, false, nil
	}
	if len(cfg.Proxies) == 0 {
		return nil, false, nil
	}
	if len(cfg.Proxies) > 10000 {
		return nil, true, errors.New("too many nodes")
	}
	var nodes []model.Node
	for _, p := range cfg.Proxies {
		n, ok := convertClashProxy(p)
		if ok {
			nodes = append(nodes, n)
		}
	}
	if len(nodes) == 0 {
		return nil, true, errors.New("no supported proxies in Clash YAML")
	}
	return nodes, true, nil
}

func convertClashProxy(p clashProxy) (model.Node, bool) {
	if p.Server == "" || p.Port <= 0 || p.Port > 65535 {
		return model.Node{}, false
	}
	name := p.Name
	if name == "" {
		name = p.Server
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 || !utf8.ValidString(name) {
		return model.Node{}, false
	}
	n := model.Node{
		Name:   name,
		Server: p.Server,
		Port:   uint16(p.Port),
	}
	switch strings.ToLower(p.Type) {
	case "ss":
		if p.Password == "" || (p.Cipher != "aes-128-gcm" && p.Cipher != "aes-256-gcm" && p.Cipher != "chacha20-ietf-poly1305") {
			return model.Node{}, false
		}
		n.Protocol = model.ProtocolShadowsocks
		n.Method = p.Cipher
		n.Password = p.Password
	case "trojan":
		if p.Password == "" {
			return model.Node{}, false
		}
		n.Protocol = model.ProtocolTrojan
		n.Password = p.Password
		sni := p.SNI
		if sni == "" {
			sni = p.ServerName
		}
		n.TLS = &model.TLSConfig{Enabled: true, ServerName: sni}
	case "vless":
		if !uuidPattern.MatchString(p.UUID) {
			return model.Node{}, false
		}
		n.Protocol = model.ProtocolVLESS
		n.UUID = p.UUID
		if p.TLS {
			sni := p.ServerName
			if sni == "" {
				sni = p.SNI
			}
			n.TLS = &model.TLSConfig{Enabled: true, ServerName: sni}
		}
	default:
		return model.Node{}, false
	}
	if strings.EqualFold(p.Network, "ws") {
		path := "/"
		host := ""
		if p.WSOpts != nil {
			if p.WSOpts.Path != "" {
				path = p.WSOpts.Path
			}
			host = p.WSOpts.Headers["Host"]
		}
		n.Transport = &model.TransportConfig{Type: "ws", Path: path, Host: host}
	}
	return n, true
}
