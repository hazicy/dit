package mihomo

import (
	"context"
	"dit/internal/model"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/metacubex/mihomo/component/geodata"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/updater"
	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/tunnel"
)

func (e *EmbeddedEngine) SetRule(c model.RuleChange) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	rules := tunnel.Rules()
	if !e.active || c.Generation != e.generation || c.Index < 0 || c.Index >= len(rules) {
		return errors.New("rules changed, please refresh")
	}
	w, ok := rules[c.Index].(constant.RuleWrapper)
	if !ok {
		return errors.New("rule cannot be modified")
	}
	w.SetDisabled(c.Disabled)
	return nil
}
func (e *EmbeddedEngine) Reverse(address string) (string, error) {
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return "", err
	}
	host, ok := resolver.FindHostByIP(ip)
	if !ok {
		return "", errors.New("no FakeIP mapping found")
	}
	return host, nil
}
func (e *EmbeddedEngine) ClearDNS() error { resolver.ClearCache(); return nil }
func (e *EmbeddedEngine) ClearFakeIP() error {
	if m := resolver.DefaultHostMapper; m != nil {
		return m.FlushFakeIP()
	}
	return nil
}
func (e *EmbeddedEngine) UpdateGeo(op model.GeoDatabase) error {
	if !e.geoMu.TryLock() {
		return errors.New("database update already in progress")
	}
	defer e.geoMu.Unlock()
	switch op {
	case model.GeoSite:
		return updater.UpdateGeoSite()
	case model.GeoIP:
		if geodata.GeodataMode() {
			return updater.UpdateGeoIp()
		}
		return updater.UpdateMMDB()
	}
	return errors.New("invalid geo database")
}
func (e *EmbeddedEngine) Resolve(host string) ([]model.Answer, error) {
	if host == "" || strings.ContainsAny(host, " /:") {
		return nil, errors.New("invalid domain name")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var out []model.Answer
	for _, q := range []struct {
		name string
		fn   func(context.Context, string) ([]netip.Addr, error)
	}{{"A", resolver.LookupIPv4}, {"AAAA", resolver.LookupIPv6}} {
		start := time.Now()
		ips, err := q.fn(ctx, host)
		text := fmt.Sprint(ips)
		if err != nil {
			text = err.Error()
		}
		out = append(out, model.Answer{Kind: q.name, Result: text, Millis: time.Since(start).Milliseconds()})
	}
	return out, nil
}

func (e *EmbeddedEngine) Health() []model.Health {
	nodes := map[string]constant.Proxy{}
	for name, p := range tunnel.Proxies() {
		if !isGroupType(p.Type()) && !isBuiltinProxy(p.Type()) {
			nodes[name] = p
		}
	}
	for name, src := range tunnel.Providers() {
		if src.VehicleType() == provider.Compatible {
			continue
		}
		for _, p := range src.Proxies() {
			nodes[name+" / "+p.Name()] = p
		}
	}

	out := make([]model.Health, 0, len(nodes))
	for name, p := range nodes {
		h := model.Health{Name: name, Alive: p.AliveForTestUrl(""), Samples: []model.Probe{}}
		for _, s := range p.DelayHistory() {
			h.Samples = append(h.Samples, model.Probe{At: s.Time.Unix(), Delay: s.Delay})
		}
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
