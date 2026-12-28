package app

import (
	"context"
	"crypto/rand"
	"dit/internal/diagnostics"
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/profile"
	"dit/internal/routing"
	"dit/internal/storage"
	"dit/internal/subscription"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
)

// App is the single cross-platform business facade shared by CLI, desktop FFI, and mobile bindings.
type App struct {
	store    *storage.Store
	profiles *profile.Manager
	kernel   kernel.Kernel
	routing  routing.Config
	logger   *diagnostics.Logger

	modeMu         sync.Mutex
	autoUpdateMu   sync.Mutex
	autoUpdateStop context.CancelFunc
	mu             sync.Mutex
	state    model.ConnectionState
	nodeID   int64
	listener func(model.Event)
}

func New(root string, k kernel.Kernel) (*App, error) {
	store, err := storage.Open(root)
	if err != nil {
		return nil, err
	}
	route := routing.Default()
	if saved, ok, err := store.GetSetting("routing_mode"); err == nil && ok {
		if m, err := routing.ParseMode(saved); err == nil {
			route.Mode = m
		}
	}
	a := &App{
		store:    store,
		profiles: profile.NewManager(root),
		kernel:   k,
		routing:  route,
		logger:   diagnostics.NewLogger(200),
		state:    model.StateDisconnected,
	}
	a.initAutoUpdate()
	return a, nil
}

func (a *App) Close() error {
	a.stopAutoUpdate()
	_ = a.Disconnect()
	return a.store.Close()
}

func (a *App) SetEventListener(fn func(model.Event)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.listener = fn
}

func (a *App) emit(ev model.Event) {
	a.mu.Lock()
	if ev.State != "" {
		a.state = ev.State
	}
	fn := a.listener
	a.mu.Unlock()
	if fn != nil {
		fn(ev)
	}
}

func (a *App) State() model.ConnectionState {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.state == model.StateConnected && !a.kernel.Active() {
		a.state = model.StateDisconnected
		a.nodeID = 0
	}
	return a.state
}

func (a *App) Active() bool {
	return a.kernel.Active()
}

func (a *App) Done() <-chan error {
	return a.kernel.Done()
}

func (a *App) Logs() []diagnostics.Entry {
	return a.logger.Entries()
}

// Routing & Diagnostics

func (a *App) RoutingMode() routing.Mode {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.routing.Mode
}

func (a *App) SetRoutingMode(mode routing.Mode) error {
	parsed, err := routing.ParseMode(string(mode))
	if err != nil {
		return err
	}
	a.modeMu.Lock()
	defer a.modeMu.Unlock()
	previous := a.RoutingMode()
	active := a.Active()
	if active {
		if err := a.kernel.SetMode(parsed); err != nil {
			return err
		}
	}
	if err := a.store.SetSetting("routing_mode", string(parsed)); err != nil {
		if active {
			if rollback := a.kernel.SetMode(previous); rollback != nil {
				a.mu.Lock()
				a.routing.Mode = parsed
				a.mu.Unlock()
				return errors.Join(err, rollback)
			}
		}
		return err
	}
	a.mu.Lock()
	a.routing.Mode = parsed
	a.mu.Unlock()
	return nil
}

func (a *App) activeClashYAML() string {
	yamls, err := a.store.ListSettingsByPrefix("clash_yaml:")
	if err != nil || len(yamls) == 0 {
		return ""
	}
	for _, v := range yamls {
		if v != "" {
			return v
		}
	}
	return ""
}

func (a *App) Groups() ([]model.ProxyGroup, error) {
	if !a.Active() {
		return nil, nil
	}
	return a.kernel.Groups()
}

type connectionManager interface {
	Connections() ([]model.Connection, error)
	CloseConnection(id string) error
	CloseAllConnections() error
}

func (a *App) Connections() ([]model.Connection, error) {
	if !a.Active() {
		return nil, nil
	}
	if cm, ok := a.kernel.(connectionManager); ok {
		return cm.Connections()
	}
	return nil, nil
}

func (a *App) CloseConnection(id string) error {
	if !a.Active() {
		return nil
	}
	if cm, ok := a.kernel.(connectionManager); ok {
		return cm.CloseConnection(id)
	}
	return nil
}

func (a *App) CloseAllConnections() error {
	if !a.Active() {
		return nil
	}
	if cm, ok := a.kernel.(connectionManager); ok {
		return cm.CloseAllConnections()
	}
	return nil
}

func (a *App) SelectGroupProxy(group, name string) error {
	if group == "" || name == "" {
		return errors.New("invalid proxy selection")
	}
	if err := a.store.SetSetting("group:"+group, name); err != nil {
		return err
	}
	if a.Active() {
		return a.kernel.SelectProxy(group, name)
	}
	return nil
}

func (a *App) SelectProxy(name string) error {
	return a.SelectGroupProxy("PROXY", name)
}

func (a *App) UnfixGroupProxy(group string) error {
	if group == "" {
		return nil
	}
	_ = a.store.SetSetting("group:"+group, "")
	if !a.Active() {
		return nil
	}
	type unfixer interface {
		UnfixProxy(group string) error
	}
	if uf, ok := a.kernel.(unfixer); ok {
		return uf.UnfixProxy(group)
	}
	return nil
}

func (a *App) TestProxyDelay(name string) (int64, error) {
	if !a.Active() || name == "" {
		return -1, nil
	}
	return a.kernel.TestProxyDelay(name)
}

func (a *App) TestGroupDelay(group string) (map[string]int64, error) {
	if !a.Active() || group == "" {
		return map[string]int64{}, nil
	}
	res, err := a.kernel.TestGroupDelay(group)
	if err != nil {
		return nil, err
	}
	if res == nil {
		return map[string]int64{}, nil
	}
	return res, nil
}

func (a *App) TestAllDelays(ctx context.Context) (map[string]int64, error) {
	if !a.Active() {
		return map[string]int64{}, nil
	}
	if res, err := a.kernel.TestGroupDelay("GLOBAL"); err == nil && len(res) > 0 {
		return res, nil
	}
	groups, err := a.kernel.Groups()
	if err != nil {
		return nil, err
	}
	merged := make(map[string]int64)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, g := range groups {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			res, err := a.kernel.TestGroupDelay(name)
			if err != nil {
				return
			}
			mu.Lock()
			for k, v := range res {
				merged[k] = v
			}
			mu.Unlock()
		}(g.Name)
	}
	wg.Wait()
	return merged, nil
}

func (a *App) SelectedNode() int64 {
	raw, ok, err := a.store.GetSetting("selected_node")
	if err != nil || !ok {
		return 0
	}
	id, _ := strconv.ParseInt(raw, 10, 64)
	return id
}

func (a *App) SetSelectedNode(nodeID int64) error {
	return a.store.SetSetting("selected_node", strconv.FormatInt(nodeID, 10))
}

func (a *App) Pref(key string) (string, bool) {
	if key == "" {
		return "", false
	}
	val, ok, err := a.store.GetSetting("pref:" + key)
	if err != nil || !ok {
		return "", false
	}
	return val, true
}

func (a *App) SetPref(key, value string) error {
	if key == "" {
		return errors.New("invalid preference key")
	}
	return a.store.SetSetting("pref:"+key, value)
}

func (a *App) TUNEnabled() bool {
	val, ok, err := a.store.GetSetting("tun_enabled")
	return err == nil && ok && val == "1"
}

func (a *App) SetTUNEnabled(enabled bool) error {
	val := "0"
	if enabled {
		val = "1"
	}
	if err := a.store.SetSetting("tun_enabled", val); err != nil {
		return err
	}
	if a.Active() {
		return a.kernel.SetTUN(enabled)
	}
	return nil
}

func (a *App) TestDelay(ctx context.Context, nodeID int64) (int64, error) {
	node, err := a.store.GetNode(nodeID)
	if err != nil {
		return 0, err
	}
	return diagnostics.TCPDelay(ctx, node.Server, node.Port)
}

func (a *App) Traffic() (model.TrafficStats, error) {
	return a.kernel.Traffic()
}

// Subscriptions & Nodes

func (a *App) ListNodes() ([]model.NodeSummary, error) {
	return a.store.ListNodes()
}

func (a *App) Subscribe(id, url string) (int, error) {
	if !model.ValidID(id) {
		return 0, errors.New("invalid subscription id")
	}
	body, info, err := subscription.DownloadWithInfo(url)
	if err != nil {
		return 0, err
	}
	return a.saveSubscription(id, url, body, info)
}

func (a *App) ImportSubscription(id, body string) (int, error) {
	if !model.ValidID(id) {
		return 0, errors.New("invalid subscription id")
	}
	return a.saveSubscription(id, "", body, "")
}

func (a *App) saveSubscription(id, source, body, info string) (int, error) {
	nodes, err := subscription.Parse(body)
	if err != nil {
		return 0, err
	}
	yaml := ""
	if subscription.IsClashYAML(body) {
		yaml = body
	}
	count, err := a.store.ReplaceWithInfo(id, source, nodes, info, yaml)
	if err != nil {
		return 0, err
	}
	return count, a.applySubscriptionChange()
}

var ErrReload = errors.New("subscription saved but kernel reload failed")

func (a *App) applySubscriptionChange() error {
	if a.Active() {
		if err := a.ReloadCore(); err != nil {
			return fmt.Errorf("%w: %w", ErrReload, err)
		}
	}
	return nil
}

func (a *App) SubscriptionDetails() (map[string]subscription.Detail, error) {
	rows, err := a.store.SubscriptionDetails()
	if err != nil {
		return nil, err
	}
	result := make(map[string]subscription.Detail, len(rows))
	for id, row := range rows {
		result[id] = subscription.ParseDetail(row.Source, row.Info)
	}
	return result, nil
}

func (a *App) RefreshSubscription(id string) (int, error) {
	url, err := a.store.SubscriptionSource(id)
	if err != nil {
		return 0, err
	}
	return a.Subscribe(id, url)
}

func (a *App) RemoveSubscription(id string) error {
	if err := a.store.RemoveSubscription(id); err != nil {
		return err
	}
	return a.applySubscriptionChange()
}

// Connection Lifecycle

func (a *App) MixedPort() int {
	val, ok := a.Pref("mixed_port")
	if !ok {
		return 2080
	}
	port, err := strconv.Atoi(val)
	if err != nil || port < 1024 || port > 65535 {
		return 2080
	}
	return port
}

func (a *App) SetMixedPort(port int) error {
	if port < 1024 || port > 65535 {
		return errors.New("端口范围需在 1024–65535 之间")
	}
	if err := a.SetPref("mixed_port", strconv.Itoa(port)); err != nil {
		return err
	}
	a.logger.Info(fmt.Sprintf("已更新混合监听端口为 %d", port))
	if a.Active() {
		return a.ReloadCore()
	}
	return nil
}

func (a *App) CompileConfig(nodeID int64, opts kernel.StartOptions) (string, error) {
	if opts.MixedPort == 0 {
		opts.MixedPort = a.MixedPort()
	}
	node, err := a.store.GetNode(nodeID)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	route := a.routing
	a.mu.Unlock()
	return a.kernel.Compile(node, route, opts)
}

// StartCore starts the background proxy kernel in standby mode (DesktopTUN disabled)
// so that Mihomo API is immediately available for querying groups, selecting proxies, etc.
func (a *App) StartCore(opts kernel.StartOptions) error {
	if a.Active() {
		return nil
	}
	nodes, err := a.store.ListAllNodes()
	if err != nil {
		return err
	}
	if len(nodes) == 0 {
		return nil
	}
	if opts.MixedPort == 0 {
		opts.MixedPort = a.MixedPort()
	}
	if !opts.VPN && opts.ControllerPort == 0 {
		if port, secret, err := allocateController(); err == nil {
			opts.ControllerPort = port
			opts.ControllerSecret = secret
		}
	}
	a.mu.Lock()
	route := a.routing
	a.mu.Unlock()
	var cfg string
	if raw := a.activeClashYAML(); raw != "" {
		cfg, err = a.kernel.InjectRuntime(raw, route, opts)
	} else {
		cfg, err = a.kernel.CompileAll(nodes, route, opts)
	}
	if err != nil {
		a.logger.Error("compile config failed: " + err.Error())
		return err
	}
	if err = a.kernel.Start(cfg, opts); err != nil {
		a.logger.Error("kernel start failed: " + err.Error())
		return err
	}
	if saved, err := a.store.ListSettingsByPrefix("group:"); err == nil {
		for group, target := range saved {
			_ = a.kernel.SelectProxy(group, target)
		}
	}
	return nil
}

// ReloadCore restarts the background kernel with the latest subscription config.
func (a *App) ReloadCore() error {
	if err := a.kernel.Stop(); err != nil {
		return err
	}
	return a.StartCore(kernel.StartOptions{})
}

func (a *App) ConnectAll(opts kernel.StartOptions) error {
	if !a.Active() {
		nodes, err := a.store.ListAllNodes()
		if err != nil {
			return err
		}
		if len(nodes) == 0 {
			return errors.New("no nodes available")
		}
		if !opts.VPN {
			opts.DesktopTUN = a.TUNEnabled()
		}
		a.emit(model.Event{Type: model.EventStateChanged, State: model.StateConnecting})
		if err := a.StartCore(opts); err != nil {
			a.emit(model.Event{Type: model.EventError, State: model.StateError, Message: err.Error()})
			return err
		}
	} else if !opts.VPN {
		if a.TUNEnabled() {
			if err := a.kernel.SetTUN(true); err != nil {
				return err
			}
		}
	}
	a.logger.Info("connected")
	a.emit(model.Event{Type: model.EventStateChanged, State: model.StateConnected})
	return nil
}

func (a *App) Connect(nodeID int64, opts kernel.StartOptions) error {
	if !opts.VPN {
		opts.DesktopTUN = a.TUNEnabled()
	}
	if opts.MixedPort == 0 {
		opts.MixedPort = a.MixedPort()
	}
	if !opts.VPN && opts.ControllerPort == 0 {
		if port, secret, err := allocateController(); err == nil {
			opts.ControllerPort = port
			opts.ControllerSecret = secret
		}
	}
	a.emit(model.Event{Type: model.EventStateChanged, State: model.StateConnecting, NodeID: nodeID})
	cfg, err := a.CompileConfig(nodeID, opts)
	if err != nil {
		a.logger.Error("compile config failed: " + err.Error())
		a.emit(model.Event{Type: model.EventError, State: model.StateError, NodeID: nodeID, Message: err.Error()})
		return err
	}
	if err = a.kernel.Start(cfg, opts); err != nil {
		a.logger.Error("engine start failed: " + err.Error())
		a.emit(model.Event{Type: model.EventError, State: model.StateError, NodeID: nodeID, Message: err.Error()})
		return err
	}
	a.mu.Lock()
	a.nodeID = nodeID
	a.mu.Unlock()
	_ = a.SetSelectedNode(nodeID)
	a.logger.Info("connected")
	a.emit(model.Event{Type: model.EventStateChanged, State: model.StateConnected, NodeID: nodeID})
	return nil
}

// Pause disables active TUN takeover without stopping the standby kernel process.
func (a *App) Pause() error {
	if a.Active() && a.TUNEnabled() {
		_ = a.kernel.SetTUN(false)
	}
	a.logger.Info("paused")
	a.emit(model.Event{Type: model.EventStateChanged, State: model.StateDisconnected})
	return nil
}

func (a *App) Disconnect() error {
	a.emit(model.Event{Type: model.EventStateChanged, State: model.StateDisconnecting})
	err := a.kernel.Stop()
	a.mu.Lock()
	a.nodeID = 0
	a.mu.Unlock()
	if err != nil {
		a.logger.Error("engine stop failed: " + err.Error())
		a.emit(model.Event{Type: model.EventError, State: model.StateError, Message: err.Error()})
		return err
	}
	a.logger.Info("disconnected")
	a.emit(model.Event{Type: model.EventStateChanged, State: model.StateDisconnected})
	return nil
}

func (a *App) SwitchNode(nodeID int64, opts kernel.StartOptions) error {
	if a.Active() {
		if err := a.Disconnect(); err != nil {
			return err
		}
	}
	return a.Connect(nodeID, opts)
}

// Local Profiles (Desktop / CLI)

func (a *App) ListProfiles() ([]string, error) {
	return a.profiles.List()
}

func (a *App) ImportProfile(id string, data []byte) error {
	runner, ok := a.kernel.(kernel.ProfileRunner)
	if !ok {
		return errors.New("profiles not supported by this engine")
	}
	return a.profiles.Import(id, data, runner.ValidateFile)
}

func (a *App) RunProfile(id string) error {
	runner, ok := a.kernel.(kernel.ProfileRunner)
	if !ok {
		return errors.New("profiles not supported by this engine")
	}
	path, err := a.profiles.Path(id)
	if err != nil {
		return err
	}
	a.emit(model.Event{Type: model.EventStateChanged, State: model.StateConnecting})
	if err = runner.StartFile(path); err != nil {
		a.emit(model.Event{Type: model.EventError, State: model.StateError, Message: err.Error()})
		return err
	}
	a.emit(model.Event{Type: model.EventStateChanged, State: model.StateConnected})
	return nil
}

func allocateController() (int, string, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return 0, "", err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return 0, "", err
	}
	return port, hex.EncodeToString(buf), nil
}
