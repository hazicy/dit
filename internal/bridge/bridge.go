// Package bridge defines the typed foreign-function boundary. Only this layer
// knows wire identifiers. Run go generate ./internal/bridge after schema changes.
package bridge

//go:generate go run ../../cmd/genbindings

import (
	"bytes"
	"context"
	"dit/internal/app"
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
	"dit/internal/subscription"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"time"
)

type Method struct {
	Name          string
	Input, Output reflect.Type
	invoke        func(*app.App, json.RawMessage) (any, error)
}

type empty struct{}

func method[I, O any](name string, f func(*app.App, I) (O, error)) Method {
	return Method{name, reflect.TypeFor[I](), reflect.TypeFor[O](), func(a *app.App, raw json.RawMessage) (any, error) {
		var in I
		if _, ok := any(in).(empty); ok {
			if len(raw) != 0 && string(raw) != "null" {
				return nil, errors.New("unexpected argument")
			}
		} else {
			if len(raw) == 0 || string(raw) == "null" {
				return nil, errors.New("missing argument")
			}
			if err := decode(raw, &in); err != nil {
				return nil, err
			}
		}
		out, err := f(a, in)
		if err != nil {
			return nil, err
		}
		v := reflect.ValueOf(out)
		if v.Kind() == reflect.Slice && v.IsNil() {
			return reflect.MakeSlice(v.Type(), 0, 0).Interface(), nil
		}
		if v.Kind() == reflect.Map && v.IsNil() {
			return reflect.MakeMap(v.Type()).Interface(), nil
		}
		return out, nil
	}}
}
func read[O any](name string, f func(*app.App) (O, error)) Method {
	return method(name, func(a *app.App, _ empty) (O, error) { return f(a) })
}
func done(err error) (bool, error) { return err == nil, err }

type Feed struct{ ID, Source string }
type GroupProxy struct {
	Group, Name string
	Revision    uint64 `json:"revision"`
}
type ProfileGroup struct {
	Group    string
	Revision uint64
}
type ProfileNode struct {
	Node     int64
	Revision uint64
}
type Setting struct{ Key, Value string }
type LogEntry struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

var Methods = []Method{
	read("Profiles", func(a *app.App) (model.ProfileState, error) { return a.Profiles.State() }),
	method("SelectProfile", func(a *app.App, id string) (bool, error) { return done(a.SelectProfile(id)) }),
	read("Inspect", func(a *app.App) (model.Runtime, error) { return a.Settings.Inspect() }),
	method("Apply", (*app.App).ApplySettings),
	read("Health", func(a *app.App) ([]model.Health, error) { return a.Runtime.Health() }),
	read("Providers", func(a *app.App) ([]model.Provider, error) { return a.Runtime.Providers() }),
	method("UpdateProvider", func(a *app.App, p model.ProviderRef) (bool, error) { return done(a.Runtime.UpdateProvider(p)) }),
	method("CheckProvider", func(a *app.App, name string) (bool, error) { return done(a.Runtime.CheckProvider(name)) }),
	method("Resolve", func(a *app.App, host string) ([]model.Answer, error) { return a.Runtime.Resolve(host) }),
	method("Reverse", func(a *app.App, ip string) (string, error) { return a.Runtime.Reverse(ip) }),
	read("ClearDNS", func(a *app.App) (bool, error) { return done(a.Runtime.ClearDNS()) }),
	read("ClearFakeIP", func(a *app.App) (bool, error) { return done(a.Runtime.ClearFakeIP()) }),
	read("UpdateGeoIP", func(a *app.App) (bool, error) { return done(a.Runtime.UpdateGeo(model.GeoIP)) }),
	read("UpdateGeoSite", func(a *app.App) (bool, error) { return done(a.Runtime.UpdateGeo(model.GeoSite)) }),
	method("MatchRule", func(a *app.App, target string) (model.RouteMatch, error) { return a.Runtime.MatchRule(target) }),
	read("FreeMemory", func(a *app.App) (uint64, error) { return a.Runtime.FreeMemory() }),
	read("Rules", func(a *app.App) ([]model.Rule, error) { return a.Monitor.Rules() }),
	method("SetRule", func(a *app.App, c model.RuleChange) (bool, error) { return done(a.Runtime.SetRule(c)) }),
	read("Sample", func(a *app.App) (model.TrafficStats, error) { return a.Traffic.NextTraffic() }),
	read("Live", func(a *app.App) (model.LiveTraffic, error) { return a.Traffic.Live() }),
	method("History", func(a *app.App, period string) ([]model.Usage, error) { return a.Traffic.History(period) }),
	read("Nodes", func(a *app.App) ([]model.NodeSummary, error) { return a.Subscriptions.ListNodes() }),
	method("Subscribe", func(a *app.App, f Feed) (int, error) { return a.Subscriptions.Subscribe(f.ID, f.Source) }),
	method("ImportFeed", func(a *app.App, f Feed) (int, error) { return a.Subscriptions.ImportSubscription(f.ID, f.Source) }),
	method("RefreshFeed", func(a *app.App, id string) (int, error) { return a.Subscriptions.RefreshSubscription(id) }),
	method("RemoveFeed", func(a *app.App, id string) (bool, error) { return done(a.Subscriptions.RemoveSubscription(id)) }),
	read("Details", func(a *app.App) (map[string]subscription.Detail, error) { return a.Subscriptions.SubscriptionDetails() }),
	read("Active", func(a *app.App) (bool, error) { return a.Active(), nil }),
	read("StartCore", func(a *app.App) (bool, error) { return done(a.StartCore(kernel.StartOptions{})) }),
	read("Pause", func(a *app.App) (bool, error) { return done(a.Pause()) }),
	read("Disconnect", func(a *app.App) (bool, error) { return done(a.Disconnect()) }),
	method("ConnectNode", func(a *app.App, node int64) (bool, error) { return done(a.Connect(node, kernel.StartOptions{})) }),
	read("ConnectAll", func(a *app.App) (bool, error) { return done(a.ConnectAll(kernel.StartOptions{})) }),
	read("Groups", func(a *app.App) ([]model.ProxyGroup, error) { return a.Proxies.Groups() }),
	method("SelectGroupProxy", func(a *app.App, gp GroupProxy) (bool, error) {
		return done(a.Proxies.SelectGroupProxyScoped(gp.Group, gp.Name, &gp.Revision))
	}),
	method("UnfixGroupProxy", func(a *app.App, v ProfileGroup) (bool, error) {
		return done(a.Proxies.UnfixGroupProxyScoped(v.Group, &v.Revision))
	}),
	read("TestAllDelays", func(a *app.App) (map[string]int64, error) { return a.Proxies.TestAllDelays(context.Background()) }),
	method("TestProxyDelay", func(a *app.App, name string) (int64, error) { return a.Proxies.TestProxyDelay(name) }),
	method("TestGroupDelay", func(a *app.App, group string) (map[string]int64, error) { return a.Proxies.TestGroupDelay(group) }),
	method("TestDelay", func(a *app.App, node int64) (int64, error) { return a.Proxies.TestDelay(context.Background(), node) }),
	read("SelectedNode", func(a *app.App) (int64, error) { return a.Proxies.SelectedNode(), nil }),
	method("SetSelectedNode", func(a *app.App, v ProfileNode) (bool, error) {
		return done(a.Proxies.SetSelectedNodeScoped(v.Node, &v.Revision))
	}),
	read("Connections", func(a *app.App) ([]model.Connection, error) { return a.Monitor.Connections() }),
	method("CloseConnection", func(a *app.App, id string) (bool, error) { return done(a.Monitor.CloseConnection(id)) }),
	read("CloseAllConnections", func(a *app.App) (bool, error) { return done(a.Monitor.CloseAllConnections()) }),
	read("Logs", func(a *app.App) ([]LogEntry, error) {
		entries := a.Logs()
		out := make([]LogEntry, len(entries))
		for i, e := range entries {
			out[i] = LogEntry{Time: e.Time.Format(time.RFC3339Nano), Level: string(e.Level), Message: e.Message}
		}
		return out, nil
	}),
	read("Memory", func(a *app.App) (uint64, error) { return a.Monitor.Memory(), nil }),
	read("Traffic", func(a *app.App) (model.TrafficStats, error) { return a.Monitor.Traffic() }),
	read("RoutingMode", func(a *app.App) (string, error) { return string(a.RoutingMode()), nil }),
	method("SetRoutingMode", func(a *app.App, mode string) (bool, error) { return done(a.SetRoutingMode(routing.Mode(mode))) }),
	read("FlushDNS", func(a *app.App) (bool, error) { return done(a.FlushDNS()) }),
	read("UpdateProviders", func(a *app.App) (bool, error) { return done(a.UpdateProviders()) }),
	read("AutoUpdateHours", func(a *app.App) (int, error) { return a.Subscriptions.AutoUpdateHours(), nil }),
	method("SetAutoUpdateHours", func(a *app.App, hours int) (bool, error) { return done(a.Subscriptions.SetAutoUpdateHours(hours)) }),
	read("MixedPort", func(a *app.App) (int, error) { return a.MixedPort(), nil }),
	method("SetMixedPort", func(a *app.App, port int) (bool, error) { return done(a.SetMixedPort(port)) }),
	read("AllowLAN", func(a *app.App) (bool, error) { return a.AllowLAN(), nil }),
	method("SetAllowLAN", func(a *app.App, enabled bool) (bool, error) { return done(a.SetAllowLAN(enabled)) }),
	read("TUNEnabled", func(a *app.App) (bool, error) { return a.TUNEnabled(), nil }),
	method("SetTUNEnabled", func(a *app.App, enabled bool) (bool, error) { return done(a.SetTUNEnabled(enabled)) }),
	method("GetSetting", func(a *app.App, key string) (string, error) {
		val, _ := a.Settings.Pref(key)
		return val, nil
	}),
	method("SetSetting", func(a *app.App, s Setting) (bool, error) { return done(a.Settings.SetPref(s.Key, s.Value)) }),
}
var handlers = func() map[string]Method {
	h := make(map[string]Method)
	for _, m := range Methods {
		if _, ok := h[m.Name]; ok {
			panic("duplicate method name: " + m.Name)
		}
		h[m.Name] = m
	}
	return h
}()

func decode(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return errors.New("invalid trailing data")
	}
	return nil
}
func Call(a *app.App, raw string) string {
	var req struct {
		Method string
		Params json.RawMessage
	}
	var data any
	err := decode([]byte(raw), &req)
	if err == nil {
		m, ok := handlers[req.Method]
		switch {
		case !ok:
			err = fmt.Errorf("unknown method %q", req.Method)
		case a == nil:
			err = errors.New("not initialized")
		default:
			data, err = m.invoke(a, req.Params)
		}
	}
	reply := struct {
		Data  any    `json:"data,omitempty"`
		Error string `json:"error,omitempty"`
		Saved bool   `json:"saved,omitempty"`
	}{Data: data}
	if err != nil {
		reply.Error = err.Error()
		reply.Saved = errors.Is(err, app.ErrReload)
	}
	b, err := json.Marshal(reply)
	if err != nil {
		return `{"error":"response encoding failed"}`
	}
	return string(b)
}
