package model

type GeoDatabase uint8

const (
	GeoIP GeoDatabase = iota + 1
	GeoSite
)

type RuleChange struct {
	Index      int    `json:"index"`
	Generation uint64 `json:"generation"`
	Disabled   bool   `json:"disabled"`
}

// Nil fields inherit the profile, including explicit false values in that profile.
type Overrides struct {
	Log      string   `json:"log,omitempty"`
	TCP      *bool    `json:"tcp,omitempty"`
	Unified  *bool    `json:"unified,omitempty"`
	DNS      *bool    `json:"dns,omitempty"`
	IPv6     *bool    `json:"ipv6,omitempty"`
	Fake     *bool    `json:"fake,omitempty"`
	Sniffer  *bool    `json:"sniffer,omitempty"`
	Override *bool    `json:"override,omitempty"`
	Servers  []string `json:"servers,omitempty"`
	Stack    string   `json:"stack,omitempty"`
	MTU      int      `json:"mtu,omitempty"`
	TestURL  string   `json:"test_url,omitempty"`
}

type Runtime struct {
	Mode, Log, Stack, DNSMode, FakeRange, TestURL         string
	MixedPort, MTU                                        int
	Upstreams                                             []string
	Hijack                                                []string
	VPN, TCP, Unified, DNS, IPv6, Fake, Sniffer, Override bool
}
type RouteMatch struct {
	// Only actual rule matches have an index and a configuration generation.
	Index                                  *int    `json:"index,omitempty"`
	Generation                             *uint64 `json:"generation,omitempty"`
	RuleType, RulePayload, Proxy, Resolved string
}
type Probe struct {
	At    int64
	Delay uint16
}
type Health struct {
	Name    string
	Alive   bool
	Samples []Probe
}
type Answer struct {
	Kind, Result string
	Millis       int64
}

type UsageKey struct{ Day, Dimension, Name string }
type Bytes struct{ Upload, Download int64 }
type Usage struct {
	UsageKey
	Bytes
}
type LiveTraffic struct {
	Rates   TrafficStats
	Entries []Usage
}
type ProviderRef struct{ Kind, Name string }
