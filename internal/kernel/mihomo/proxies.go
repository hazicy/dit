package mihomo

import (
	"context"
	"dit/internal/model"
	"encoding/json"
	"errors"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

const (
	defaultDelayTestURL = "https://www.gstatic.com/generate_204"
	defaultDelayTimeout = 5 * time.Second
)

func (e *EmbeddedEngine) testURLLocked() string {
	if e.overrides.TestURL != "" {
		return e.overrides.TestURL
	}
	return defaultDelayTestURL
}

func (e *EmbeddedEngine) testURL() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.testURLLocked()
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

	lastDelay := func(p constant.Proxy) int64 {
		if p == nil {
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
		if group, ok := proxies[name].Adapter().(outboundgroup.ProxyGroup); ok {
			for _, mp := range group.Proxies() {
				m := mp.Name()
				if t := mp.Type().String(); t != "" {
					memberTypes[m] = model.FormatProxyType(t)
				}
				if d := lastDelay(mp); d > 0 {
					memberDelays[m] = d
				} else if leaf := resolveLeaf(m); leaf != m {
					if d := lastDelay(proxies[leaf]); d > 0 {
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
		testURL = e.testURL()
	}

	g, ok := p.Adapter().(outboundgroup.ProxyGroup)
	if !ok {
		return nil, errors.New("invalid proxy group")
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultDelayTimeout)
	defer cancel()
	delays, err := g.URLTest(ctx, testURL, nil)
	if err != nil && delays == nil {
		return nil, err
	}
	results := make(map[string]int64)
	for _, member := range g.Proxies() {
		if isBuiltinProxy(member.Type()) {
			continue
		}
		name := member.Name()
		results[name] = -1
		if delay := delays[name]; delay > 0 {
			results[name] = int64(delay)
		}
	}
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
		for _, src := range tunnel.Providers() {
			if src.VehicleType() == provider.Compatible {
				continue
			}
			for _, candidate := range src.Proxies() {
				if candidate.Name() != name {
					continue
				}
				if p != nil {
					return -1, errors.New("ambiguous provider proxy name")
				}
				p = candidate
			}
		}
	}
	if p == nil {
		return -1, errors.New("proxy not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultDelayTimeout)
	defer cancel()
	delay, err := p.URLTest(ctx, e.testURL(), nil)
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
	sel, ok := p.Adapter().(outboundgroup.SelectAble)
	if !ok {
		return errors.New("proxy group is not selectable")
	}
	if err := sel.Set(name); err != nil {
		return err
	}
	closeGroupConnections(group)
	return nil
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
	sel, ok := p.Adapter().(outboundgroup.SelectAble)
	if !ok || p.Type() == constant.Selector {
		return errors.New("group cannot be unfixed")
	}
	sel.ForceSet("")
	closeGroupConnections(group)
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
