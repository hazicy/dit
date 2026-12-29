package app

import (
	"context"
	"dit/internal/diagnostics"
	"dit/internal/model"
	"dit/internal/storage"
	"dit/internal/subscription"
	"errors"
	"fmt"
	"sync"
)

type SubscriptionService struct {
	store *storage.Store
	prefs interface {
		Pref(string) (string, bool)
		SetPref(string, string) error
	}
	reload          func() error
	logger          *diagnostics.Logger
	configurationMu *sync.Mutex
	autoUpdateMu    sync.Mutex
	autoUpdateStop  context.CancelFunc
	workers         sync.WaitGroup
	stopped         bool
}

func (a *SubscriptionService) ListNodes() ([]model.NodeSummary, error) {
	return a.store.ListNodes()
}

func (a *SubscriptionService) Subscribe(id, url string) (int, error) {
	return a.subscribe(context.Background(), id, url)
}
func (a *SubscriptionService) subscribe(ctx context.Context, id, url string) (int, error) {
	if !model.ValidID(id) {
		return 0, errors.New("invalid subscription id")
	}
	body, info, err := subscription.DownloadContext(ctx, url)
	if err != nil {
		return 0, err
	}
	return a.saveSubscription(id, url, body, info)
}

func (a *SubscriptionService) ImportSubscription(id, body string) (int, error) {
	if !model.ValidID(id) {
		return 0, errors.New("invalid subscription id")
	}
	return a.saveSubscription(id, "", body, "")
}

func (a *SubscriptionService) saveSubscription(id, source, body, info string) (int, error) {
	a.configurationMu.Lock()
	defer a.configurationMu.Unlock()
	nodes, err := subscription.Parse(body)
	if err != nil {
		return 0, err
	}
	yaml := ""
	if subscription.IsClashYAML(body) {
		yaml = body
	}
	count, err := a.store.ReplaceWithInfo(id, source, nodes, info, yaml)
	if err != nil {
		return 0, err
	}
	state, err := a.store.ProfileState()
	if err != nil {
		return count, err
	}
	if state.ActiveID != "" && state.ActiveSubscription != id {
		return count, nil
	}
	return count, a.applySubscriptionChange()
}

var ErrReload = errors.New("subscription saved but kernel reload failed")

func (a *SubscriptionService) applySubscriptionChange() error {
	if err := a.reload(); err != nil {
		return fmt.Errorf("%w: %w", ErrReload, err)
	}
	return nil
}

func (a *SubscriptionService) SubscriptionDetails() (map[string]subscription.Detail, error) {
	rows, err := a.store.SubscriptionDetails()
	if err != nil {
		return nil, err
	}
	result := make(map[string]subscription.Detail, len(rows))
	for id, row := range rows {
		d := subscription.ParseDetail(row.Source, row.Info)
		d.UpdateHours = row.UpdateHours
		d.UpdatedAt = row.UpdatedAt
		result[id] = d
	}
	return result, nil
}

func (a *SubscriptionService) RefreshSubscription(id string) (int, error) {
	url, err := a.store.SubscriptionSource(id)
	if err != nil {
		return 0, err
	}
	return a.Subscribe(id, url)
}

func (a *SubscriptionService) RemoveSubscription(id string) error {
	a.configurationMu.Lock()
	defer a.configurationMu.Unlock()
	state, err := a.store.ProfileState()
	if err != nil {
		return err
	}
	if state.ActiveID != "" && state.ActiveSubscription == id {
		return errors.New("switch to another profile before deleting the active profile")
	}
	if err := a.store.RemoveSubscription(id); err != nil {
		return err
	}
	if state.ActiveID != "" {
		return nil
	}
	return a.applySubscriptionChange()
}
