package mihomo

import (
	"context"
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/common/observable"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/listener"
	mlog "github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

const (
	defaultDelayTestURL = "https://www.gstatic.com/generate_204"
	defaultDelayTimeout = 5 * time.Second
)

// EmbeddedEngine runs mihomo in-process across all platforms.
type EmbeddedEngine struct {
	Root       string
	mu         sync.Mutex
	active     bool
	done       chan error
	logHandler func(level, message string)
	logSub     observable.Subscription[mlog.Event]
}

func NewEmbeddedEngine(root string) *EmbeddedEngine {
	return &EmbeddedEngine{Root: root}
}

func (e *EmbeddedEngine) SetLogHandler(fn func(level, message string)) {
	e.mu.Lock()
	defer e.mu.Unlock()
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

type groupMeta struct {
	Type    string   `json:"type"`
	Now     string   `json:"now"`
	Fixed   string   `json:"fixed"`
	Icon    string   `json:"icon"`
	TestURL string   `json:"testUrl"`
	All     []string `json:"all"`
}

func isGroupType(t constant.AdapterType) bool {
	switch t {
	case constant.Selector, constant.URLTest, constant.Fallback, constant.LoadBalance, constant.Relay:
		return true
	default:
		return false
	}
}

func parseGroupMeta(p constant.Proxy) (groupMeta, bool) {
	if !isGroupType(p.Type()) {
		return groupMeta{}, false
	}
	raw, err := p.MarshalJSON()
	if err != nil {
		return groupMeta{}, false
	}
	var info groupMeta
	if err := json.Unmarshal(raw, &info); err != nil || len(info.All) == 0 {
		return groupMeta{}, false
	}
	if info.Type == "" {
		info.Type = p.Type().String()
	}
	return info, true
}

func isBuiltinProxy(t constant.AdapterType) bool {
	switch t {
	case constant.Direct, constant.Reject, constant.RejectDrop, constant.Pass, constant.Compatible:
		return true
	default:
		return false
	}
}

func (e *EmbeddedEngine) Groups() ([]model.ProxyGroup, error) {
	e.mu.Lock()
	active := e.active
	e.mu.Unlock()
	if !active {
		return nil, nil
	}
	proxies := tunnel.Proxies()
	groups := make(map[string]groupMeta)
	for name, p := range proxies {
		if info, ok := parseGroupMeta(p); ok {
			groups[name] = info
		}
	}

	lastDelay := func(name string) int64 {
		p, ok := proxies[name]
		if !ok {
			return 0
		}
		if hist := p.DelayHistory(); len(hist) > 0 {
			if d := hist[len(hist)-1].Delay; d > 0 {
				return int64(d)
			}
		}
		return 0
	}

	resolveLeaf := func(start string) string {
		cur := start
		visited := make(map[string]struct{}, 8)
		for cur != "" {
			if _, ok := visited[cur]; ok {
				break
			}
			visited[cur] = struct{}{}
			next, ok := groups[cur]
			if !ok || next.Now == "" || next.Now == cur {
				break
			}
			cur = next.Now
		}
		return cur
	}

	includeGlobal := tunnel.Mode() == tunnel.Global
	out := make([]model.ProxyGroup, 0, len(groups))
	seen := make(map[string]struct{}, len(groups))
	appendGroup := func(name string) {
		if name == "GLOBAL" && !includeGlobal {
			return
		}
		if _, ok := seen[name]; ok {
			return
		}
		g, ok := groups[name]
		if !ok || len(g.All) == 0 {
			return
		}
		seen[name] = struct{}{}
		memberTypes := make(map[string]string, len(g.All))
		memberDelays := make(map[string]int64)
		for _, m := range g.All {
			if mp, ok := proxies[m]; ok {
				if t := mp.Type().String(); t != "" {
					memberTypes[m] = model.FormatProxyType(t)
				}
				if d := lastDelay(m); d > 0 {
					memberDelays[m] = d
				} else if leaf := resolveLeaf(m); leaf != m {
					if d := lastDelay(leaf); d > 0 {
						memberDelays[m] = d
					}
				}
			}
		}
		resolved := resolveLeaf(g.Now)
		if resolved == g.Now {
			resolved = ""
		}
		out = append(out, model.ProxyGroup{
			Name:         name,
			Type:         g.Type,
			TypeLabel:    model.FormatProxyType(g.Type),
			Selectable:   model.IsSelectableGroupType(g.Type),
			Now:          g.Now,
			ResolvedNow:  resolved,
			Fixed:        g.Fixed,
			Icon:         g.Icon,
			Proxies:      g.All,
			MemberTypes:  memberTypes,
			MemberDelays: memberDelays,
		})
	}
	if includeGlobal {
		appendGroup("GLOBAL")
	}
	if global, ok := groups["GLOBAL"]; ok {
		for _, name := range global.All {
			appendGroup(name)
		}
	}
	for name := range groups {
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
	if e.logSub == nil {
		sub := mlog.Subscribe()
		e.logSub = sub
		go e.forwardLogs(sub)
	}
	return nil
}

func (e *EmbeddedEngine) forwardLogs(sub observable.Subscription[mlog.Event]) {
	for ev := range sub {
		if ev.LogLevel == mlog.DEBUG || ev.LogLevel == mlog.SILENT {
			continue
		}
		e.mu.Lock()
		fn := e.logHandler
		e.mu.Unlock()
		if fn == nil {
			continue
		}
		level := "info"
		switch ev.LogLevel {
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
	up, down := statistic.DefaultManager.Total()
	return model.TrafficStats{
		Upload:   up,
		Download: down,
	}, nil
}

func (e *EmbeddedEngine) TestGroupDelay(group string) (map[string]int64, error) {
	e.mu.Lock()
	active := e.active
	e.mu.Unlock()
	if !active {
		return nil, errors.New("kernel is not active")
	}
	proxies := tunnel.Proxies()
	p, ok := proxies[group]
	if !ok {
		return nil, errors.New("proxy group not found")
	}
	meta, ok := parseGroupMeta(p)
	if !ok || len(meta.All) == 0 {
		return map[string]int64{}, nil
	}
	testURL := meta.TestURL
	if testURL == "" {
		testURL = defaultDelayTestURL
	}

	results := make(map[string]int64, len(meta.All))
	var resMu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)

	for _, name := range meta.All {
		member, exists := proxies[name]
		if !exists || isBuiltinProxy(member.Type()) {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(n string, pr constant.Proxy) {
			defer wg.Done()
			defer func() { <-sem }()
			ctx, cancel := context.WithTimeout(context.Background(), defaultDelayTimeout)
			defer cancel()
			delay, err := pr.URLTest(ctx, testURL, nil)
			resMu.Lock()
			if err == nil && delay > 0 {
				results[n] = int64(delay)
			} else {
				results[n] = -1
			}
			resMu.Unlock()
		}(name, member)
	}
	wg.Wait()
	return results, nil
}

func (e *EmbeddedEngine) TestProxyDelay(name string) (int64, error) {
	e.mu.Lock()
	active := e.active
	e.mu.Unlock()
	if !active {
		return -1, errors.New("kernel is not active")
	}
	p, ok := tunnel.Proxies()[name]
	if !ok {
		return -1, errors.New("proxy not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultDelayTimeout)
	defer cancel()
	delay, err := p.URLTest(ctx, defaultDelayTestURL, nil)
	if err != nil {
		return -1, err
	}
	return int64(delay), nil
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

func (e *EmbeddedEngine) SetAllowLAN(enabled bool) error {
	if !e.Active() {
		return nil
	}
	listener.SetAllowLan(enabled)
	return nil
}

func (e *EmbeddedEngine) SetMixedPort(port int) error {
	e.mu.Lock()
	active := e.active
	e.mu.Unlock()
	if !active {
		return nil
	}
	listener.ReCreateMixed(port, tunnel.Tunnel)
	return nil
}

func (e *EmbeddedEngine) Rules() ([]model.Rule, error) {
	if !e.Active() {
		return nil, nil
	}
	rules := tunnel.Rules()
	providers := tunnel.RuleProviders()
	out := make([]model.Rule, 0, len(rules))
	for _, r := range rules {
		item := model.Rule{
			Type:    r.RuleType().String(),
			Payload: r.Payload(),
			Proxy:   r.Adapter(),
		}
		if rp, ok := providers[item.Payload]; ok {
			item.Size = rp.Count()
		}
		out = append(out, item)
	}
	return out, nil
}

func (e *EmbeddedEngine) Memory() uint64 {
	if !e.Active() {
		return 0
	}
	return statistic.DefaultManager.Memory()
}

func (e *EmbeddedEngine) FlushDNS() error {
	if !e.Active() {
		return nil
	}
	resolver.ClearCache()
	if resolver.DefaultHostMapper != nil {
		return resolver.DefaultHostMapper.FlushFakeIP()
	}
	return nil
}

func (e *EmbeddedEngine) UpdateProviders() error {
	if !e.Active() {
		return nil
	}
	var targets []provider.Provider
	for _, p := range tunnel.Providers() {
		if p.VehicleType() != provider.Compatible {
			targets = append(targets, p)
		}
	}
	for _, p := range tunnel.RuleProviders() {
		if p.VehicleType() != provider.Compatible {
			targets = append(targets, p)
		}
	}
	if len(targets) == 0 {
		return nil
	}

	var (
		wg    sync.WaitGroup
		errMu sync.Mutex
		errs  []error
	)
	sem := make(chan struct{}, 8)
	for _, p := range targets {
		wg.Add(1)
		sem <- struct{}{}
		go func(pr provider.Provider) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := pr.Update(); err != nil {
				errMu.Lock()
				errs = append(errs, err)
				errMu.Unlock()
			}
		}(p)
	}
	wg.Wait()
	return errors.Join(errs...)
}
