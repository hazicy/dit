package app

import (
	"dit/internal/diagnostics"
	"dit/internal/kernel"
	"dit/internal/model"
	"errors"
	"sort"
	"sync"
	"time"
)

type usageStore interface {
	AddUsage(map[model.UsageKey]model.Bytes) error
	Usage(string, string) ([]model.Usage, error)
}
type TrafficService struct {
	kernel         kernel.Monitor
	store          usageStore
	logger         *diagnostics.Logger
	meter          meter
	quit, finished chan struct{}
	wake           chan struct{}
}

func newTraffic(k kernel.Monitor, store usageStore, logger *diagnostics.Logger) *TrafficService {
	t := &TrafficService{kernel: k, store: store, logger: logger, wake: make(chan struct{}, 1), quit: make(chan struct{}), finished: make(chan struct{})}
	go t.collect()
	return t
}
func (t *TrafficService) stopCollector() { close(t.quit); <-t.finished }

// A single sampler serves every view and persists only byte deltas.
type meter struct {
	mu          sync.Mutex
	running     bool
	previous    model.Bytes
	connections map[string]model.Bytes
	pending     map[model.UsageKey]model.Bytes
	changed     chan struct{}
	latest      []model.Usage
	rate        model.TrafficStats
}

func delta(now, prev int64) int64 {
	if now < prev {
		return now
	}
	return now - prev
}
func (m *meter) record(day string, stats model.TrafficStats, connections []model.Connection) {
	if m.pending == nil {
		m.pending = make(map[model.UsageKey]model.Bytes)
	}
	next := make(map[string]model.Bytes, len(connections))
	live := make(map[model.UsageKey]model.Bytes)
	add := func(kind, name string, cur, prev model.Bytes) {
		k := model.UsageKey{Day: day, Dimension: kind, Name: name}
		v := live[k]
		v.Upload += cur.Upload
		v.Download += cur.Download
		live[k] = v
		u, d := delta(cur.Upload, prev.Upload), delta(cur.Download, prev.Download)
		if u == 0 && d == 0 {
			return
		}
		sum := m.pending[k]
		sum.Upload += u
		sum.Download += d
		m.pending[k] = sum
	}
	total := model.Bytes{Upload: stats.Upload, Download: stats.Download}
	add("total", "", total, m.previous)
	m.previous = total
	for _, c := range connections {
		b := model.Bytes{Upload: c.Upload, Download: c.Download}
		prev := m.connections[c.ID]
		next[c.ID] = b
		add("process", c.Process, b, prev)
		for i, name := range c.Chains {
			if i == 0 {
				add("node", name, b, prev)
			} else {
				add("group", name, b, prev)
			}
		}
	}
	m.connections = next
	m.rate = stats
	m.latest = nil
	for k, v := range live {
		if k.Dimension != "total" {
			m.latest = append(m.latest, model.Usage{UsageKey: k, Bytes: v})
		}
	}
	if m.changed != nil {
		close(m.changed)
	}
	m.changed = make(chan struct{})
}
func (a *TrafficService) sample(flush bool) {
	m := &a.meter
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		stats, err := a.kernel.Traffic()
		conns, err2 := a.kernel.Connections()
		if err == nil && err2 == nil {
			m.record(time.Now().Format(time.DateOnly), stats, conns)
		}
	}
	if flush {
		if err := a.flushLocked(); err != nil {
			a.logger.Error(err.Error())
		}
	}
}
func (a *TrafficService) flushLocked() error {
	if err := a.store.AddUsage(a.meter.pending); err != nil {
		return err
	}
	clear(a.meter.pending)
	return nil
}
func (a *TrafficService) startMeter() {
	m := &a.meter
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		return
	}
	m.running = true
	if m.changed == nil {
		m.changed = make(chan struct{})
	}
	select {
	case a.wake <- struct{}{}:
	default:
	}
	m.connections = nil
	m.previous = model.Bytes{}
}
func (a *App) startKernel(cfg string, opts kernel.StartOptions) error {
	if err := a.kernel.Start(cfg, opts); err != nil {
		return err
	}
	a.Traffic.startMeter()
	a.Traffic.sample(false)
	return nil
}
func (a *App) stopKernel() error {
	a.Traffic.sample(false)
	m := &a.Traffic.meter
	m.mu.Lock()
	defer m.mu.Unlock()

	m.running = false
	if m.changed != nil {
		close(m.changed)
		m.changed = nil
	}
	return errors.Join(a.Traffic.flushLocked(), a.kernel.Stop())
}
func (a *TrafficService) collect() {
	defer close(a.finished)
	for {
		select {
		case <-a.quit:
			return
		case <-a.wake:
		}
		timer := time.NewTicker(time.Second)
		for i := 1; ; i++ {
			select {
			case <-a.quit:
				timer.Stop()
				return
			case <-timer.C:
				a.meter.mu.Lock()
				running := a.meter.running
				a.meter.mu.Unlock()
				if !running {
					timer.Stop()
					break
				}
				a.sample(i%10 == 0)
				continue
			}
			break
		}
	}
}
func (a *TrafficService) usage(start, end time.Time) ([]model.Usage, error) {
	a.meter.mu.Lock()
	defer a.meter.mu.Unlock()
	if err := a.flushLocked(); err != nil {
		return nil, err
	}
	return a.store.Usage(start.Format(time.DateOnly), end.Format(time.DateOnly))
}

// NextTraffic waits for the shared sampler. Each reader observes the same
// broadcast without adding a timer or retaining a subscriber after it leaves.
func (a *TrafficService) NextTraffic() (model.TrafficStats, error) {
	m := &a.meter
	m.mu.Lock()
	wait := m.changed
	m.mu.Unlock()
	if wait != nil {
		select {
		case <-wait:
		case <-a.quit:
		case <-time.After(3 * time.Second):
			return model.TrafficStats{}, errors.New("traffic sampling timed out")
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.running || wait == nil {
		return model.TrafficStats{}, errors.New("kernel is offline")
	}
	return m.rate, nil
}
func (t *TrafficService) History(period string) ([]model.Usage, error) {
	layout := time.DateOnly
	if len(period) == 7 {
		layout = "2006-01"
	}
	start, err := time.ParseInLocation(layout, period, time.Local)
	if err != nil {
		return nil, err
	}
	end := start.AddDate(0, 0, 1)
	if layout == "2006-01" {
		end = start.AddDate(0, 1, 0)
	}
	return t.usage(start, end)
}

func (t *TrafficService) Live() (model.LiveTraffic, error) {
	if _, err := t.NextTraffic(); err != nil {
		return model.LiveTraffic{}, err
	}
	m := &t.meter
	m.mu.Lock()
	out := model.LiveTraffic{Rates: m.rate, Entries: append([]model.Usage{}, m.latest...)}
	m.mu.Unlock()
	sort.Slice(out.Entries, func(i, j int) bool {
		x, y := out.Entries[i], out.Entries[j]
		if x.Dimension != y.Dimension {
			return x.Dimension < y.Dimension
		}
		return x.Name < y.Name
	})
	return out, nil
}
