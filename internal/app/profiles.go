package app

import (
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
	"dit/internal/storage"
	"encoding/hex"
	"errors"
	"slices"
)

// ProfileService owns profile identity and prepares an immutable config for
// the runtime. SubscriptionService only owns source content and updates.
type ProfileService struct{ store *storage.Store }

func (s *ProfileService) State() (model.ProfileState, error) { return s.store.ProfileState() }

func (s *ProfileService) prepare(state model.ProfileState, id string, route routing.Config, opts kernel.StartOptions, compiler kernel.Compiler) (string, map[string]string, error) {
	nodes, err := s.store.ListAllNodes()
	if err != nil {
		return "", nil, err
	}
	var raw string
	if id != "" {
		index := slices.IndexFunc(state.Profiles, func(p model.Profile) bool { return p.ID == id })
		if index < 0 {
			return "", nil, errors.New("unknown profile")
		}
		source := state.Profiles[index].Subscription
		nodes = slices.DeleteFunc(nodes, func(n model.Node) bool { return n.Subscription != source })
		raw, _, err = s.store.GetSetting("clash_yaml:" + source)
		if err != nil {
			return "", nil, err
		}
		if len(nodes) == 0 && raw == "" {
			return "", nil, errors.New("profile has no nodes")
		}
	} else {
		// Preserve the legacy automatic configuration for old installations.
		yamls, err := s.store.ListSettingsByPrefix("clash_yaml:")
		if err != nil {
			return "", nil, err
		}
		keys := make([]string, 0, len(yamls))
		for key, body := range yamls {
			if body != "" {
				keys = append(keys, key)
			}
		}
		if len(keys) > 0 {
			raw = yamls[slices.Min(keys)]
		}
	}
	if len(nodes) == 0 && raw == "" {
		return "", nil, nil
	}
	opts.ProfileID = id
	var cfg string
	if raw != "" {
		cfg, err = compiler.InjectRuntime(raw, route, opts)
	} else {
		cfg, err = compiler.CompileAll(nodes, route, opts)
	}
	if err != nil {
		return "", nil, err
	}
	saved, err := s.store.ListSettingsByPrefix(selectionPrefix(id))
	return cfg, saved, err
}

func (a *App) ActiveProfile() (string, error) {
	state, err := a.Profiles.State()
	return state.ActiveID, err
}

// SelectProfile is the one transition boundary. Prepare and validate/apply
// first, publish the profile and new revision only after success. On a failed
// revision compare-and-swap or disk write, restore the committed config.
func (a *App) SelectProfile(id string) error {
	a.configurationMu.Lock()
	defer a.configurationMu.Unlock()
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	if a.closed {
		return errors.New("app closed")
	}
	state, err := a.Profiles.State()
	if err != nil || state.ActiveID == id {
		return err
	}
	opts := kernel.StartOptions{AllowLAN: a.AllowLAN(), MixedPort: a.MixedPort()}
	active := a.Active()
	if active {
		opts = a.kernel.RuntimeOptions()
	}
	cfg, selections, err := a.Profiles.prepare(state, id, a.routeConfig(), opts, a.kernel)
	if err != nil {
		return err
	}
	if active {
		if cfg == "" {
			return errors.New("profile has no nodes")
		}
		if err = a.kernel.Reload(cfg, selections); err != nil {
			return err
		}
	} else if cfg != "" {
		if err = a.kernel.Validate(cfg, opts); err != nil {
			return err
		}
	}
	if err = a.store.CommitProfile(id, state.Revision); err != nil {
		if active {
			return errors.Join(err, a.applyCore(opts, true))
		}
		return err
	}
	return nil
}

func (a *App) routeConfig() routing.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.routing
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
