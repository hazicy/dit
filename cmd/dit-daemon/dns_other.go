//go:build !darwin && !windows

package main

type dnsGuard struct{}

func (g *dnsGuard) Apply(string) {}
func (g *dnsGuard) Restore()     {}
