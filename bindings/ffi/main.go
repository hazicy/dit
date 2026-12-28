package main

// #include <stdlib.h>
import "C"
import (
	"context"
	"dit/internal/app"
	"dit/internal/kernel"
	"dit/internal/kernel/mihomo"
	"dit/internal/routing"
	"encoding/json"
	"errors"
	"sync"
	"unsafe"
)

var (
	mu       sync.Mutex
	instance *app.App
)

//export dit_init
func dit_init(root *C.char) C.int {
	mu.Lock()
	defer mu.Unlock()
	rootStr := C.GoString(root)
	if instance != nil || rootStr == "" {
		return -1
	}
	a, err := app.New(rootStr, mihomo.NewEmbeddedEngine(rootStr))
	if err != nil {
		return -1
	}
	instance = a
	return 0
}

//export dit_active
func dit_active() C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a != nil && a.Active() {
		return 1
	}
	return 0
}

//export dit_start_core
func dit_start_core() C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.StartCore(kernel.StartOptions{}) != nil {
		return -1
	}
	return 0
}

//export dit_pause
func dit_pause() C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.Pause() != nil {
		return -1
	}
	return 0
}

//export dit_disconnect
func dit_disconnect() C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.Disconnect() != nil {
		return -1
	}
	return 0
}

//export dit_connect
func dit_connect(id *C.char) C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.RunProfile(C.GoString(id)) != nil {
		return -1
	}
	return 0
}

//export dit_connect_node
func dit_connect_node(node C.longlong) C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.Connect(int64(node), kernel.StartOptions{}) != nil {
		return -1
	}
	return 0
}

//export dit_connect_all
func dit_connect_all() C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.ConnectAll(kernel.StartOptions{}) != nil {
		return -1
	}
	return 0
}

//export dit_groups
func dit_groups() *C.char {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil {
		return C.CString("[]")
	}
	groups, err := a.Groups()
	if err != nil {
		return C.CString("[]")
	}
	raw, _ := json.Marshal(groups)
	return C.CString(string(raw))
}

//export dit_select_group_proxy
func dit_select_group_proxy(group, name *C.char) C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.SelectGroupProxy(C.GoString(group), C.GoString(name)) != nil {
		return -1
	}
	return 0
}

//export dit_unfix_group_proxy
func dit_unfix_group_proxy(group *C.char) C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.UnfixGroupProxy(C.GoString(group)) != nil {
		return -1
	}
	return 0
}

//export dit_connections
func dit_connections() *C.char {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil {
		return C.CString("[]")
	}
	conns, err := a.Connections()
	if err != nil {
		return C.CString("[]")
	}
	raw, _ := json.Marshal(conns)
	return C.CString(string(raw))
}

//export dit_close_connection
func dit_close_connection(id *C.char) C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.CloseConnection(C.GoString(id)) != nil {
		return -1
	}
	return 0
}

//export dit_close_all_connections
func dit_close_all_connections() C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.CloseAllConnections() != nil {
		return -1
	}
	return 0
}

//export dit_select_proxy
func dit_select_proxy(name *C.char) C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.SelectProxy(C.GoString(name)) != nil {
		return -1
	}
	return 0
}

//export dit_test_all_delays
func dit_test_all_delays() *C.char {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil {
		return C.CString("{}")
	}
	delays, err := a.TestAllDelays(context.Background())
	if err != nil {
		return C.CString("{}")
	}
	raw, _ := json.Marshal(delays)
	return C.CString(string(raw))
}

//export dit_test_proxy_delay
func dit_test_proxy_delay(name *C.char) C.longlong {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil {
		return -1
	}
	ms, err := a.TestProxyDelay(C.GoString(name))
	if err != nil {
		return -1
	}
	return C.longlong(ms)
}

//export dit_test_group_delay
func dit_test_group_delay(group *C.char) *C.char {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil {
		return C.CString("{}")
	}
	delays, err := a.TestGroupDelay(C.GoString(group))
	if err != nil {
		return C.CString("{}")
	}
	raw, _ := json.Marshal(delays)
	return C.CString(string(raw))
}

//export dit_set_mode
func dit_set_mode(mode *C.char) C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.SetRoutingMode(routing.Mode(C.GoString(mode))) != nil {
		return -1
	}
	return 0
}

//export dit_get_mode
func dit_get_mode() *C.char {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil {
		return C.CString("global")
	}
	return C.CString(string(a.RoutingMode()))
}

//export dit_logs
func dit_logs() *C.char {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil {
		return C.CString("[]")
	}
	raw, err := json.Marshal(a.Logs())
	if err != nil {
		return C.CString("[]")
	}
	return C.CString(string(raw))
}

//export dit_get_auto_update_hours
func dit_get_auto_update_hours() C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil {
		return 0
	}
	return C.int(a.AutoUpdateHours())
}

//export dit_set_auto_update_hours
func dit_set_auto_update_hours(hours C.int) C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.SetAutoUpdateHours(int(hours)) != nil {
		return -1
	}
	return 0
}

//export dit_get_mixed_port
func dit_get_mixed_port() C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil {
		return 2080
	}
	return C.int(a.MixedPort())
}

//export dit_set_mixed_port
func dit_set_mixed_port(port C.int) C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.SetMixedPort(int(port)) != nil {
		return -1
	}
	return 0
}

//export dit_get_setting
func dit_get_setting(key *C.char) *C.char {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil {
		return C.CString("")
	}
	val, ok := a.Pref(C.GoString(key))
	if !ok {
		return C.CString("")
	}
	return C.CString(val)
}

//export dit_set_setting
func dit_set_setting(key, value *C.char) C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.SetPref(C.GoString(key), C.GoString(value)) != nil {
		return -1
	}
	return 0
}

//export dit_get_tun
func dit_get_tun() C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a != nil && a.TUNEnabled() {
		return 1
	}
	return 0
}

//export dit_set_tun
func dit_set_tun(enabled C.int) C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.SetTUNEnabled(enabled != 0) != nil {
		return -1
	}
	return 0
}

//export dit_selected_node
func dit_selected_node() C.longlong {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil {
		return 0
	}
	return C.longlong(a.SelectedNode())
}

//export dit_set_selected_node
func dit_set_selected_node(node C.longlong) C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || a.SetSelectedNode(int64(node)) != nil {
		return -1
	}
	return 0
}

//export dit_delay
func dit_delay(node C.longlong) C.longlong {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil {
		return -1
	}
	ms, err := a.TestDelay(context.Background(), int64(node))
	if err != nil {
		return -1
	}
	return C.longlong(ms)
}

//export dit_traffic
func dit_traffic(upload, download *C.longlong) C.int {
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil || upload == nil || download == nil {
		return -1
	}
	stats, err := a.Traffic()
	if err != nil {
		return -1
	}
	*upload = C.longlong(stats.Upload)
	*download = C.longlong(stats.Download)
	return 0
}

func dispatch(raw string) (any, error) {
	var req struct {
		Op, Id, Source, Secret, Mode string
		Node                         int64
		Port                         int
	}
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		return nil, err
	}
	mu.Lock()
	a := instance
	mu.Unlock()
	if a == nil {
		return nil, errors.New("not initialized")
	}
	var err error
	switch req.Op {
	case "connect":
		return nil, a.Connect(req.Node, kernel.StartOptions{
			VPN:              false,
			ControllerPort:   req.Port,
			ControllerSecret: req.Secret,
		})
	case "subscription_details":
		return a.SubscriptionDetails()
	case "list":
	case "subscribe":
		_, err = a.Subscribe(req.Id, req.Source)
	case "import":
		_, err = a.ImportSubscription(req.Id, req.Source)
	case "refresh":
		_, err = a.RefreshSubscription(req.Id)
	case "remove":
		err = a.RemoveSubscription(req.Id)
	case "set_mode":
		if err = a.SetRoutingMode(routing.Mode(req.Mode)); err != nil {
			return nil, err
		}
		return string(a.RoutingMode()), nil
	case "delay":
		return a.TestDelay(context.Background(), req.Node)
	case "traffic":
		return a.Traffic()
	default:
		return nil, errors.New("invalid operation")
	}
	if err != nil {
		return nil, err
	}
	return a.ListNodes()
}

//export dit_request
func dit_request(input *C.char) *C.char {
	data, err := dispatch(C.GoString(input))
	reply := map[string]any{"data": data}
	if err != nil {
		reply["error"] = err.Error()
		if errors.Is(err, app.ErrReload) {
			reply["saved"] = true
		}
	}
	raw, _ := json.Marshal(reply)
	return C.CString(string(raw))
}

//export dit_free
func dit_free(ptr *C.char) { C.free(unsafe.Pointer(ptr)) }

func main() {}
