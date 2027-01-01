package remote

import (
	"context"
	"dit/internal/kernel"
	"dit/internal/kernel/mihomo"
	"dit/internal/model"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

type probe struct {
	kernel.Kernel
	mu            sync.Mutex
	raw           string
	starts, stops int
	opts          kernel.StartOptions
	log           func(string, string)
	blocked       chan struct{}
	release       chan struct{}
}

func (p *probe) SetLogHandler(log func(string, string)) { p.log = log }
func (p *probe) Configure(model.Overrides) error        { return nil }
func (p *probe) Start(raw string, opts kernel.StartOptions) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.raw = raw
	p.starts++
	p.opts = opts
	p.log("info", "ready")
	return nil
}
func (p *probe) Stop() error { p.mu.Lock(); defer p.mu.Unlock(); p.stops++; return nil }
func (p *probe) SetTUN(on bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.opts.DesktopTUN = on
	return nil
}
func (p *probe) RuntimeOptions() kernel.StartOptions      { p.mu.Lock(); defer p.mu.Unlock(); return p.opts }
func (p *probe) Traffic() (model.TrafficStats, error)     { return model.TrafficStats{Upload: 12}, nil }
func (p *probe) TestProxyDelay(string) (int64, error)     { close(p.blocked); <-p.release; return 42, nil }
func (p *probe) SelectProxy(string, string) error         { return errors.New("bad selection") }
func (p *probe) Connections() ([]model.Connection, error) { return nil, nil }

func TestSession(t *testing.T) {
	p := &probe{Kernel: mihomo.NewEmbeddedEngine(t.TempDir()), blocked: make(chan struct{}), release: make(chan struct{})}
	ui, service := net.Pipe()
	finished := make(chan error, 1)
	go func() { finished <- Serve(service, p) }()
	c := New(p, func(context.Context) (net.Conn, error) { return ui, nil })
	var msg string
	c.SetLogHandler(func(_, v string) { msg = v })
	defer c.Stop()
	opts := kernel.StartOptions{MixedPort: 2080}
	if err := c.Start("mode: rule\nexternal-controller: 0.0.0.0:8888\ntun: {enable: true}\n", opts); err != nil {
		t.Fatal(err)
	}
	slow := make(chan int64, 1)
	go func() { v, _ := c.TestProxyDelay("test"); slow <- v }()
	select {
	case <-p.blocked:
	case <-time.After(3 * time.Second):
		t.Fatal("delay did not run")
	}
	if err := c.SetTUN(true); err != nil {
		t.Fatal(err)
	}
	if !c.RuntimeOptions().DesktopTUN {
		t.Fatal("missing TUN")
	}
	if err := c.SetTUN(false); err != nil {
		t.Fatal(err)
	}
	close(p.release)
	if <-slow != 42 {
		t.Fatal("out of order responses")
	}
	if err := c.SelectProxy("a", "b"); err == nil || !c.Active() {
		t.Fatal("application error disconnected session")
	}
	stats, err := c.Traffic()
	if err != nil || stats.Upload != 12 || msg != "ready" {
		t.Fatal(stats, err, msg)
	}
	if _, err = c.Connections(); err != nil {
		t.Fatal(err)
	}
	if err = c.Stop(); err != nil {
		t.Fatal(err)
	}
	if err = <-finished; err != nil {
		t.Fatal(err)
	}
	if p.starts != 1 || p.opts.DesktopTUN || strings.Contains(p.raw, "external-controller") || strings.Contains(p.raw, "tun:") {
		t.Fatal(p.raw, p.starts)
	}
}
func TestProfileBoundary(t *testing.T) {
	engine := mihomo.NewEmbeddedEngine(t.TempDir())
	opts := kernel.StartOptions{MixedPort: 2080}
	for _, raw := range []string{"mode: global\nproxy-providers: {x: {type: file, path: a}}", "mode: invalid"} {
		if _, err := profile(raw, opts, engine); err == nil {
			t.Fatal(raw)
		}
	}
	raw, err := profile("mode: rule\nrule-providers: {x: {type: http, path: custom.dat, url: https://example.org}}\ndns: {listen: ':53'}", opts, engine)
	if err != nil || strings.Contains(raw, "custom.dat") || strings.Contains(raw, "listen:") {
		t.Fatal(raw, err)
	}
	opts.TunFD = 5
	if _, err = profile("mode: rule", opts, engine); err == nil {
		t.Fatal("accepted descriptor")
	}
}

func TestPeerLossAndReconnect(t *testing.T) {
	p := &probe{Kernel: mihomo.NewEmbeddedEngine(t.TempDir())}
	var server net.Conn
	finished := make(chan error, 1)
	c := New(p, func(context.Context) (net.Conn, error) {
		ui, peer := net.Pipe()
		server = peer
		go func() { finished <- Serve(peer, p) }()
		return ui, nil
	})
	opts := kernel.StartOptions{MixedPort: 2080}
	for i := 0; i < 2; i++ {
		if err := c.Start("mode: rule", opts); err != nil {
			t.Fatal(err)
		}
		done := c.Done()
		server.Close()
		if _, err := c.Traffic(); err == nil || c.Active() {
			t.Fatal("disconnected host remained active")
		}
		if err := <-done; err == nil {
			t.Fatal("missing disconnect reason")
		}
		if err := <-finished; err != nil {
			t.Fatal(err)
		}
	}
	if p.starts != 2 || p.stops != 2 {
		t.Fatal(p.starts, p.stops)
	}
}
