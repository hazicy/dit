package routing

// Desktop proxy exceptions are independent of the kernel's routing mode.
// genbindings emits these lists so native code can restore proxy state even
// after the kernel has stopped.
func LoopbackExceptions() []string {
	return []string{"localhost", "127.0.0.0/8", "::1"}
}

func LANExceptions() []string {
	return []string{"*.local", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "fc00::/7", "fe80::/10"}
}
