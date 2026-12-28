package mobile

import (
	"context"
	"dit/internal/app"
	"dit/internal/kernel"
	"dit/internal/kernel/mihomo"
	"dit/internal/model"
	"dit/internal/routing"
	"encoding/json"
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

// NodeItem is a typed node summary exposed to gomobile clients.
type NodeItem struct {
	ID           int64
	Subscription string
	Name         string
	Protocol     string
}

// NodeList is a gomobile-compatible typed collection of NodeItem.
type NodeList struct {
	items []NodeItem
}

func (l *NodeList) Len() int {
	return len(l.items)
}

func (l *NodeList) Get(index int) *NodeItem {
	item := l.items[index]
	return &item
}

// EventListener receives unified connection and error events on mobile platforms.
type EventListener interface {
	OnEvent(eventType string, state string, nodeID int64, message string)
}

// Client is the thin gomobile facade over core/app.
type Client struct {
	app *app.App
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

func (c *Client) ListNodes() (*NodeList, error) {
	items, err := c.app.ListNodes()
	if err != nil {
		return nil, err
	}
	out := make([]NodeItem, len(items))
	for i, item := range items {
		out[i] = NodeItem{
			ID:           item.Id,
			Subscription: item.Subscription,
			Name:         item.Name,
			Protocol:     item.Protocol,
		}
	}
	return &NodeList{items: out}, nil
}

func (c *Client) Add(id, body string) error {
	_, err := c.app.ImportSubscription(id, body)
	return err
}

func (c *Client) Subscribe(id, url string) error {
	_, err := c.app.Subscribe(id, url)
	return err
}

func (c *Client) Refresh(id string) error {
	_, err := c.app.RefreshSubscription(id)
	return err
}

func (c *Client) Remove(id string) error {
	return c.app.RemoveSubscription(id)
}

func (c *Client) Start(fd int32, node int64) error {
	if node > 0 {
		_ = c.app.SetSelectedNode(node)
	}
	return c.app.ConnectAll(kernel.StartOptions{VPN: fd >= 0, TunFD: fd})
}

func (c *Client) StartCore() error {
	return c.app.StartCore(kernel.StartOptions{VPN: false})
}

func (c *Client) Pause() error {
	return c.app.Pause()
}

func (c *Client) GroupsJSON() (string, error) {
	groups, err := c.app.Groups()
	if err != nil {
		return "[]", err
	}
	raw, err := json.Marshal(groups)
	return string(raw), err
}

func (c *Client) ConnectionsJSON() (string, error) {
	conns, err := c.app.Connections()
	if err != nil {
		return "[]", err
	}
	if conns == nil {
		return "[]", nil
	}
	raw, err := json.Marshal(conns)
	return string(raw), err
}

func (c *Client) CloseConnection(id string) error {
	return c.app.CloseConnection(id)
}

func (c *Client) CloseAllConnections() error {
	return c.app.CloseAllConnections()
}

func (c *Client) SelectGroupProxy(group, name string) error {
	return c.app.SelectGroupProxy(group, name)
}

func (c *Client) UnfixGroupProxy(group string) error {
	return c.app.UnfixGroupProxy(group)
}

func (c *Client) SelectProxy(name string) error {
	return c.app.SelectProxy(name)
}

func (c *Client) TestAllDelaysJSON() (string, error) {
	delays, err := c.app.TestAllDelays(context.Background())
	if err != nil {
		return "{}", err
	}
	raw, err := json.Marshal(delays)
	return string(raw), err
}

func (c *Client) TestGroupDelayJSON(group string) (string, error) {
	delays, err := c.app.TestGroupDelay(group)
	if err != nil {
		return "{}", err
	}
	raw, err := json.Marshal(delays)
	return string(raw), err
}

func (c *Client) SubscriptionDetailsJSON() (string, error) {
	details, err := c.app.SubscriptionDetails()
	if err != nil {
		return "{}", err
	}
	raw, err := json.Marshal(details)
	return string(raw), err
}

func (c *Client) LogsJSON() (string, error) {
	raw, err := json.Marshal(c.app.Logs())
	if err != nil {
		return "[]", err
	}
	return string(raw), nil
}

func (c *Client) RulesJSON() (string, error) {
	rules, err := c.app.Rules()
	if err != nil {
		return "[]", err
	}
	raw, err := json.Marshal(rules)
	if err != nil {
		return "[]", err
	}
	return string(raw), nil
}

func (c *Client) KernelMemory() int64 {
	return int64(c.app.KernelMemory())
}

func (c *Client) FlushDNS() error {
	return c.app.FlushDNS()
}

func (c *Client) UpdateProviders() error {
	return c.app.UpdateProviders()
}

func (c *Client) AutoUpdateHours() int32 {
	return int32(c.app.AutoUpdateHours())
}

func (c *Client) SetAutoUpdateHours(hours int32) error {
	return c.app.SetAutoUpdateHours(int(hours))
}

func (c *Client) MixedPort() int32 {
	return int32(c.app.MixedPort())
}

func (c *Client) SetMixedPort(port int32) error {
	return c.app.SetMixedPort(int(port))
}

func (c *Client) AllowLAN() bool {
	return c.app.AllowLAN()
}

func (c *Client) SetAllowLAN(enabled bool) error {
	return c.app.SetAllowLAN(enabled)
}

func (c *Client) Stop() {
	_ = c.app.Disconnect()
}

func (c *Client) RoutingMode() string {
	return string(c.app.RoutingMode())
}

func (c *Client) SetRoutingMode(mode string) error {
	return c.app.SetRoutingMode(routing.Mode(mode))
}

func (c *Client) SelectedNode() int64 {
	return c.app.SelectedNode()
}

func (c *Client) SetSelectedNode(node int64) error {
	return c.app.SetSelectedNode(node)
}

// TrafficSnapshot is a gomobile-compatible traffic counter snapshot.
type TrafficSnapshot struct {
	Upload   int64
	Download int64
}

func (c *Client) TestDelay(node int64) (int64, error) {
	return c.app.TestDelay(context.Background(), node)
}

func (c *Client) Traffic() (*TrafficSnapshot, error) {
	stats, err := c.app.Traffic()
	if err != nil {
		return nil, err
	}
	return &TrafficSnapshot{Upload: stats.Upload, Download: stats.Download}, nil
}

func (c *Client) Close() error {
	return c.app.Close()
}
