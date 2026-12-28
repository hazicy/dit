package mihomo

import (
	"dit/internal/model"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/tunnel"
)

func (e *EmbeddedEngine) UpdateProviders() error {
	if !e.Active() {
		return nil
	}
	targets := externalProviders()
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
			if err := e.update(pr); err != nil {
				errMu.Lock()
				errs = append(errs, fmt.Errorf("%s %q: %w", pr.Type(), pr.Name(), err))
				errMu.Unlock()
			}
		}(p)
	}
	wg.Wait()
	return errors.Join(errs...)
}

type countedProvider interface {
	provider.Provider
	Count() int
}

func externalProviders() []countedProvider {
	var out []countedProvider
	for _, p := range tunnel.Providers() {
		if p.VehicleType() != provider.Compatible {
			out = append(out, p)
		}
	}
	for _, p := range tunnel.RuleProviders() {
		if p.VehicleType() != provider.Compatible {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Type() != out[j].Type() {
			return out[i].Type() < out[j].Type()
		}
		return out[i].Name() < out[j].Name()
	})
	return out
}

func (e *EmbeddedEngine) Providers() []model.Provider {
	out := []model.Provider{}
	if e.Active() {
		for _, p := range externalProviders() {
			item := model.Provider{Name: p.Name(), Kind: p.Type().String(), Vehicle: p.VehicleType().String(), Count: p.Count()}
			var meta struct {
				UpdatedAt        string
				SubscriptionInfo *model.Quota
			}
			if b, err := json.Marshal(p); err == nil && json.Unmarshal(b, &meta) == nil {
				item.UpdatedAt = meta.UpdatedAt
				item.SubscriptionInfo = meta.SubscriptionInfo
			}
			if msg, ok := e.providerErrors.Load(p); ok {
				item.LastError = msg.(string)
			}
			out = append(out, item)
		}
	}
	return out
}

func (e *EmbeddedEngine) UpdateProvider(kind, name string) error {
	if !e.Active() {
		return errors.New("kernel is not active")
	}
	for _, p := range externalProviders() {
		if p.Name() == name && p.Type().String() == kind {
			return e.update(p)
		}
	}
	return errors.New("provider not found")
}

func (e *EmbeddedEngine) CheckProvider(name string) error {
	if !e.Active() {
		return errors.New("kernel is not active")
	}
	p, ok := tunnel.Providers()[name]
	if !ok || p.VehicleType() == provider.Compatible {
		return errors.New("proxy provider not found")
	}
	p.HealthCheck()
	return nil
}
func (e *EmbeddedEngine) update(p provider.Provider) error {
	err := p.Update()
	if err != nil {
		e.providerErrors.Store(p, err.Error())
	} else {
		e.providerErrors.Delete(p)
	}
	return err
}
