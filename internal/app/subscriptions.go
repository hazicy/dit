package app

import (
	"context"
	"dit/internal/diagnostics"
	"dit/internal/model"
	"dit/internal/storage"
	"dit/internal/subscription"
	"errors"
	"fmt"
	"slices"
	"sync"
)

type SubscriptionService struct {
	store *storage.Store
	prefs interface {
		Pref(string) (string, bool)
		SetPref(string, string) error
	}
	reload         func() error
	logger         *diagnostics.Logger
	profileMu      sync.Mutex
	autoUpdateMu   sync.Mutex
	autoUpdateStop context.CancelFunc
	workers        sync.WaitGroup
	stopped        bool
}

func (a *SubscriptionService) activeClashYAML() string {
	yamls, err := a.store.ListSettingsByPrefix("clash_yaml:")
	if err != nil || len(yamls) == 0 {
		return ""
	}
	keys := make([]string, 0, len(yamls))
	for id, body := range yamls {
		if body != "" {
			keys = append(keys, id)
		}
	}
	if len(keys) > 0 {
		return yamls[slices.Min(keys)]
	}
	return ""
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
	a.profileMu.Lock()
	defer a.profileMu.Unlock()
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
	active, _, err := a.store.GetSetting(activeProfileKey)
	if err != nil {
		return count, err
	}
	if active != "" && active != id {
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
		result[id] = subscription.ParseDetail(row.Source, row.Info)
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
	a.profileMu.Lock()
	defer a.profileMu.Unlock()
	active, _, err := a.store.GetSetting(activeProfileKey)
	if err != nil {
		return err
	}
	if active != "" && active == id {
		return errors.New("switch to another profile before deleting the active profile")
	}
	if err := a.store.RemoveSubscription(id); err != nil {
		return err
	}
	if active != "" {
		return nil
	}
	return a.applySubscriptionChange()
}
