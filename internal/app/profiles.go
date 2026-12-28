package app

import (
	"dit/internal/kernel"
	"dit/internal/model"
	"encoding/hex"
	"errors"
)

const activeProfileKey = "active_profile"

// The empty profile preserves the historic automatic configuration: first
// Clash YAML by subscription ID, or all standalone nodes when there is no YAML.
func (a *App) ActiveProfile() (string, error) {
	id, _, err := a.store.GetSetting(activeProfileKey)
	return id, err
}

func (a *App) SelectProfile(id string) error {
	a.Subscriptions.profileMu.Lock()
	defer a.Subscriptions.profileMu.Unlock()
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	if a.closed {
		return errors.New("app closed")
	}
	old, err := a.ActiveProfile()
	if err != nil || old == id {
		return err
	}
	opts := kernel.StartOptions{AllowLAN: a.AllowLAN()}
	if a.Active() {
		opts = a.kernel.RuntimeOptions()
	}
	cfg, selections, err := a.profileConfig(id, opts)
	if err != nil {
		return err
	}
	active := a.Active()
	if active {
		if cfg == "" {
			return errors.New("profile has no nodes")
		}
		if err := a.kernel.Reload(cfg, selections); err != nil {
			return err
		}
	}
	if err := a.store.SetSetting(activeProfileKey, id); err != nil {
		if active {
			// Reload only the last committed profile; failed persistence must not
			// leave the running kernel and the stored selection out of sync.
			return errors.Join(err, a.applyCore(opts, true))
		}
		return err
	}
	return nil
}

func selectionPrefix(profile string) string {
	if profile == "" {
		return "group:"
	}
	return "profile-group:" + hex.EncodeToString([]byte(profile)) + ":"
}

func profileNodeKey(profile string) string {
	if profile == "" {
		return "selected_node"
	}
	return "profile-node:" + hex.EncodeToString([]byte(profile))
}

func (a *App) profileConfig(id string, opts kernel.StartOptions) (string, map[string]string, error) {
	nodes, err := a.store.ListAllNodes()
	if err != nil {
		return "", nil, err
	}
	var raw string
	if id != "" {
		if !model.ValidID(id) {
			return "", nil, errors.New("invalid profile")
		}
		filtered := make([]model.Node, 0)
		for _, node := range nodes {
			if node.Subscription == id {
				filtered = append(filtered, node)
			}
		}
		nodes = filtered
		raw, _, err = a.store.GetSetting("clash_yaml:" + id)
		if err != nil {
			return "", nil, err
		}
		if len(nodes) == 0 && raw == "" {
			return "", nil, errors.New("unknown or empty profile")
		}
	} else {
		raw = a.Subscriptions.activeClashYAML()
	}
	if len(nodes) == 0 && raw == "" {
		return "", nil, nil
	}
	if opts.MixedPort == 0 {
		opts.MixedPort = a.MixedPort()
	}
	a.mu.Lock()
	route := a.routing
	a.mu.Unlock()
	opts.IsolatedProfile = id != ""
	var cfg string
	if raw != "" {
		cfg, err = a.kernel.InjectRuntime(raw, route, opts)
	} else {
		cfg, err = a.kernel.CompileAll(nodes, route, opts)
	}
	if err != nil {
		return "", nil, err
	}
	saved, err := a.store.ListSettingsByPrefix(selectionPrefix(id))
	return cfg, saved, err
}
