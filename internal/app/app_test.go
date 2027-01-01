package app_test

import (
	"context"
	"dit/internal/app"
	"dit/internal/kernel"
	"dit/internal/kernel/mihomo"
	"dit/internal/model"
	"dit/internal/routing"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
)

func TestRoutingModePersistenceAndDelay(t *testing.T) {
	root := t.TempDir()
	a, err := app.New(root, mihomo.NewEmbeddedEngine(root))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetRoutingMode(routing.ModeRule); err != nil {
		t.Fatal(err)
	}
	if err := a.SetRoutingMode("invalid"); err == nil {
		t.Fatal("accepted invalid routing mode")
	}
	_ = a.Close()

	// Reopen and verify routing_mode persisted in SQLite.
	a, err = app.New(root, mihomo.NewEmbeddedEngine(root))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.RoutingMode() != routing.ModeRule {
		t.Fatalf("expected persisted rule mode, got %s", a.RoutingMode())
	}

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	if _, err := a.Subscriptions.ImportSubscription("local", fmt.Sprintf("ss://YWVzLTEyOC1nY206dGVzdA==@127.0.0.1:%d", port)); err != nil {
		t.Fatal(err)
	}

	cfg, err := a.CompileConfig(1, kernel.StartOptions{})
	if err != nil || !strings.Contains(cfg, "192.168.0.0/16,DIRECT") {
		t.Fatalf("expected rule-mode LAN bypass in compiled config: %v\n%s", err, cfg)
	}

	delay, err := a.Proxies.TestDelay(context.Background(), 1)
	if err != nil || delay < 1 {
		t.Fatalf("unexpected delay result: %d, %v", delay, err)
	}
}

type stubKernel struct {
	kernel.Runtime
	stats            model.TrafficStats
	modeErr, stopErr error
	proxyDelay       int64
	updatedPort      int
	logHandler       func(level, message string)
	rules            []model.Rule
	memory           uint64
	flushedDNS       bool
	updatedProviders bool
}

func (s *stubKernel) Compile(model.Node, routing.Config, kernel.StartOptions) (string, error) {
	return "", nil
}
func (s *stubKernel) CompileAll([]model.Node, routing.Config, kernel.StartOptions) (string, error) {
	return "", nil
}
func (s *stubKernel) InjectRuntime(string, routing.Config, kernel.StartOptions) (string, error) {
	return "", nil
}
func (s *stubKernel) Start(string, kernel.StartOptions) error         { return nil }
func (s *stubKernel) Stop() error                                     { return s.stopErr }
func (s *stubKernel) Active() bool                                    { return true }
func (s *stubKernel) Done() <-chan error                              { return nil }
func (s *stubKernel) Traffic() (model.TrafficStats, error)            { return s.stats, nil }
func (s *stubKernel) Groups() ([]model.ProxyGroup, error)             { return nil, nil }
func (s *stubKernel) TestGroupDelay(string) (map[string]int64, error) { return nil, nil }
func (s *stubKernel) TestProxyDelay(string) (int64, error) {
	if s.proxyDelay > 0 {
		return s.proxyDelay, nil
	}
	return -1, nil
}
func (s *stubKernel) SelectProxy(string, string) error         { return nil }
func (s *stubKernel) UnfixProxy(string) error                  { return nil }
func (s *stubKernel) Connections() ([]model.Connection, error) { return nil, nil }
func (s *stubKernel) CloseConnection(string) error             { return nil }
func (s *stubKernel) CloseAllConnections() error               { return nil }
func (s *stubKernel) SetMode(routing.Mode) error               { return s.modeErr }
func (s *stubKernel) SetTUN(bool) error                        { return nil }
func (s *stubKernel) SetAllowLAN(bool) error                   { return nil }
func (s *stubKernel) SetMixedPort(port int) error {
	s.updatedPort = port
	return nil
}
func (s *stubKernel) SetLogHandler(fn func(level, message string)) {
	s.logHandler = fn
}
func (s *stubKernel) Rules() ([]model.Rule, error) { return s.rules, nil }
func (s *stubKernel) Memory() uint64               { return s.memory }
func (s *stubKernel) FlushDNS() error {
	s.flushedDNS = true
	return nil
}
func (s *stubKernel) UpdateProviders() error {
	s.updatedProviders = true
	return nil
}

func TestAppTrafficDelegation(t *testing.T) {
	a, err := app.New(t.TempDir(), &stubKernel{stats: model.TrafficStats{Upload: 1234, Download: 5678}})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	stats, err := a.Monitor.Traffic()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Upload != 1234 || stats.Download != 5678 {
		t.Fatalf("unexpected traffic stats: %+v", stats)
	}
}

func TestRejectedModeKeepsPreviousSelection(t *testing.T) {
	root := t.TempDir()
	k := &stubKernel{}
	a, err := app.New(root, k)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.SetRoutingMode(routing.ModeRule); err != nil {
		t.Fatal(err)
	}
	k.modeErr = errors.New("rejected")
	if err = a.SetRoutingMode(routing.ModeGlobal); !errors.Is(err, k.modeErr) || a.RoutingMode() != routing.ModeRule {
		t.Fatalf("mode=%s err=%v", a.RoutingMode(), err)
	}
	a.Close()
	reopened, err := app.New(root, k)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if reopened.RoutingMode() != routing.ModeRule {
		t.Fatal("rejected mode persisted")
	}
}

func TestSubscriptionSavedWhenReloadFails(t *testing.T) {
	k := &stubKernel{stopErr: errors.New("cannot stop")}
	a, err := app.New(t.TempDir(), k)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	n, err := a.Subscriptions.ImportSubscription("demo", "ss://YWVzLTEyOC1nY206dGVzdA==@127.0.0.1:24443#local")
	if n != 1 || !errors.Is(err, app.ErrReload) || !errors.Is(err, k.stopErr) {
		t.Fatalf("n=%d err=%v", n, err)
	}
	nodes, err := a.Subscriptions.ListNodes()
	if err != nil || len(nodes) != 1 {
		t.Fatalf("saved nodes missing: %v", err)
	}
	if err = a.Subscriptions.RemoveSubscription("demo"); !errors.Is(err, app.ErrReload) {
		t.Fatalf("removal: %v", err)
	}
}

func TestKernelCapabilities(t *testing.T) {
	k := &stubKernel{stopErr: errors.New("should not reload"), proxyDelay: 42}
	a, err := app.New(t.TempDir(), k)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	// 1. LogSink forwards kernel logs into App.Logs().
	if k.logHandler == nil {
		t.Fatal("expected LogSink handler to be registered")
	}
	k.logHandler("warn", "[mihomo] test warning")
	logs := a.Logs()
	if len(logs) == 0 || logs[len(logs)-1].Message != "[mihomo] test warning" || logs[len(logs)-1].Level != "warn" {
		t.Fatalf("unexpected logs: %+v", logs)
	}

	// 2. PortUpdater hot-reloads mixed port without restarting kernel.
	if err := a.SetMixedPort(2090); err != nil {
		t.Fatalf("SetMixedPort failed: %v", err)
	}
	if k.updatedPort != 2090 || a.MixedPort() != 2090 {
		t.Fatalf("expected port 2090, got kernel=%d app=%d", k.updatedPort, a.MixedPort())
	}

	// 3. TestDelay delegates to kernel.TestProxyDelay when active.
	k.stopErr = nil
	if _, err := a.Subscriptions.ImportSubscription("demo", "ss://YWVzLTEyOC1nY206dGVzdA==@127.0.0.1:24443#node1"); err != nil {
		t.Fatal(err)
	}
	delay, err := a.Proxies.TestDelay(context.Background(), 1)
	if err != nil || delay != 42 {
		t.Fatalf("expected kernel delay 42, got %d (%v)", delay, err)
	}

	// 4. RuntimeInspector: Rules, Memory, FlushDNS, UpdateProviders.
	k.rules = []model.Rule{{Type: "DOMAIN-SUFFIX", Payload: "example.com", Proxy: "PROXY"}}
	k.memory = 64 * 1024 * 1024
	rules, err := a.Monitor.Rules()
	if err != nil || len(rules) != 1 || rules[0].Payload != "example.com" {
		t.Fatalf("unexpected rules: %+v (%v)", rules, err)
	}
	if a.Monitor.Memory() != 64*1024*1024 {
		t.Fatalf("unexpected memory: %d", a.Monitor.Memory())
	}
	if err := a.FlushDNS(); err != nil || !k.flushedDNS {
		t.Fatalf("FlushDNS failed: %v", err)
	}
	if err := a.UpdateProviders(); err != nil || !k.updatedProviders {
		t.Fatalf("UpdateProviders failed: %v", err)
	}
}
func (*stubKernel) Providers() []model.Provider              { return nil }
func (*stubKernel) UpdateProvider(kind, name string) error   { return nil }
func (*stubKernel) CheckProvider(name string) error          { return nil }
func (s *stubKernel) RuntimeOptions() kernel.StartOptions    { return kernel.StartOptions{} }
func (s *stubKernel) Reload(string, map[string]string) error { return s.stopErr }
func (s *stubKernel) Configure(model.Overrides) error        { return nil }

type tunProbe struct {
	stubKernel
	changes []bool
	reject  bool
}

func (k *tunProbe) SetTUN(enabled bool) error {
	if k.reject {
		return errors.New("rejected")
	}
	k.changes = append(k.changes, enabled)
	return nil
}

func TestWarmKernelDefersTUNUntilConnect(t *testing.T) {
	k := &tunProbe{}
	a, err := app.New(t.TempDir(), k)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.SetTUNEnabled(true); err != nil {
		t.Fatal(err)
	}
	if !a.TUNEnabled() || len(k.changes) != 0 {
		t.Fatal("preference touched warm kernel")
	}
	if err := a.ConnectAll(kernel.StartOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := a.Pause(); err != nil {
		t.Fatal(err)
	}
	if len(k.changes) != 2 || !k.changes[0] || k.changes[1] || !a.TUNEnabled() {
		t.Fatalf("unexpected TUN lifecycle: %v", k.changes)
	}
}

func TestTUNChangesWhileConnected(t *testing.T) {
	k := &tunProbe{}
	a, err := app.New(t.TempDir(), k)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.ConnectAll(kernel.StartOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := a.SetTUNEnabled(true); err != nil || !a.TUNEnabled() || len(k.changes) != 1 || !k.changes[0] {
		t.Fatal(k.changes, err)
	}
	k.reject = true
	if err := a.SetTUNEnabled(false); err == nil || !a.TUNEnabled() {
		t.Fatal("failed change persisted")
	}
	k.reject = false
	if err := a.Pause(); err != nil {
		t.Fatal(err)
	}
	if err := a.SetTUNEnabled(false); err != nil || a.TUNEnabled() || len(k.changes) != 2 {
		t.Fatal("standby changed listener", k.changes, err)
	}
}

type switchProbe struct {
	stubKernel
	active bool
	fail   error
	opts   kernel.StartOptions
}

func (p *switchProbe) Active() bool                        { return p.active }
func (p *switchProbe) RuntimeOptions() kernel.StartOptions { return p.opts }
func (p *switchProbe) Start(_ string, opts kernel.StartOptions) error {
	p.active, p.opts = p.fail == nil, opts
	return p.fail
}
func (p *switchProbe) Stop() error { p.active = false; return nil }

func TestReplaceKernelKeepsServicesAndRollsBack(t *testing.T) {
	first, second := &switchProbe{}, &switchProbe{}
	second.memory = 42
	a, err := app.New(t.TempDir(), first)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if _, err := a.Subscriptions.ImportSubscription("demo", "ss://YWVzLTEyOC1nY206dGVzdA==@127.0.0.1:24443#local"); err != nil {
		t.Fatal(err)
	}
	if err := a.ConnectAll(kernel.StartOptions{AllowLAN: true}); err != nil {
		t.Fatal(err)
	}
	subs, traffic := a.Subscriptions, a.Traffic
	if err := a.ReplaceKernel(second); err != nil {
		t.Fatal(err)
	}
	if first.active || !second.active || !second.opts.AllowLAN || a.Monitor.Memory() != 42 || a.Subscriptions != subs || a.Traffic != traffic {
		t.Fatal("kernel switch lost runtime options or service state")
	}
	failure := errors.New("start failed")
	if err := a.ReplaceKernel(&switchProbe{fail: failure}); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if !second.active || a.Monitor.Memory() != 42 || a.State() != model.StateConnected {
		t.Fatal("previous kernel was not restored")
	}
}
