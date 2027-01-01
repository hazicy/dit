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
	store  *storage.Store
	kernel interface {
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
	if group == "" || name == "" {
		return errors.New("invalid proxy selection")
	}
	if err := a.store.SetSelection(group, name); err != nil {
		return err
	}
	if a.kernel.Active() {
		return a.kernel.SelectProxy(group, name)
	}
	return nil
}

func (a *ProxyService) SelectProxy(name string) error {
	return a.SelectGroupProxy("PROXY", name)
}

func (a *ProxyService) UnfixGroupProxy(group string) error {
	if group == "" {
		return nil
	}
	if err := a.store.SetSelection(group, ""); err != nil {
		return err
	}
	if !a.kernel.Active() {
		return nil
	}
	return a.kernel.UnfixProxy(group)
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
	raw, ok, err := a.store.GetSetting("selected_node")
	if err != nil || !ok {
		return 0
	}
	id, _ := strconv.ParseInt(raw, 10, 64)
	return id
}

func (a *ProxyService) SetSelectedNode(nodeID int64) error {
	return a.store.SetSetting("selected_node", strconv.FormatInt(nodeID, 10))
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
