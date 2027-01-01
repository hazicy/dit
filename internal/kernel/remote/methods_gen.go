// Code generated from kernel.Kernel. DO NOT EDIT.
package remote

import (
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
)

// JSON-RPC treats a bare null result as an error. Preserve nil slices and maps.
type Result[T any] struct{ Value T }
type CheckProviderArgs struct{ Arg0 string }

func (c *Client) CheckProvider(arg0 string) error {
	return c.call("CheckProvider", CheckProviderArgs{arg0}, &struct{}{})
}
func (s *endpoint) CheckProvider(in CheckProviderArgs, out *struct{}) error {
	return s.engine.CheckProvider(in.Arg0)
}
func (c *Client) ClearDNS() error {
	return c.call("ClearDNS", struct{}{}, &struct{}{})
}
func (s *endpoint) ClearDNS(in struct{}, out *struct{}) error {
	return s.engine.ClearDNS()
}
func (c *Client) ClearFakeIP() error {
	return c.call("ClearFakeIP", struct{}{}, &struct{}{})
}
func (s *endpoint) ClearFakeIP(in struct{}, out *struct{}) error {
	return s.engine.ClearFakeIP()
}
func (c *Client) CloseAllConnections() error {
	return c.call("CloseAllConnections", struct{}{}, &struct{}{})
}
func (s *endpoint) CloseAllConnections(in struct{}, out *struct{}) error {
	return s.engine.CloseAllConnections()
}

type CloseConnectionArgs struct{ Arg0 string }

func (c *Client) CloseConnection(arg0 string) error {
	return c.call("CloseConnection", CloseConnectionArgs{arg0}, &struct{}{})
}
func (s *endpoint) CloseConnection(in CloseConnectionArgs, out *struct{}) error {
	return s.engine.CloseConnection(in.Arg0)
}
func (c *Client) Connections() ([]model.Connection, error) {
	var out Result[[]model.Connection]
	err := c.call("Connections", struct{}{}, &out)
	return out.Value, err
}
func (s *endpoint) Connections(in struct{}, out *Result[[]model.Connection]) error {
	var err error
	out.Value, err = s.engine.Connections()
	return err
}
func (c *Client) FlushDNS() error {
	return c.call("FlushDNS", struct{}{}, &struct{}{})
}
func (s *endpoint) FlushDNS(in struct{}, out *struct{}) error {
	return s.engine.FlushDNS()
}
func (c *Client) FreeMemory() uint64 {
	var out Result[uint64]
	_ = c.call("FreeMemory", struct{}{}, &out)
	return out.Value
}
func (s *endpoint) FreeMemory(in struct{}, out *Result[uint64]) error {
	out.Value = s.engine.FreeMemory()
	return nil
}
func (c *Client) Groups() ([]model.ProxyGroup, error) {
	var out Result[[]model.ProxyGroup]
	err := c.call("Groups", struct{}{}, &out)
	return out.Value, err
}
func (s *endpoint) Groups(in struct{}, out *Result[[]model.ProxyGroup]) error {
	var err error
	out.Value, err = s.engine.Groups()
	return err
}
func (c *Client) Health() []model.Health {
	var out Result[[]model.Health]
	_ = c.call("Health", struct{}{}, &out)
	return out.Value
}
func (s *endpoint) Health(in struct{}, out *Result[[]model.Health]) error {
	out.Value = s.engine.Health()
	return nil
}
func (c *Client) Inspect() (model.Runtime, error) {
	var out Result[model.Runtime]
	err := c.call("Inspect", struct{}{}, &out)
	return out.Value, err
}
func (s *endpoint) Inspect(in struct{}, out *Result[model.Runtime]) error {
	var err error
	out.Value, err = s.engine.Inspect()
	return err
}

type MatchRuleArgs struct{ Arg0 string }

func (c *Client) MatchRule(arg0 string) (model.RouteMatch, error) {
	var out Result[model.RouteMatch]
	err := c.call("MatchRule", MatchRuleArgs{arg0}, &out)
	return out.Value, err
}
func (s *endpoint) MatchRule(in MatchRuleArgs, out *Result[model.RouteMatch]) error {
	var err error
	out.Value, err = s.engine.MatchRule(in.Arg0)
	return err
}
func (c *Client) Memory() uint64 {
	var out Result[uint64]
	_ = c.call("Memory", struct{}{}, &out)
	return out.Value
}
func (s *endpoint) Memory(in struct{}, out *Result[uint64]) error {
	out.Value = s.engine.Memory()
	return nil
}
func (c *Client) Providers() []model.Provider {
	var out Result[[]model.Provider]
	_ = c.call("Providers", struct{}{}, &out)
	return out.Value
}
func (s *endpoint) Providers(in struct{}, out *Result[[]model.Provider]) error {
	out.Value = s.engine.Providers()
	return nil
}

type ResolveArgs struct{ Arg0 string }

func (c *Client) Resolve(arg0 string) ([]model.Answer, error) {
	var out Result[[]model.Answer]
	err := c.call("Resolve", ResolveArgs{arg0}, &out)
	return out.Value, err
}
func (s *endpoint) Resolve(in ResolveArgs, out *Result[[]model.Answer]) error {
	var err error
	out.Value, err = s.engine.Resolve(in.Arg0)
	return err
}

type ReverseArgs struct{ Arg0 string }

func (c *Client) Reverse(arg0 string) (string, error) {
	var out Result[string]
	err := c.call("Reverse", ReverseArgs{arg0}, &out)
	return out.Value, err
}
func (s *endpoint) Reverse(in ReverseArgs, out *Result[string]) error {
	var err error
	out.Value, err = s.engine.Reverse(in.Arg0)
	return err
}
func (c *Client) Rules() ([]model.Rule, error) {
	var out Result[[]model.Rule]
	err := c.call("Rules", struct{}{}, &out)
	return out.Value, err
}
func (s *endpoint) Rules(in struct{}, out *Result[[]model.Rule]) error {
	var err error
	out.Value, err = s.engine.Rules()
	return err
}
func (c *Client) RuntimeOptions() kernel.StartOptions {
	var out Result[kernel.StartOptions]
	_ = c.call("RuntimeOptions", struct{}{}, &out)
	return out.Value
}
func (s *endpoint) RuntimeOptions(in struct{}, out *Result[kernel.StartOptions]) error {
	out.Value = s.engine.RuntimeOptions()
	return nil
}

type SelectProxyArgs struct {
	Arg0 string
	Arg1 string
}

func (c *Client) SelectProxy(arg0 string, arg1 string) error {
	return c.call("SelectProxy", SelectProxyArgs{arg0, arg1}, &struct{}{})
}
func (s *endpoint) SelectProxy(in SelectProxyArgs, out *struct{}) error {
	return s.engine.SelectProxy(in.Arg0, in.Arg1)
}

type SetAllowLANArgs struct{ Arg0 bool }

func (c *Client) SetAllowLAN(arg0 bool) error {
	return c.call("SetAllowLAN", SetAllowLANArgs{arg0}, &struct{}{})
}
func (s *endpoint) SetAllowLAN(in SetAllowLANArgs, out *struct{}) error {
	return s.engine.SetAllowLAN(in.Arg0)
}

type SetModeArgs struct{ Arg0 routing.Mode }

func (c *Client) SetMode(arg0 routing.Mode) error {
	return c.call("SetMode", SetModeArgs{arg0}, &struct{}{})
}
func (s *endpoint) SetMode(in SetModeArgs, out *struct{}) error {
	return s.engine.SetMode(in.Arg0)
}

type SetRuleArgs struct{ Arg0 model.RuleChange }

func (c *Client) SetRule(arg0 model.RuleChange) error {
	return c.call("SetRule", SetRuleArgs{arg0}, &struct{}{})
}
func (s *endpoint) SetRule(in SetRuleArgs, out *struct{}) error {
	return s.engine.SetRule(in.Arg0)
}

type SetTUNArgs struct{ Arg0 bool }

func (c *Client) SetTUN(arg0 bool) error {
	return c.call("SetTUN", SetTUNArgs{arg0}, &struct{}{})
}
func (s *endpoint) SetTUN(in SetTUNArgs, out *struct{}) error {
	return s.engine.SetTUN(in.Arg0)
}

type TestGroupDelayArgs struct{ Arg0 string }

func (c *Client) TestGroupDelay(arg0 string) (map[string]int64, error) {
	var out Result[map[string]int64]
	err := c.call("TestGroupDelay", TestGroupDelayArgs{arg0}, &out)
	return out.Value, err
}
func (s *endpoint) TestGroupDelay(in TestGroupDelayArgs, out *Result[map[string]int64]) error {
	var err error
	out.Value, err = s.engine.TestGroupDelay(in.Arg0)
	return err
}

type TestProxyDelayArgs struct{ Arg0 string }

func (c *Client) TestProxyDelay(arg0 string) (int64, error) {
	var out Result[int64]
	err := c.call("TestProxyDelay", TestProxyDelayArgs{arg0}, &out)
	return out.Value, err
}
func (s *endpoint) TestProxyDelay(in TestProxyDelayArgs, out *Result[int64]) error {
	var err error
	out.Value, err = s.engine.TestProxyDelay(in.Arg0)
	return err
}

type UnfixProxyArgs struct{ Arg0 string }

func (c *Client) UnfixProxy(arg0 string) error {
	return c.call("UnfixProxy", UnfixProxyArgs{arg0}, &struct{}{})
}
func (s *endpoint) UnfixProxy(in UnfixProxyArgs, out *struct{}) error {
	return s.engine.UnfixProxy(in.Arg0)
}

type UpdateGeoArgs struct{ Arg0 model.GeoDatabase }

func (c *Client) UpdateGeo(arg0 model.GeoDatabase) error {
	return c.call("UpdateGeo", UpdateGeoArgs{arg0}, &struct{}{})
}
func (s *endpoint) UpdateGeo(in UpdateGeoArgs, out *struct{}) error {
	return s.engine.UpdateGeo(in.Arg0)
}

type UpdateProviderArgs struct {
	Arg0 string
	Arg1 string
}

func (c *Client) UpdateProvider(arg0 string, arg1 string) error {
	return c.call("UpdateProvider", UpdateProviderArgs{arg0, arg1}, &struct{}{})
}
func (s *endpoint) UpdateProvider(in UpdateProviderArgs, out *struct{}) error {
	return s.engine.UpdateProvider(in.Arg0, in.Arg1)
}
func (c *Client) UpdateProviders() error {
	return c.call("UpdateProviders", struct{}{}, &struct{}{})
}
func (s *endpoint) UpdateProviders(in struct{}, out *struct{}) error {
	return s.engine.UpdateProviders()
}
