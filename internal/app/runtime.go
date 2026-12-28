package app

import (
	"dit/internal/kernel"
	"dit/internal/model"
	"errors"
	"strings"
)

// RuntimeService coordinates live operations and publishes successful changes.
type RuntimeService struct {
	engine interface {
		kernel.Runtime
		kernel.Providers
		Active() bool
	}
	emit func(model.Event)
}

func (s *RuntimeService) ready() error {
	if !s.engine.Active() {
		return errors.New("kernel is offline")
	}
	return nil
}
func (s *RuntimeService) SetRule(v model.RuleChange) error {
	if err := s.engine.SetRule(v); err != nil {
		return err
	}
	s.emit(model.Event{Type: "rules_changed"})
	return nil
}
func (s *RuntimeService) Health() ([]model.Health, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	return s.engine.Health(), nil
}
func (s *RuntimeService) Resolve(host string) ([]model.Answer, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	return s.engine.Resolve(strings.TrimSpace(host))
}
func (s *RuntimeService) Reverse(ip string) (string, error) {
	if err := s.ready(); err != nil {
		return "", err
	}
	return s.engine.Reverse(strings.TrimSpace(ip))
}
func (s *RuntimeService) ClearDNS() error {
	if err := s.ready(); err != nil {
		return err
	}
	return s.engine.ClearDNS()
}
func (s *RuntimeService) ClearFakeIP() error {
	if err := s.ready(); err != nil {
		return err
	}
	return s.engine.ClearFakeIP()
}
func (s *RuntimeService) UpdateGeo(db model.GeoDatabase) error {
	if err := s.ready(); err != nil {
		return err
	}
	return s.engine.UpdateGeo(db)
}
func (s *RuntimeService) MatchRule(target string) (model.RouteMatch, error) {
	if err := s.ready(); err != nil {
		return model.RouteMatch{}, err
	}
	return s.engine.MatchRule(strings.TrimSpace(target))
}
func (s *RuntimeService) FreeMemory() (uint64, error) {
	if err := s.ready(); err != nil {
		return 0, err
	}
	return s.engine.FreeMemory(), nil
}
func (s *RuntimeService) Providers() ([]model.Provider, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	return s.engine.Providers(), nil
}
func (s *RuntimeService) UpdateProvider(ref model.ProviderRef) error {
	if err := s.engine.UpdateProvider(ref.Kind, ref.Name); err != nil {
		return err
	}
	s.emit(model.Event{Type: "providers_changed"})
	return nil
}
func (s *RuntimeService) CheckProvider(name string) error {
	if err := s.engine.CheckProvider(name); err != nil {
		return err
	}
	s.emit(model.Event{Type: "providers_changed"})
	return nil
}
func (s *RuntimeService) UpdateProviders() error {
	if err := s.engine.UpdateProviders(); err != nil {
		return err
	}
	s.emit(model.Event{Type: "providers_changed"})
	return nil
}
