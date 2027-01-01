package main

import "C"
import (
	"dit/internal/kernel"
	"dit/internal/kernel/mihomo"
	"dit/internal/kernel/remote"
)

//export dit_use_service
func dit_use_service(enabled C.int) *C.char {
	mu.Lock()
	defer mu.Unlock()
	if instance == nil {
		return C.CString("dit 未初始化")
	}
	var engine kernel.Kernel = mihomo.NewEmbeddedEngine(home)
	if enabled != 0 {
		engine = remote.New(engine, remote.DialService)
	}
	if err := instance.ReplaceKernel(engine); err != nil {
		return C.CString(err.Error())
	}
	return nil
}
