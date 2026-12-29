package mihomo

import (
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
	"errors"
	"sync"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/common/observable"
	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/listener"
	mlog "github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// EmbeddedEngine runs mihomo in-process across all platforms.
type EmbeddedEngine struct {
	startUp, startDown int64
	raw                string
	base               string
	overrides          model.Overrides
	providerErrors     sync.Map
	geoMu              sync.Mutex
	generation         uint64
	Root               string
	mu                 sync.Mutex
	active             bool
	opts               kernel.StartOptions
	done               chan error
	logMu              sync.RWMutex
	logHandler         func(level, message string)
	logSub             observable.Subscription[mlog.Event]
}

func NewEmbeddedEngine(root string) *EmbeddedEngine {
	return &EmbeddedEngine{Root: root}
}

func (e *EmbeddedEngine) SetLogHandler(fn func(level, message string)) {
	e.logMu.Lock()
	defer e.logMu.Unlock()
	e.logHandler = fn
}

func (e *EmbeddedEngine) Compile(node model.Node, route routing.Config, opts kernel.StartOptions) (string, error) {
	return Compile(node, route, opts)
}

func (e *EmbeddedEngine) CompileAll(nodes []model.Node, route routing.Config, opts kernel.StartOptions) (string, error) {
	return CompileAll(nodes, route, opts)
}

func (e *EmbeddedEngine) InjectRuntime(rawConfig string, route routing.Config, opts kernel.StartOptions) (string, error) {
	return InjectRuntime(rawConfig, route, opts)
}

// Validate performs the same config parse as Start/Reload without applying
// listeners, tunnel state or the configuration to the running session.
func (e *EmbeddedEngine) Validate(raw string, opts kernel.StartOptions) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	merged, err := overlay(raw, e.overrides, opts.VPN)
	if err != nil {
		return err
	}
	constant.SetHomeDir(e.Root)
	_, err = executor.ParseWithBytes([]byte(merged))
	return err
}

func (e *EmbeddedEngine) Start(config string, opts kernel.StartOptions) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active || (opts.VPN && opts.TunFD < 0) {
		return errors.New("invalid tunnel state")
	}
	base := config
	config, err := overlay(base, e.overrides, opts.VPN)
	if err != nil {
		return err
	}
	e.startUp, e.startDown = statistic.DefaultManager.Total()
	constant.SetHomeDir(e.Root)
	if err := hub.Parse([]byte(config)); err != nil {
		return err
	}
	e.opts = opts
	e.raw = config
	e.base = base
	e.generation++
	e.active = true
	e.done = make(chan error, 1)
	if e.logSub == nil {
		sub := mlog.Subscribe()
		e.logSub = sub
		go e.forwardLogs(sub)
	}
	return nil
}

func (e *EmbeddedEngine) RuntimeOptions() kernel.StartOptions {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.opts
}

func (e *EmbeddedEngine) Reload(raw string, saved map[string]string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		return errors.New("kernel is not active")
	}
	merged, err := overlay(raw, e.overrides, e.opts.VPN)
	if err != nil {
		return err
	}
	if err = e.applyLocked(merged, saved, false); err != nil {
		return err
	}
	e.base = raw
	return nil
}
func (e *EmbeddedEngine) applyLocked(raw string, saved map[string]string, preserveTun bool) error {
	cfg, err := executor.ParseWithBytes([]byte(raw))
	if err != nil {
		return err
	}
	if preserveTun {
		cfg.General.Tun = listener.LastTunConf
	}
	executor.ApplyConfig(cfg, false)
	e.raw = raw
	e.generation++
	e.providerErrors.Clear()
	// Restoring selections is not a user-initiated switch. Leave existing connections open.
	for group, name := range saved {
		if p := tunnel.Proxies()[group]; p != nil && name != "" {
			if sel, ok := p.Adapter().(outboundgroup.SelectAble); ok {
				_ = sel.Set(name)
			}
		}
	}
	return nil
}

func (e *EmbeddedEngine) forwardLogs(sub observable.Subscription[mlog.Event]) {
	for ev := range sub {
		if ev.LogLevel == mlog.SILENT || ev.LogLevel < mlog.Level() {
			continue
		}
		e.logMu.RLock()
		fn := e.logHandler
		e.logMu.RUnlock()
		if fn == nil {
			continue
		}
		level := "info"
		switch ev.LogLevel {
		case mlog.DEBUG:
			level = "debug"
		case mlog.ERROR:
			level = "error"
		case mlog.WARNING:
			level = "warn"
		}
		fn(level, "[mihomo] "+ev.Payload)
	}
}

func (e *EmbeddedEngine) Stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		return nil
	}
	if e.logSub != nil {
		mlog.UnSubscribe(e.logSub)
		e.logSub = nil
	}
	executor.Shutdown()
	e.raw = ""
	e.base = ""
	e.providerErrors.Clear()
	e.active = false
	if e.done != nil {
		close(e.done)
		e.done = nil
	}
	return nil
}

func (e *EmbeddedEngine) Active() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.active
}

func (e *EmbeddedEngine) Done() <-chan error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.done
}
