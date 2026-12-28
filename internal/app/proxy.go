package app

import (
	"context"
	"dit/internal/diagnostics"
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/storage"
	"errors"
	"strconv"
	"sync"
)

type ProxyService struct {
	store     *storage.Store
	sessionMu *sync.Mutex
	kernel    interface {
		kernel.Proxies
		Active() bool
	}
}

func (a *ProxyService) Groups() ([]model.ProxyGroup, error) {
	if !a.kernel.Active() {
		return nil, nil
	}
	return a.kernel.Groups()
}

func (a *ProxyService) SelectGroupProxy(group, name string) error {
	return a.SelectGroupProxyScoped(group, name, nil)
}
func (a *ProxyService) profileScope(revision *uint64) (model.ProfileState, error) {
	state, err := a.store.ProfileState()
	if err == nil && revision != nil && *revision != state.Revision {
		return state, errors.New("profile changed; reload and try again")
	}
	return state, err
}
func (a *ProxyService) SelectGroupProxyScoped(group, name string, revision *uint64) error {
	if group == "" || name == "" {
		return errors.New("invalid proxy selection")
	}
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	state, err := a.profileScope(revision)
	if err != nil {
		return err
	}
	if a.kernel.Active() {
		if err := a.kernel.SelectProxy(group, name); err != nil {
			return err
		}
	}
	return a.store.SetSetting(selectionPrefix(state.ActiveID)+group, name)
}

func (a *ProxyService) SelectProxy(name string) error {
	return a.SelectGroupProxy("PROXY", name)
}

func (a *ProxyService) UnfixGroupProxy(group string) error {
	return a.UnfixGroupProxyScoped(group, nil)
}
func (a *ProxyService) UnfixGroupProxyScoped(group string, revision *uint64) error {
	if group == "" {
		return nil
	}
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	state, err := a.profileScope(revision)
	if err != nil {
		return err
	}
	if a.kernel.Active() {
		if err := a.kernel.UnfixProxy(group); err != nil {
			return err
		}
	}
	return a.store.SetSetting(selectionPrefix(state.ActiveID)+group, "")
}

func (a *ProxyService) TestProxyDelay(name string) (int64, error) {
	if !a.kernel.Active() || name == "" {
		return -1, nil
	}
	return a.kernel.TestProxyDelay(name)
}

func (a *ProxyService) TestGroupDelay(group string) (map[string]int64, error) {
	if !a.kernel.Active() || group == "" {
		return map[string]int64{}, nil
	}
	res, err := a.kernel.TestGroupDelay(group)
	if err != nil {
		return nil, err
	}
	if res == nil {
		return map[string]int64{}, nil
	}
	return res, nil
}

func (a *ProxyService) TestAllDelays(ctx context.Context) (map[string]int64, error) {
	if !a.kernel.Active() {
		return map[string]int64{}, nil
	}
	if res, err := a.kernel.TestGroupDelay("GLOBAL"); err == nil && len(res) > 0 {
		return res, nil
	}
	groups, err := a.kernel.Groups()
	if err != nil {
		return nil, err
	}
	merged := make(map[string]int64)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, g := range groups {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			res, err := a.kernel.TestGroupDelay(name)
			if err != nil {
				return
			}
			mu.Lock()
			for k, v := range res {
				merged[k] = v
			}
			mu.Unlock()
		}(g.Name)
	}
	wg.Wait()
	return merged, nil
}

func (a *ProxyService) SelectedNode() int64 {
	state, err := a.store.ProfileState()
	if err != nil {
		return 0
	}
	raw, ok, err := a.store.GetSetting(profileNodeKey(state.ActiveID))
	if err != nil || !ok {
		return 0
	}
	if state.ActiveID == "" {
		id, _ := strconv.ParseInt(raw, 10, 64)
		return id
	}
	// Subscription refresh replaces database row IDs; the profile's node name
	// stays valid when the provider republishes the same node.
	nodes, err := a.store.ListNodes()
	if err != nil {
		return 0
	}
	for _, n := range nodes {
		if n.Subscription == state.ActiveSubscription && n.Name == raw {
			return n.Id
		}
	}
	return 0
}

func (a *ProxyService) SetSelectedNode(nodeID int64) error {
	return a.SetSelectedNodeScoped(nodeID, nil)
}
func (a *ProxyService) SetSelectedNodeScoped(nodeID int64, revision *uint64) error {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	state, err := a.profileScope(revision)
	if err != nil {
		return err
	}
	if state.ActiveID == "" {
		return a.store.SetSetting(profileNodeKey(state.ActiveID), strconv.FormatInt(nodeID, 10))
	}
	if nodeID == 0 {
		return a.store.DeleteSetting(profileNodeKey(state.ActiveID))
	}
	n, err := a.store.GetNode(nodeID)
	if err != nil {
		return err
	}
	if n.Subscription != state.ActiveSubscription {
		return errors.New("node is outside the active profile")
	}
	return a.store.SetSetting(profileNodeKey(state.ActiveID), n.Name)
}

func (a *ProxyService) TestDelay(ctx context.Context, nodeID int64) (int64, error) {
	node, err := a.store.GetNode(nodeID)
	if err != nil {
		return 0, err
	}
	if a.kernel.Active() {
		if delay, err := a.kernel.TestProxyDelay(node.Name); err == nil && delay > 0 {
			return delay, nil
		}
	}
	return diagnostics.TCPDelay(ctx, node.Server, node.Port)
}
func (s *ProxyService) restoreSelections(saved map[string]string) {
	for group, name := range saved {
		if name != "" {
			_ = s.kernel.SelectProxy(group, name)
		}
	}
}
