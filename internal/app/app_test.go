package app_test

import (
	"context"
	"dit/internal/app"
	"dit/internal/kernel"
	"dit/internal/kernel/mihomo"
	"dit/internal/model"
	"dit/internal/routing"
	"fmt"
	"net"
	"strings"
	"testing"
)

func TestRoutingModePersistenceAndDelay(t *testing.T) {
	root := t.TempDir()
	a, err := app.New(root, mihomo.NewProcessEngine("mihomo", root))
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
	a, err = app.New(root, mihomo.NewProcessEngine("mihomo", root))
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
	if _, err := a.ImportSubscription("local", fmt.Sprintf("ss://YWVzLTEyOC1nY206dGVzdA==@127.0.0.1:%d", port)); err != nil {
		t.Fatal(err)
	}

	cfg, err := a.CompileConfig(1, kernel.StartOptions{})
	if err != nil || !strings.Contains(cfg, "192.168.0.0/16,DIRECT") {
		t.Fatalf("expected rule-mode LAN bypass in compiled config: %v\n%s", err, cfg)
	}

	delay, err := a.TestDelay(context.Background(), 1)
	if err != nil || delay < 1 {
		t.Fatalf("unexpected delay result: %d, %v", delay, err)
	}
}

type stubKernel struct {
	stats model.TrafficStats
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
func (s *stubKernel) Start(string, kernel.StartOptions) error { return nil }
func (s *stubKernel) Stop() error                             { return nil }
func (s *stubKernel) Active() bool                            { return true }
func (s *stubKernel) Done() <-chan error                      { return nil }
func (s *stubKernel) Traffic() (model.TrafficStats, error)    { return s.stats, nil }
func (s *stubKernel) Groups() ([]model.ProxyGroup, error)             { return nil, nil }
func (s *stubKernel) TestGroupDelay(string) (map[string]int64, error) { return nil, nil }
func (s *stubKernel) TestProxyDelay(string) (int64, error)            { return -1, nil }
func (s *stubKernel) SelectProxy(string, string) error                { return nil }
func (s *stubKernel) SetMode(routing.Mode) error       { return nil }
func (s *stubKernel) SetTUN(bool) error                { return nil }

func TestAppTrafficDelegation(t *testing.T) {
	a, err := app.New(t.TempDir(), &stubKernel{stats: model.TrafficStats{Upload: 1234, Download: 5678}})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	stats, err := a.Traffic()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Upload != 1234 || stats.Download != 5678 {
		t.Fatalf("unexpected traffic stats: %+v", stats)
	}
}
