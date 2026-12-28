package mihomo

import (
	"dit/internal/model"
	"strconv"

	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

func (e *EmbeddedEngine) Traffic() (model.TrafficStats, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		return model.TrafficStats{}, nil
	}
	up, down := statistic.DefaultManager.Total()
	u, d := statistic.DefaultManager.Now()
	return model.TrafficStats{
		UploadRate: u, DownloadRate: d,
		Upload:   max(0, up-e.startUp),
		Download: max(0, down-e.startDown),
	}, nil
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
			ID:          c.UUID.String(),
			Source:      c.Metadata.SourceAddress(),
			Destination: c.Metadata.RemoteAddress(),
			Process:     c.Metadata.Process,
			ProcessPath: c.Metadata.ProcessPath,
			Inbound:     c.Metadata.Type.String(),
			SniffHost:   c.Metadata.SniffHost,
			DNSMode:     c.Metadata.DNSMode.String(),
			Host:        host,
			Network:     c.Metadata.NetWork.String(),
			Rule:        rule,
			Chains:      c.Chain,
			Upload:      c.UploadTotal.Load(),
			Download:    c.DownloadTotal.Load(),
			Start:       c.Start.Unix(),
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

func (e *EmbeddedEngine) Rules() ([]model.Rule, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.active {
		return nil, nil
	}
	rules := tunnel.Rules()
	providers := tunnel.RuleProviders()
	out := make([]model.Rule, 0, len(rules))
	for i, r := range rules {
		item := model.Rule{Index: i, Generation: e.generation,
			Type:    r.RuleType().String(),
			Payload: r.Payload(),
			Proxy:   r.Adapter(),
		}
		if w, ok := r.(constant.RuleWrapper); ok {
			item.Disabled = w.IsDisabled()
			item.Hits = w.HitCount()
			item.Misses = w.MissCount()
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
