package model

import (
	"regexp"
	"strings"
)

var validIDPattern = regexp.MustCompile("^[a-z0-9_-]{1,64}$")

// ValidID reports whether id is a portable subscription or profile identifier.
func ValidID(id string) bool {
	return validIDPattern.MatchString(id)
}

type Protocol string

const (
	ProtocolShadowsocks Protocol = "ss"
	ProtocolTrojan      Protocol = "trojan"
	ProtocolVLESS       Protocol = "vless"
)

type TLSConfig struct {
	Enabled    bool   `json:"enabled"`
	ServerName string `json:"server_name,omitempty"`
}

type TransportConfig struct {
	Type string `json:"type"` // "tcp" or "ws"
	Path string `json:"path,omitempty"`
	Host string `json:"host,omitempty"`
}

// Node is the kernel-independent proxy node model.
type Node struct {
	ID           int64            `json:"id"`
	Subscription string           `json:"subscription"`
	Name         string           `json:"name"`
	Protocol     Protocol         `json:"protocol"`
	Server       string           `json:"server"`
	Port         uint16           `json:"port"`
	Method       string           `json:"method,omitempty"`
	Password     string           `json:"password,omitempty"`
	UUID         string           `json:"uuid,omitempty"`
	TLS          *TLSConfig       `json:"tls,omitempty"`
	Transport    *TransportConfig `json:"transport,omitempty"`
}

// NodeSummary is a lightweight projection of a node for UI lists.
type NodeSummary struct {
	Id           int64  `json:"Id"`
	Subscription string `json:"Subscription"`
	Name         string `json:"Name"`
	Protocol     string `json:"Protocol"`
}

type Subscription struct {
	ID     string `json:"id"`
	Source string `json:"source,omitempty"`
}

type ConnectionState string

const (
	StateDisconnected  ConnectionState = "disconnected"
	StateConnecting    ConnectionState = "connecting"
	StateConnected     ConnectionState = "connected"
	StateDisconnecting ConnectionState = "disconnecting"
	StateError         ConnectionState = "error"
)

type EventType string

const (
	EventStateChanged EventType = "state_changed"
	EventError        EventType = "error"
)

// Event is the unified event payload emitted to all platform bindings.
type Event struct {
	Type    EventType       `json:"type"`
	State   ConnectionState `json:"state,omitempty"`
	NodeID  int64           `json:"node_id,omitempty"`
	Message string          `json:"message,omitempty"`
}

// TrafficStats holds cumulative byte counters for the active session.
type TrafficStats struct {
	UploadRate   int64 `json:"uploadRate"`
	DownloadRate int64 `json:"downloadRate"`
	Upload       int64 `json:"upload"`
	Download     int64 `json:"download"`
}

// Rule represents an active routing rule evaluated by the proxy kernel.
type Rule struct {
	Index      int    `json:"index"`
	Generation uint64 `json:"generation"`
	Disabled   bool   `json:"disabled"`
	Hits       uint64 `json:"hits"`
	Misses     uint64 `json:"misses"`
	Type       string `json:"type"`
	Payload    string `json:"payload"`
	Proxy      string `json:"proxy"`
	Size       int    `json:"size,omitempty"`
}

// ProxyGroup represents a selectable or auto-testing outbound group.
type ProxyGroup struct {
	Name         string            `json:"name"`
	Type         string            `json:"type"`
	TypeLabel    string            `json:"type_label,omitempty"`
	Selectable   bool              `json:"selectable,omitempty"`
	Now          string            `json:"now"`
	ResolvedNow  string            `json:"resolved_now,omitempty"`
	Fixed        string            `json:"fixed,omitempty"`
	Icon         string            `json:"icon,omitempty"`
	Proxies      []string          `json:"proxies"`
	MemberTypes  map[string]string `json:"member_types,omitempty"`
	MemberDelays map[string]int64  `json:"member_delays,omitempty"`
}

func IsSelectableGroupType(raw string) bool {
	switch strings.ToLower(raw) {
	case "selector", "select", "urltest", "url-test", "fallback":
		return true
	default:
		return false
	}
}

func FormatProxyType(raw string) string {
	switch strings.ToLower(raw) {
	case "selector", "select":
		return "手动"
	case "urltest", "url-test":
		return "自动"
	case "fallback":
		return "故障转移"
	case "loadbalance", "load-balance":
		return "负载均衡"
	case "shadowsocks", "ss":
		return "SS"
	case "shadowsocksr", "ssr":
		return "SSR"
	case "vmess":
		return "VMess"
	case "vless":
		return "VLESS"
	case "trojan":
		return "Trojan"
	case "hysteria2":
		return "Hy2"
	case "hysteria":
		return "Hysteria"
	case "tuic":
		return "TUIC"
	case "anytls":
		return "AnyTLS"
	case "wireguard":
		return "WG"
	case "direct":
		return "直连"
	case "reject":
		return "拒绝"
	default:
		return raw
	}
}

type Connection struct {
	Source      string `json:"source,omitempty"`
	Destination string `json:"destination,omitempty"`
	Process     string `json:"process,omitempty"`
	ProcessPath string `json:"processPath,omitempty"`
	Inbound     string `json:"inbound,omitempty"`
	SniffHost   string `json:"sniffHost,omitempty"`
	DNSMode     string `json:"dnsMode,omitempty"`

	ID       string   `json:"id"`
	Host     string   `json:"host"`
	Network  string   `json:"network"`
	Rule     string   `json:"rule"`
	Chains   []string `json:"chains"`
	Upload   int64    `json:"upload"`
	Download int64    `json:"download"`
	Start    int64    `json:"start"`
}
type Provider struct {
	UpdatedAt        string `json:"updatedAt,omitempty"`
	SubscriptionInfo *Quota `json:"subscriptionInfo,omitempty"`
	LastError        string `json:"lastError,omitempty"`
	Name             string `json:"name"`
	Kind             string `json:"kind"`
	Vehicle          string `json:"vehicle"`
	Count            int    `json:"count"`
}
type Quota struct{ Upload, Download, Total, Expire int64 }
