package main

// #include <stdlib.h>
import "C"
import (
	"dit/internal/app"
	"dit/internal/bridge"
	"dit/internal/kernel/mihomo"
	"sync"
	"unsafe"
)

var (
	mu       sync.RWMutex
	home     string
	instance *app.App
)

//export dit_init
func dit_init(root *C.char) C.int {
	mu.Lock()
	defer mu.Unlock()
	path := C.GoString(root)
	if instance != nil || path == "" {
		return -1
	}
	a, err := app.New(path, mihomo.NewEmbeddedEngine(path))
	if err != nil {
		return -1
	}
	instance, home = a, path
	return 0
}

//export dit_shutdown
func dit_shutdown() C.int {
	mu.Lock()
	defer mu.Unlock()
	a := instance
	instance, home = nil, ""
	if a != nil && a.Close() != nil {
		return -1
	}
	return 0
}

//export dit_request
func dit_request(input *C.char) *C.char {
	mu.RLock()
	defer mu.RUnlock()
	return C.CString(bridge.Call(instance, C.GoString(input)))
}

//export dit_free
func dit_free(ptr *C.char) { C.free(unsafe.Pointer(ptr)) }

func main() {}
