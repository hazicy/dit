package mihomo

import (
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
	"encoding/json"
	"errors"
	"strconv"
	"sync"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/listener"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// EmbeddedEngine runs mihomo in-process across all platforms.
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

func (e *EmbeddedEngine) Groups() ([]model.ProxyGroup, error) {
	e.mu.Lock()
	active := e.active
	e.mu.Unlock()
	if !active {
		return nil, nil
	}
	proxies := tunnel.Proxies()
	type proxyMeta struct {
		Type    string   `json:"type"`
		Now     string   `json:"now"`
		Fixed   string   `json:"fixed"`
		Icon    string   `json:"icon"`
		All     []string `json:"all"`
		History []struct {
			Delay int64 `json:"delay"`
		} `json:"history"`
	}
	parsed := make(map[string]proxyMeta, len(proxies))
	for name, p := range proxies {
		raw, err := p.MarshalJSON()
		if err != nil {
			continue
		}
		var info proxyMeta
		if err := json.Unmarshal(raw, &info); err != nil {
			continue
		}
		if info.Type == "" {
			info.Type = p.Type().String()
		}
		parsed[name] = info
	}

	resolveLeaf := func(start string) string {
		cur := start
		visited := make(map[string]struct{}, 8)
		for cur != "" {
			if _, ok := visited[cur]; ok {
				break
			}
			visited[cur] = struct{}{}
			next, ok := parsed[cur]
			if !ok || next.Now == "" || next.Now == cur {
				break
			}
			cur = next.Now
		}
		return cur
	}

	includeGlobal := tunnel.Mode() == tunnel.Global
	out := make([]model.ProxyGroup, 0, len(parsed))
	seen := make(map[string]struct{}, len(parsed))
	appendGroup := func(name string) {
		if name == "GLOBAL" && !includeGlobal {
			return
		}
		if _, ok := seen[name]; ok {
			return
		}
		p, ok := parsed[name]
		if !ok || len(p.All) == 0 {
			return
		}
		seen[name] = struct{}{}
		memberTypes := make(map[string]string, len(p.All))
		memberDelays := make(map[string]int64)
		for _, m := range p.All {
			if mp, ok := parsed[m]; ok {
				if mp.Type != "" {
					memberTypes[m] = model.FormatProxyType(mp.Type)
				}
				if n := len(mp.History); n > 0 && mp.History[n-1].Delay > 0 {
					memberDelays[m] = mp.History[n-1].Delay
				} else if leaf := resolveLeaf(m); leaf != m {
					if lp, ok := parsed[leaf]; ok {
						if n := len(lp.History); n > 0 && lp.History[n-1].Delay > 0 {
							memberDelays[m] = lp.History[n-1].Delay
						}
					}
				}
			}
		}
		resolved := resolveLeaf(p.Now)
		if resolved == p.Now {
			resolved = ""
		}
		out = append(out, model.ProxyGroup{
			Name:         name,
			Type:         p.Type,
			TypeLabel:    model.FormatProxyType(p.Type),
			Selectable:   model.IsSelectableGroupType(p.Type),
			Now:          p.Now,
			ResolvedNow:  resolved,
			Fixed:        p.Fixed,
			Icon:         p.Icon,
			Proxies:      p.All,
			MemberTypes:  memberTypes,
			MemberDelays: memberDelays,
		})
	}
	if includeGlobal {
		appendGroup("GLOBAL")
	}
	if global, ok := parsed["GLOBAL"]; ok {
		for _, name := range global.All {
			appendGroup(name)
		}
	}
	for name := range parsed {
		appendGroup(name)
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

func (e *EmbeddedEngine) TestGroupDelay(group string) (map[string]int64, error) {
	return nil, nil
}

func (e *EmbeddedEngine) TestProxyDelay(name string) (int64, error) {
	return -1, nil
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
		Set(name string) error
	}
	type forceSelectable interface {
		ForceSet(name string)
	}
	if ap, ok := p.(*adapter.Proxy); ok {
		if sel, ok := ap.ProxyAdapter.(selectable); ok {
			if err := sel.Set(name); err != nil {
				return err
			}
			closeGroupConnections(group)
			return nil
		}
		if sel, ok := ap.ProxyAdapter.(forceSelectable); ok {
			sel.ForceSet(name)
			closeGroupConnections(group)
			return nil
		}
	}
	return errors.New("proxy group is not selectable")
}

func (e *EmbeddedEngine) UnfixProxy(group string) error {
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
	type unfixable interface {
		UnFix()
	}
	if ap, ok := p.(*adapter.Proxy); ok {
		if uf, ok := ap.ProxyAdapter.(unfixable); ok {
			uf.UnFix()
			closeGroupConnections(group)
			return nil
		}
	}
	return nil
}

func closeGroupConnections(group string) {
	statistic.DefaultManager.Range(func(c statistic.Tracker) bool {
		info := c.Info()
		if info == nil {
			return true
		}
		for _, chain := range info.Chain {
			if chain == group {
				_ = c.Close()
				break
			}
		}
		return true
	})
}

func (e *EmbeddedEngine) Connections() ([]model.Connection, error) {
	e.mu.Lock()
	active := e.active
	e.mu.Unlock()
	if !active {
		return nil, nil
	}
	snap := statistic.DefaultManager.Snapshot()
	if snap == nil {
		return nil, nil
	}
	out := make([]model.Connection, 0, len(snap.Connections))
	for _, c := range snap.Connections {
		if c == nil {
			continue
		}
		host := c.Metadata.Host
		if host == "" {
			host = c.Metadata.DstIP.String()
		}
		if c.Metadata.DstPort != 0 {
			host = host + ":" + strconv.Itoa(int(c.Metadata.DstPort))
		}
		rule := c.Rule
		if c.RulePayload != "" {
			rule = rule + "(" + c.RulePayload + ")"
		}
		out = append(out, model.Connection{
			ID:       c.UUID.String(),
			Host:     host,
			Network:  c.Metadata.NetWork.String(),
			Rule:     rule,
			Chains:   c.Chain,
			Upload:   c.UploadTotal.Load(),
			Download: c.DownloadTotal.Load(),
			Start:    c.Start.Unix(),
		})
	}
	return out, nil
}

func (e *EmbeddedEngine) CloseConnection(id string) error {
	e.mu.Lock()
	active := e.active
	e.mu.Unlock()
	if !active || id == "" {
		return nil
	}
	statistic.DefaultManager.Range(func(c statistic.Tracker) bool {
		if info := c.Info(); info != nil && info.UUID.String() == id {
			_ = c.Close()
			return false
		}
		return true
	})
	return nil
}

func (e *EmbeddedEngine) CloseAllConnections() error {
	e.mu.Lock()
	active := e.active
	e.mu.Unlock()
	if !active {
		return nil
	}
	statistic.DefaultManager.Range(func(c statistic.Tracker) bool {
		_ = c.Close()
		return true
	})
	return nil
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

func (e *EmbeddedEngine) SetTUN(enabled bool) error {
	e.mu.Lock()
	active := e.active
	e.mu.Unlock()
	if !active {
		return nil
	}
	tunConf := listener.LastTunConf
	tunConf.Enable = enabled
	if enabled {
		if tunConf.Stack == 0 {
			tunConf.Stack = constant.TunMixed
		}
		tunConf.AutoRoute = true
		tunConf.AutoDetectInterface = true
		if len(tunConf.DNSHijack) == 0 {
			tunConf.DNSHijack = []string{"any:53"}
		}
	}
	listener.ReCreateTun(tunConf, tunnel.Tunnel)
	return nil
}
