package app

import (
	"dit/internal/diagnostics"
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
	"dit/internal/storage"
	"errors"
	"strconv"
	"sync"
)

// App is the single cross-platform business facade shared by CLI, desktop FFI, and mobile bindings.
type App struct {
	Subscriptions *SubscriptionService
	Proxies       *ProxyService
	Monitor       kernel.Monitor
	Traffic       *TrafficService
	Settings      *SettingsService
	Runtime       *RuntimeService
	sessionMu     sync.Mutex
	closed        bool
	closeOnce     sync.Once
	closeErr      error
	store         *storage.Store
	kernel        *engineSlot
	routing       routing.Config
	logger        *diagnostics.Logger

	mu       sync.Mutex
	state    model.ConnectionState
	nodeID   int64
	listener func(model.Event)
}

// All services reference the same slot. The desktop host changes it only
// after draining bridge requests and stopping the traffic sampler.
type engineSlot struct{ kernel.Kernel }

func New(root string, engine kernel.Kernel) (*App, error) {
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
	k := &engineSlot{engine}
	a := &App{
		store:   store,
		kernel:  k,
		routing: route,
		logger:  diagnostics.NewLogger(1000),
		state:   model.StateDisconnected,
	}
	a.Monitor = k
	a.Proxies = &ProxyService{kernel: k, store: store}
	a.Settings = &SettingsService{store: store, engine: k}
	a.Subscriptions = &SubscriptionService{store: store, logger: a.logger, reload: a.reloadIfActive}
	k.SetLogHandler(a.logKernelMessage)

	a.Runtime = &RuntimeService{engine: k, emit: a.emit}
	if err := a.Settings.load(); err != nil {
		store.Close()
		return nil, err
	}
	a.Traffic = newTraffic(k, store, a.logger)
	a.Subscriptions.initAutoUpdate()
	return a, nil
}

func (a *App) logKernelMessage(level, message string) {
	switch level {
	case "debug":
		a.logger.Log("debug", message)
	case "error":
		a.logger.Error(message)
	case "warn":
		a.logger.Warn(message)
	default:
		a.logger.Info(message)
	}
}

// ReplaceKernel is exclusive to the desktop bridge, which holds its write
// lock for the entire operation. sessionMu also excludes automatic reloads.
// SQLite, subscription workers, log history and settings keep their owners.
func (a *App) ReplaceKernel(next kernel.Kernel) error {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	if a.closed {
		return errors.New("app closed")
	}
	next.SetLogHandler(a.logKernelMessage)
	if err := next.Configure(a.Settings.current); err != nil {
		return err
	}

	previous := a.kernel.Kernel
	active := previous.Active()
	a.mu.Lock()
	nodeID := a.nodeID
	a.mu.Unlock()
	var opts kernel.StartOptions
	if active {
		opts = previous.RuntimeOptions()
	}
	restart := func() error {
		if nodeID == 0 {
			return a.applyCore(opts, false)
		}
		cfg, err := a.CompileConfig(nodeID, opts)
		if err != nil {
			return err
		}
		return a.startKernel(cfg, opts)
	}
	if err := a.stopKernel(); err != nil {
		if active {
			if !previous.Active() {
				return errors.Join(err, restart())
			}
			a.Traffic.startMeter()
		}
		return err
	}
	a.kernel.Kernel = next
	if !active {
		return nil
	}

	if err := restart(); err != nil {
		stopErr := next.Stop()
		a.kernel.Kernel = previous
		return errors.Join(err, stopErr, restart())
	}
	return nil
}

func (a *App) Close() error {
	a.closeOnce.Do(func() {
		a.Subscriptions.stopAutoUpdate()
		a.sessionMu.Lock()
		a.closed = true
		a.sessionMu.Unlock()
		a.Traffic.stopCollector()
		a.closeErr = errors.Join(a.Disconnect(), a.store.Close())
	})
	return a.closeErr
}

func (a *App) SetEventListener(fn func(model.Event)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.listener = fn
}

func (a *App) SubscribeLogs() ([]diagnostics.Entry, <-chan diagnostics.Entry, func()) {
	return a.logger.Subscribe()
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
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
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

func (a *App) TUNEnabled() bool {
	value, _ := a.Settings.Pref("tun_enabled")
	return value == "true"
}

// A standby kernel serves probes but must never take over system traffic.
func (a *App) SetTUNEnabled(enabled bool) error {
	return updateNetwork(a, "pref:tun_enabled", strconv.FormatBool(enabled), enabled, a.TUNEnabled, func(next bool) error {
		if a.State() != model.StateConnected {
			return nil
		}
		return a.kernel.SetTUN(next)
	})
}

func (a *App) FlushDNS() error {
	if err := a.kernel.FlushDNS(); err != nil {
		return err
	}
	a.logger.Info("已清空 DNS 与 FakeIP 缓存")
	return nil
}

func (a *App) UpdateProviders() error {
	if err := a.Runtime.UpdateProviders(); err != nil {
		return err
	}
	a.logger.Info("已更新全部外部 Provider")
	return nil
}

// Connection Lifecycle

func (a *App) MixedPort() int {
	val, ok := a.Settings.Pref("mixed_port")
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
		return errors.New("port must be between 1024 and 65535")
	}
	return updateNetwork(a, "pref:mixed_port", strconv.Itoa(port), port, a.MixedPort, a.kernel.SetMixedPort)
}

func (a *App) AllowLAN() bool {
	val, ok := a.Settings.Pref("allow_lan")
	return ok && val == "true"
}

func (a *App) SetAllowLAN(enabled bool) error {
	return updateNetwork(a, "pref:allow_lan", strconv.FormatBool(enabled), enabled, a.AllowLAN, a.kernel.SetAllowLAN)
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
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	if a.closed {
		return errors.New("app closed")
	}
	if a.Active() {
		return nil
	}
	opts.AllowLAN = opts.AllowLAN || a.AllowLAN()
	return a.applyCore(opts, false)
}

func (a *App) applyCore(opts kernel.StartOptions, reload bool) error {
	nodes, err := a.store.ListAllNodes()
	if err != nil {
		return err
	}
	if len(nodes) == 0 {
		if reload {
			return a.stopKernel()
		}
		return nil
	}
	if opts.MixedPort == 0 {
		opts.MixedPort = a.MixedPort()
	}
	a.mu.Lock()
	route := a.routing
	a.mu.Unlock()
	var cfg string
	raw, err := a.store.ActiveClashYAML()
	if err != nil {
		return err
	}
	if raw != "" {
		cfg, err = a.kernel.InjectRuntime(raw, route, opts)
	} else {
		cfg, err = a.kernel.CompileAll(nodes, route, opts)
	}
	if err != nil {
		a.logger.Error("compile config failed: " + err.Error())
		return err
	}
	saved, err := a.store.Selections()
	if err != nil {
		return err
	}
	if reload {
		return a.kernel.Reload(cfg, saved)
	}
	err = a.startKernel(cfg, opts)
	if err != nil {
		a.logger.Error("kernel start failed: " + err.Error())
		return err
	}
	a.Proxies.restoreSelections(saved)
	return nil
}

// Recheck activity inside the session lock: a completed download must never
// restart a tunnel the user has already disconnected.
func (a *App) reloadIfActive() error {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	if a.closed || !a.Active() {
		return nil
	}
	return a.applyCore(a.kernel.RuntimeOptions(), true)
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
		opts.AllowLAN = a.AllowLAN()
	}
	if opts.MixedPort == 0 {
		opts.MixedPort = a.MixedPort()
	}
	a.emit(model.Event{Type: model.EventStateChanged, State: model.StateConnecting, NodeID: nodeID})
	cfg, err := a.CompileConfig(nodeID, opts)
	if err != nil {
		a.logger.Error("compile config failed: " + err.Error())
		a.emit(model.Event{Type: model.EventError, State: model.StateError, NodeID: nodeID, Message: err.Error()})
		return err
	}
	a.sessionMu.Lock()
	if a.closed {
		err = errors.New("app closed")
	} else {
		err = a.startKernel(cfg, opts)
	}
	a.sessionMu.Unlock()
	if err != nil {
		a.logger.Error("engine start failed: " + err.Error())
		a.emit(model.Event{Type: model.EventError, State: model.StateError, NodeID: nodeID, Message: err.Error()})
		return err
	}
	a.mu.Lock()
	a.nodeID = nodeID
	a.mu.Unlock()
	_ = a.Proxies.SetSelectedNode(nodeID)
	a.logger.Info("connected")
	a.emit(model.Event{Type: model.EventStateChanged, State: model.StateConnected, NodeID: nodeID})
	return nil
}

// Pause disables active TUN takeover without stopping the standby kernel process.
func (a *App) Pause() error {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	if a.Active() && a.TUNEnabled() {
		if err := a.kernel.SetTUN(false); err != nil {
			return err
		}
	}
	a.logger.Info("paused")
	a.emit(model.Event{Type: model.EventStateChanged, State: model.StateDisconnected})
	return nil
}

func (a *App) Disconnect() error {
	a.emit(model.Event{Type: model.EventStateChanged, State: model.StateDisconnecting})
	a.sessionMu.Lock()
	err := a.stopKernel()
	a.sessionMu.Unlock()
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
