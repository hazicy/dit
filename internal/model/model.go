package model

import "regexp"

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
	Upload   int64 `json:"upload"`
	Download int64 `json:"download"`
}

// ProxyGroup represents a selectable or auto-testing outbound group.
type ProxyGroup struct {
	Name         string            `json:"name"`
	Type         string            `json:"type"`
	Now          string            `json:"now"`
	ResolvedNow  string            `json:"resolved_now,omitempty"`
	Fixed        string            `json:"fixed,omitempty"`
	Icon         string            `json:"icon,omitempty"`
	Proxies      []string          `json:"proxies"`
	MemberTypes  map[string]string `json:"member_types,omitempty"`
	MemberDelays map[string]int64  `json:"member_delays,omitempty"`
}

type Connection struct {
	ID       string   `json:"id"`
	Host     string   `json:"host"`
	Network  string   `json:"network"`
	Rule     string   `json:"rule"`
	Chains   []string `json:"chains"`
	Upload   int64    `json:"upload"`
	Download int64    `json:"download"`
	Start    int64    `json:"start"`
}
