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
	mu       sync.Mutex
	instance *app.App
)

func currentApp() *app.App {
	mu.Lock()
	defer mu.Unlock()
	return instance
}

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

//export dit_shutdown
func dit_shutdown() C.int {
	mu.Lock()
	a := instance
	instance = nil
	mu.Unlock()
	if a != nil && a.Close() != nil {
		return -1
	}
	return 0
}

//export dit_request
func dit_request(input *C.char) *C.char {
	return C.CString(bridge.Call(currentApp(), C.GoString(input)))
}

//export dit_free
func dit_free(ptr *C.char) { C.free(unsafe.Pointer(ptr)) }

func main() {}
