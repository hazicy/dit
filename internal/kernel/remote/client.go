// Package remote hosts only the network engine across a local IPC boundary.
// Compilation, subscription updates, preferences and SQLite stay in the UI process.
package remote

//go:generate go run generate.go

import (
	"context"
	"dit/internal/kernel"
	"dit/internal/model"
	"errors"
	"net"
	"net/rpc"
	"net/rpc/jsonrpc"
	"sync"
	"sync/atomic"
	"time"
)

type Dial func(context.Context) (net.Conn, error)
type Client struct {
	kernel.Compiler
	dial      Dial
	mu        sync.Mutex
	active    atomic.Bool
	peer      *rpc.Client
	done      chan error
	overrides model.Overrides
	log       func(string, string)
}

var _ kernel.Kernel = (*Client)(nil)

func New(compiler kernel.Compiler, dial Dial) *Client {
	return &Client{Compiler: compiler, dial: dial}
}

func (c *Client) SetLogHandler(f func(string, string)) { c.mu.Lock(); defer c.mu.Unlock(); c.log = f }
func (c *Client) Done() <-chan error                   { c.mu.Lock(); defer c.mu.Unlock(); return c.done }
func (c *Client) Active() bool                         { return c.active.Load() }

func invoke(p *rpc.Client, method string, in, out any) error {
	// Include blocked writes in the deadline. Closing the transport releases
	// outstanding calls and the service's lease on the network listeners.
	timeout := 90 * time.Second
	switch method {
	case "Traffic", "RuntimeOptions", "Stop", "Memory":
		timeout = 10 * time.Second
	}
	timer := time.AfterFunc(timeout, func() { p.Close() })
	defer timer.Stop()
	return p.Call("Kernel."+method, in, out)
}

func (c *Client) call(method string, in, out any) error {
	c.mu.Lock()
	p := c.peer
	c.mu.Unlock()
	if p == nil {
		return errors.New("kernel is offline")
	}
	err := invoke(p, method, in, out)
	var remoteErr rpc.ServerError
	if err != nil && !errors.As(err, &remoteErr) {
		c.mu.Lock()
		if c.peer == p {
			c.closeLocked(err)
		}
		c.mu.Unlock()
	}
	return err
}
func (c *Client) closeLocked(err error) {
	c.peer.Close()
	c.active.Store(false)
	c.peer = nil
	if err != nil {
		c.done <- err
	}
	close(c.done)
}
func (c *Client) Start(raw string, opts kernel.StartOptions) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.peer != nil {
		return errors.New("kernel already started")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := c.dial(ctx)
	if err != nil {
		return err
	}
	p := jsonrpc.NewClient(conn)
	if err = invoke(p, "Start", StartArgs{raw, opts, c.overrides}, &struct{}{}); err != nil {
		p.Close()
		return err
	}
	c.done = make(chan error, 1)
	c.peer = p
	c.active.Store(true)
	return nil
}
func (c *Client) Stop() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.peer == nil {
		return nil
	}
	err := invoke(c.peer, "Stop", struct{}{}, &struct{}{})
	c.closeLocked(nil)
	return err
}
func (c *Client) Reload(raw string, selections map[string]string) error {
	return c.call("Reload", ReloadArgs{raw, selections}, &struct{}{})
}
func (c *Client) SetMixedPort(port int) error {
	return c.call("SetMixedPort", port, &struct{}{})
}
func (c *Client) Configure(o model.Overrides) error {
	c.mu.Lock()
	p := c.peer
	c.mu.Unlock()
	if p != nil {
		err := invoke(p, "Configure", o, &struct{}{})
		var remoteErr rpc.ServerError
		if err != nil && !errors.As(err, &remoteErr) {
			c.mu.Lock()
			if c.peer == p {
				c.closeLocked(err)
			}
			c.mu.Unlock()
		}
		if err != nil {
			return err
		}
	}
	c.mu.Lock()
	c.overrides = o
	c.mu.Unlock()
	return nil
}
func (c *Client) Traffic() (model.TrafficStats, error) {
	var out Sample
	err := c.call("Traffic", struct{}{}, &out)
	c.mu.Lock()
	log := c.log
	c.mu.Unlock()
	if log != nil {
		for _, line := range out.Logs {
			log(line.Level, line.Text)
		}
	}
	return out.Stats, err
}
