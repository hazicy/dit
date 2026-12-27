package kernel

import (
	"dit/internal/model"
	"dit/internal/routing"
)

// StartOptions configures how the proxy kernel starts a session.
type StartOptions struct {
	VPN              bool
	DesktopTUN       bool
	MixedPort        int
	ControllerPort   int
	ControllerSecret string
	TunFD            int32
}

// Kernel is the minimal, replaceable proxy kernel interface.
// Desktop uses an out-of-process runner; mobile uses an in-process embedded runner.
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
	SetMode(mode routing.Mode) error
	SetTUN(enabled bool) error
}

// ProfileRunner is an optional capability for kernels that can validate and run local profile files.
type ProfileRunner interface {
	ValidateFile(path string) error
	StartFile(path string) error
}
