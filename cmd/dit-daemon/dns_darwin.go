//go:build darwin

package main

import (
	"os/exec"
	"strings"
	"sync"
)

// dnsGuard redirects macOS network service DNS to the TUN virtual DNS address
// while TUN is active so LAN router DNS queries are hijacked by Mihomo instead
// of bypassing utun, and restores the original DNS settings when TUN stops.
type dnsGuard struct {
	mu    sync.Mutex
	saved map[string][]string
}

func (g *dnsGuard) Apply(dnsIP string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.saved) > 0 {
		return
	}
	services := activeNetworkServices()
	if len(services) == 0 {
		return
	}
	saved := make(map[string][]string, len(services))
	for _, svc := range services {
		orig := getDNSServers(svc)
		if err := setDNSServers(svc, []string{dnsIP}); err == nil {
			saved[svc] = orig
		}
	}
	if len(saved) > 0 {
		g.saved = saved
		flushSystemDNS()
	}
}

func (g *dnsGuard) Restore() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.saved) == 0 {
		return
	}
	for svc, orig := range g.saved {
		_ = setDNSServers(svc, orig)
	}
	g.saved = nil
	flushSystemDNS()
}

func activeNetworkServices() []string {
	out, err := exec.Command("/usr/sbin/networksetup", "-listallnetworkservices").Output()
	if err != nil {
		return nil
	}
	var services []string
	for i, line := range strings.Split(string(out), "\n") {
		if i == 0 {
			continue // skip "An asterisk (*) denotes that a network service is disabled."
		}
		svc := strings.TrimSpace(line)
		if svc == "" || strings.HasPrefix(svc, "*") {
			continue
		}
		services = append(services, svc)
	}
	return services
}

func getDNSServers(service string) []string {
	out, err := exec.Command("/usr/sbin/networksetup", "-getdnsservers", service).Output()
	if err != nil {
		return []string{"Empty"}
	}
	text := strings.TrimSpace(string(out))
	if text == "" || strings.Contains(text, "There aren't any DNS Servers") {
		return []string{"Empty"}
	}
	var servers []string
	for _, line := range strings.Split(text, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			servers = append(servers, s)
		}
	}
	if len(servers) == 0 {
		return []string{"Empty"}
	}
	return servers
}

func setDNSServers(service string, servers []string) error {
	args := append([]string{"-setdnsservers", service}, servers...)
	return exec.Command("/usr/sbin/networksetup", args...).Run()
}

func flushSystemDNS() {
	_ = exec.Command("/usr/bin/dscacheutil", "-flushcache").Run()
	_ = exec.Command("/usr/bin/killall", "-HUP", "mDNSResponder").Run()
}
