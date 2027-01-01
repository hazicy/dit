package mobile

import (
	"dit/internal/app"
	"dit/internal/bridge"
	"dit/internal/kernel"
	"dit/internal/kernel/mihomo"
	"dit/internal/model"
	"sync"
	"time"
)

// Shared TUN parameters used by Android VpnService and Apple NEPacketTunnelProvider.
const (
	TunIPv4Address = "172.19.0.1"
	TunIPv4Prefix  = 30
	TunIPv4Mask    = "255.255.255.252"
	TunIPv6Address = "fdfe:dcba:9876::1"
	TunIPv6Prefix  = 126
	TunMTU         = 1500
	TunDNS         = "1.1.1.1"
)

// EventListener receives unified connection and error events on mobile platforms.
type EventListener interface {
	OnEvent(eventType string, state string, nodeID int64, message string)
}

// LogListener receives live diagnostic log entries pushed from the core.
type LogListener interface {
	OnLog(timestamp string, level string, message string)
}

// Client is the thin gomobile facade over core/app.
type Client struct {
	app          *app.App
	logMu        sync.Mutex
	cancelLogSub func()
}

func Open(root string) (*Client, error) {
	a, err := app.New(root, mihomo.NewEmbeddedEngine(root))
	if err != nil {
		return nil, err
	}
	return &Client{app: a}, nil
}

func (c *Client) SetEventListener(listener EventListener) {
	if listener == nil {
		c.app.SetEventListener(nil)
		return
	}
	c.app.SetEventListener(func(ev model.Event) {
		listener.OnEvent(string(ev.Type), string(ev.State), ev.NodeID, ev.Message)
	})
}

func (c *Client) SetLogListener(listener LogListener) {
	c.logMu.Lock()
	if c.cancelLogSub != nil {
		c.cancelLogSub()
		c.cancelLogSub = nil
	}
	if listener == nil {
		c.logMu.Unlock()
		return
	}
	snapshot, ch, cancel := c.app.SubscribeLogs()
	c.cancelLogSub = cancel
	c.logMu.Unlock()

	go func() {
		for _, entry := range snapshot {
			listener.OnLog(entry.Time.Format(time.RFC3339Nano), string(entry.Level), entry.Message)
		}
		for entry := range ch {
			listener.OnLog(entry.Time.Format(time.RFC3339Nano), string(entry.Level), entry.Message)
		}
	}()
}

func (c *Client) Start(fd int32, node int64) error {
	if node > 0 {
		_ = c.app.Proxies.SetSelectedNode(node)
	}
	return c.app.ConnectAll(kernel.StartOptions{VPN: fd >= 0, TunFD: fd})
}

func (c *Client) Stop() {
	_ = c.app.Disconnect()
}

func (c *Client) Close() error {
	c.SetLogListener(nil)
	return c.app.Close()
}

func (c *Client) Invoke(request string) string { return bridge.Call(c.app, request) }
