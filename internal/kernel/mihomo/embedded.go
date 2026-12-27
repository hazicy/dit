package mihomo

import (
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
	"errors"
	"sync"

	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/hub/executor"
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
