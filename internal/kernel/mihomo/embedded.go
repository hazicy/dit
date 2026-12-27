package mihomo

import (
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
	"encoding/json"
	"errors"
	"sync"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// EmbeddedEngine runs mihomo in-process (mobile platforms).
type EmbeddedEngine struct {
	Root   string
	mu     sync.Mutex
	active bool
	done   chan error
}

func NewEmbeddedEngine(root string) *EmbeddedEngine {
	return &EmbeddedEngine{Root: root}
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

func (e *EmbeddedEngine) ParseGroups(rawConfig string, saved map[string]string) []model.ProxyGroup {
	return ParseYAMLGroups(rawConfig, saved)
}

func (e *EmbeddedEngine) BuildGroups(nodes []model.Node, saved map[string]string) []model.ProxyGroup {
	return BuildGroups(nodes, saved)
}

func (e *EmbeddedEngine) Groups() ([]model.ProxyGroup, error) {
	e.mu.Lock()
	active := e.active
	e.mu.Unlock()
	if !active {
		return nil, nil
	}
	type groupInfo interface {
		Now() string
		Providers() []any
	}
	var out []model.ProxyGroup
	for name, p := range tunnel.Proxies() {
		if name == "GLOBAL" {
			continue
		}
		if p.Type() != constant.Selector && p.Type() != constant.URLTest && p.Type() != constant.Fallback {
			continue
		}
		raw, err := p.MarshalJSON()
		if err != nil {
			continue
		}
		var info struct {
			Now string   `json:"now"`
			All []string `json:"all"`
		}
		if err := json.Unmarshal(raw, &info); err != nil || len(info.All) == 0 {
			continue
		}
		out = append(out, model.ProxyGroup{
			Name:    name,
			Type:    p.Type().String(),
			Now:     info.Now,
			Proxies: info.All,
		})
	}
	return out, nil
}

func (e *EmbeddedEngine) Start(config string, opts kernel.StartOptions) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active || (opts.VPN && opts.TunFD < 0) {
		return errors.New("invalid tunnel state")
	}
	constant.SetHomeDir(e.Root)
	if err := hub.Parse([]byte(config)); err != nil {
		return err
	}
	e.active = true
	e.done = make(chan error, 1)
	return nil
}

func (e *EmbeddedEngine) Stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		return nil
	}
	executor.Shutdown()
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

func (e *EmbeddedEngine) Traffic() (model.TrafficStats, error) {
	e.mu.Lock()
	active := e.active
	e.mu.Unlock()
	if !active {
		return model.TrafficStats{}, nil
	}
	snap := statistic.DefaultManager.Snapshot()
	return model.TrafficStats{
		Upload:   snap.UploadTotal,
		Download: snap.DownloadTotal,
	}, nil
}

func (e *EmbeddedEngine) SelectProxy(group, name string) error {
	e.mu.Lock()
	active := e.active
	e.mu.Unlock()
	if !active {
		return nil
	}
	p, ok := tunnel.Proxies()[group]
	if !ok {
		return errors.New("proxy group not found")
	}
	type selectable interface {
		ForceSet(name string) error
	}
	if ap, ok := p.(*adapter.Proxy); ok {
		if sel, ok := ap.ProxyAdapter.(selectable); ok {
			return sel.ForceSet(name)
		}
	}
	return errors.New("proxy group is not selectable")
}

func (e *EmbeddedEngine) SetMode(mode routing.Mode) error {
	e.mu.Lock()
	active := e.active
	e.mu.Unlock()
	if !active {
		return nil
	}
	switch mode {
	case routing.ModeDirect:
		tunnel.SetMode(tunnel.Direct)
	case routing.ModeGlobal:
		tunnel.SetMode(tunnel.Global)
	default:
		tunnel.SetMode(tunnel.Rule)
	}
	return nil
}

func (e *EmbeddedEngine) SetTUN(bool) error {
	return nil
}
