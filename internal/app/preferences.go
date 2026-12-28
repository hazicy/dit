package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"dit/internal/kernel"
	"dit/internal/model"
)

const overridesKey = "runtime.overrides"

type settingsStore interface {
	GetSetting(string) (string, bool, error)
	SetSetting(string, string) error
}
type configuration interface {
	Configure(model.Overrides) error
	Inspect() (model.Runtime, error)
	RuntimeOptions() kernel.StartOptions
}
type SettingsService struct {
	mu      sync.Mutex
	store   settingsStore
	engine  configuration
	current model.Overrides
}

func (s *SettingsService) load() error {
	raw, ok, err := s.store.GetSetting(overridesKey)
	if err != nil || !ok {
		return err
	}
	if err = json.Unmarshal([]byte(raw), &s.current); err != nil {
		return err
	}
	return s.engine.Configure(s.current)
}

func (s *SettingsService) Inspect() (model.Runtime, error) { return s.engine.Inspect() }

func (s *SettingsService) Apply(p model.Overrides) (model.Runtime, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var empty model.Runtime
	if !slices.Contains([]string{"", "debug", "info", "warning", "error", "silent"}, p.Log) {
		return empty, errors.New("invalid log level")
	}
	if !slices.Contains([]string{"", "mixed", "system", "gvisor"}, p.Stack) {
		return empty, errors.New("invalid TUN stack")
	}
	if p.MTU != 0 && (p.MTU < 1280 || p.MTU > 65535) {
		return empty, errors.New("MTU must be between 1280 and 65535")
	}
	if p.TestURL != "" {
		u := strings.TrimSpace(p.TestURL)
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			return empty, errors.New("test URL must start with http:// or https://")
		}
		p.TestURL = u
	}
	if (p.Stack != "" || p.MTU != 0) && s.engine.RuntimeOptions().VPN {
		return empty, errors.New("system VPN owns the tunnel")
	}
	if p.Servers != nil {
		if len(p.Servers) == 0 {
			return empty, errors.New("missing DNS servers")
		}
		for _, v := range p.Servers {
			if strings.TrimSpace(v) == "" {
				return empty, errors.New("empty DNS server")
			}
		}
	}
	next := s.current
	if p.Log != "" {
		next.Log = p.Log
	}
	if p.Stack != "" {
		next.Stack = p.Stack
	}
	if p.MTU != 0 {
		next.MTU = p.MTU
	}
	if p.TestURL != "" {
		next.TestURL = p.TestURL
	}
	if p.Servers != nil {
		next.Servers = slices.Clone(p.Servers)
	}
	if p.TCP != nil {
		v := *p.TCP
		next.TCP = &v
	}
	if p.Unified != nil {
		v := *p.Unified
		next.Unified = &v
	}
	if p.DNS != nil {
		v := *p.DNS
		next.DNS = &v
	}
	if p.IPv6 != nil {
		v := *p.IPv6
		next.IPv6 = &v
	}
	if p.Fake != nil {
		v := *p.Fake
		next.Fake = &v
	}
	if p.Sniffer != nil {
		v := *p.Sniffer
		next.Sniffer = &v
	}
	if p.Override != nil {
		v := *p.Override
		next.Override = &v
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return empty, err
	}
	if err = s.engine.Configure(next); err != nil {
		return empty, err
	}
	if err = s.store.SetSetting(overridesKey, string(raw)); err != nil {
		return empty, errors.Join(err, s.engine.Configure(s.current))
	}
	s.current = next
	return s.engine.Inspect()
}

func (a *App) ApplySettings(p model.Overrides) (model.Runtime, error) {
	a.sessionMu.Lock()
	if a.closed || !a.Active() {
		a.sessionMu.Unlock()
		return model.Runtime{}, errors.New("kernel is offline")
	}
	state, err := a.Settings.Apply(p)
	a.sessionMu.Unlock()
	if err == nil {
		a.emit(model.Event{Type: "settings_changed"})
	}
	return state, err
}
func (a *SettingsService) Pref(key string) (string, bool) {
	if key == "" {
		return "", false
	}
	val, ok, err := a.store.GetSetting("pref:" + key)
	if err != nil || !ok {
		return "", false
	}
	return val, true
}

func (a *SettingsService) SetPref(key, value string) error {
	if key == "" {
		return errors.New("invalid preference key")
	}
	return a.store.SetSetting("pref:"+key, value)
}

// Persist only changes accepted by the live listener. Restore the old runtime
// value if SQLite cannot commit the preference.
func updateNetwork[T bool | int](a *App, key, encoded string, next T, current func() T, set func(T) error) error {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	if a.closed {
		return errors.New("app closed")
	}
	active := a.Active()
	old := current()
	if active {
		if err := set(next); err != nil {
			return err
		}
	}
	if err := a.store.SetSetting(key, encoded); err != nil {
		if active {
			return errors.Join(err, set(old))
		}
		return err
	}
	return nil
}
