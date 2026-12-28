package kernel

import (
	"dit/internal/model"
	"dit/internal/routing"
)

// StartOptions configures how the proxy kernel starts a session.
type StartOptions struct {
	VPN        bool
	DesktopTUN bool
	AllowLAN   bool
	MixedPort  int
	TunFD      int32
	ProfileID  string // empty preserves automatic mode; explicit profiles isolate caches
}

type Kernel interface {
	Compiler
	Lifecycle
	Proxies
	Monitor
	Network
	Providers
	Runtime
}

type Compiler interface {
	Validate(string, StartOptions) error
	Compile(node model.Node, route routing.Config, opts StartOptions) (string, error)
	CompileAll(nodes []model.Node, route routing.Config, opts StartOptions) (string, error)
	InjectRuntime(rawConfig string, route routing.Config, opts StartOptions) (string, error)
}

type Lifecycle interface {
	RuntimeOptions() StartOptions
	Reload(string, map[string]string) error
	Start(config string, opts StartOptions) error
	Stop() error
	Active() bool
	Done() <-chan error
}

type Proxies interface {
	Groups() ([]model.ProxyGroup, error)
	TestGroupDelay(group string) (map[string]int64, error)
	TestProxyDelay(name string) (int64, error)
	SelectProxy(group, name string) error
	UnfixProxy(group string) error
}

type Monitor interface {
	SetLogHandler(fn func(level, message string))
	Rules() ([]model.Rule, error)
	Memory() uint64
	Traffic() (model.TrafficStats, error)
	Connections() ([]model.Connection, error)
	CloseConnection(id string) error
	CloseAllConnections() error
}

type Network interface {
	SetMode(mode routing.Mode) error
	SetTUN(enabled bool) error
	SetAllowLAN(enabled bool) error
	SetMixedPort(port int) error
	FlushDNS() error
}

type Providers interface {
	UpdateProviders() error
	Providers() []model.Provider
	UpdateProvider(kind, name string) error
	CheckProvider(name string) error
}

type Runtime interface {
	Configure(model.Overrides) error
	Inspect() (model.Runtime, error)
	SetRule(model.RuleChange) error
	Health() []model.Health
	Resolve(string) ([]model.Answer, error)
	Reverse(string) (string, error)
	ClearDNS() error
	ClearFakeIP() error
	UpdateGeo(model.GeoDatabase) error
	MatchRule(string) (model.RouteMatch, error)
	FreeMemory() uint64
}
