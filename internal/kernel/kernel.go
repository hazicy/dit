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
}

// Kernel is the minimal, replaceable proxy kernel interface.
type Kernel interface {
	Compile(node model.Node, route routing.Config, opts StartOptions) (string, error)
	CompileAll(nodes []model.Node, route routing.Config, opts StartOptions) (string, error)
	InjectRuntime(rawConfig string, route routing.Config, opts StartOptions) (string, error)
	Start(config string, opts StartOptions) error
	Stop() error
	Active() bool
	Done() <-chan error
	Traffic() (model.TrafficStats, error)
	Groups() ([]model.ProxyGroup, error)
	TestGroupDelay(group string) (map[string]int64, error)
	TestProxyDelay(name string) (int64, error)
	SelectProxy(group, name string) error
	UnfixProxy(group string) error
	Connections() ([]model.Connection, error)
	CloseConnection(id string) error
	CloseAllConnections() error
	SetMode(mode routing.Mode) error
	SetTUN(enabled bool) error
	SetAllowLAN(enabled bool) error
	SetMixedPort(port int) error
	SetLogHandler(fn func(level, message string))
	Rules() ([]model.Rule, error)
	Memory() uint64
	FlushDNS() error
	UpdateProviders() error
}
