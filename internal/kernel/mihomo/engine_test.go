package mihomo

import (
	"dit/internal/kernel"
	"dit/internal/model"
	"dit/internal/routing"
	"dit/internal/subscription"
	"os"
	"os/exec"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestCompile(t *testing.T) {
	nodes, err := subscription.Parse("trojan://pass%40word@example.org:443?sni=example.org#%E9%A6%99%E6%B8%AF")
	if err != nil {
		t.Fatal(err)
	}
	for _, vpn := range []bool{true, false} {
		raw, err := Compile(nodes[0], routing.Default(), kernel.StartOptions{VPN: vpn, TunFD: 12})
		if err != nil {
			t.Fatal("compile failed:", err)
		}
		if strings.Contains(raw, "gvisor") != vpn || strings.Contains(raw, "mixed-port") == vpn {
			t.Fatalf("unexpected compiled config for vpn=%v:\n%s", vpn, raw)
		}
	}
}

func TestReloadPreservesSession(t *testing.T) {
	// Mihomo owns a process-wide cache.db handle and singleton tunnel.
	root := os.Getenv("DIT_TEST_CORE_ROOT")
	if root == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestReloadPreservesSession$")
		cmd.Env = append(os.Environ(), "DIT_TEST_CORE_ROOT="+t.TempDir())
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}
	e := NewEmbeddedEngine(root)
	const raw = "mode: rule\nproxy-groups:\n  - {name: pick, type: select, proxies: [DIRECT, REJECT]}\nrules: ['MATCH,pick']\n"
	if err := e.Start(raw, kernel.StartOptions{}); err != nil {
		t.Fatal(err)
	}
	defer e.Stop()
	done := e.Done()
	if err := e.Reload("rules: [", nil); err == nil {
		t.Fatal("accepted invalid YAML")
	}
	if err := e.SelectProxy("pick", "REJECT"); err != nil {
		t.Fatal(err)
	}
	rulesBefore, _ := e.Rules()
	change := model.RuleChange{Index: 0, Generation: rulesBefore[0].Generation, Disabled: true}
	if err := e.SetRule(change); err != nil {
		t.Fatal(err)
	}
	enabled := true
	opts := model.Overrides{Stack: "gvisor", MTU: 1450, Servers: []string{"1.1.1.1", "9.9.9.9"}}
	if err := e.Configure(opts); err != nil {
		t.Fatal(err)
	}
	opts.Sniffer = &enabled
	if err := e.Configure(opts); err != nil {
		t.Fatal(err)
	}
	status, err := e.Inspect()
	if err != nil || status.MTU != 1450 || status.Servers != 2 {
		t.Fatalf("settings lost: %+v %v", status, err)
	}
	if _, err := e.Resolve("127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := e.SetRule(change); err == nil {
		t.Fatal("accepted stale rule")
	}
	changed, _ := e.Rules()
	if !changed[0].Disabled {
		t.Fatal("lost rule")
	}
	groups, err := e.Groups()
	if err != nil || len(groups) != 1 || groups[0].Now != "REJECT" {
		t.Fatalf("selection lost: %v %v", groups, err)
	}
	if err := e.Reload("rules: ['MATCH,DIRECT']", nil); err != nil {
		t.Fatal(err)
	}
	rules, err := e.Rules()
	if err != nil || len(rules) != 1 || rules[0].Proxy != "DIRECT" || done != e.Done() {
		t.Fatalf("reload: %v %v", rules, err)
	}
}

func TestOverlayInheritsProfileAndProtectsVPN(t *testing.T) {
	const raw = "dns: {enable: true, ipv6: true, nameserver: [1.1.1.1]}\ntun: {enable: true, stack: gvisor, mtu: 1400, file-descriptor: 9}\n"
	off := false
	for _, vpn := range []bool{true, false} {
		merged, err := overlay(raw, model.Overrides{DNS: &off, Stack: "mixed", MTU: 1500}, vpn)
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			DNS struct {
				Enable     bool
				IPv6       bool
				NameServer []string
			}
			Tun struct {
				Stack string
				MTU   int
				FD    int `yaml:"file-descriptor"`
			}
		}
		if err := yaml.Unmarshal([]byte(merged), &cfg); err != nil {
			t.Fatal(err)
		}
		if cfg.DNS.Enable || !cfg.DNS.IPv6 || len(cfg.DNS.NameServer) != 1 || cfg.Tun.FD != 9 {
			t.Fatal(merged)
		}
		if vpn && (cfg.Tun.Stack != "gvisor" || cfg.Tun.MTU != 1400) {
			t.Fatal(merged)
		}
		if !vpn && (cfg.Tun.Stack != "mixed" || cfg.Tun.MTU != 1500) {
			t.Fatal(merged)
		}
	}
}

func TestProfileProviderCachePaths(t *testing.T) {
	raw := "proxy-providers:\n  remote: {type: http, url: 'https://example.invalid/p', path: './shared.yaml'}\n  file: {type: file, path: './local.yaml'}\nrule-providers:\n  remote: {type: http, url: 'https://example.invalid/r', path: './shared.yaml', behavior: domain}\n"
	pathFor := func(profile, kind, name string) string {
		t.Helper()
		cfg, err := InjectRuntime(raw, routing.Default(), kernel.StartOptions{ProfileID: profile})
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := yaml.Unmarshal([]byte(cfg), &doc); err != nil {
			t.Fatal(err)
		}
		return doc[kind].(map[string]any)[name].(map[string]any)["path"].(string)
	}
	for _, kind := range []string{"proxy-providers", "rule-providers"} {
		a := pathFor("p-one", kind, "remote")
		b := pathFor("p-two", kind, "remote")
		if a == b || a != pathFor("p-one", kind, "remote") || !strings.HasPrefix(a, "profiles/p-one/") {
			t.Fatalf("not isolated and stable: %s %s", a, b)
		}
	}
	if pathFor("p-one", "proxy-providers", "file") != "./local.yaml" {
		t.Fatal("local provider path changed")
	}
	if pathFor("", "proxy-providers", "remote") != "./shared.yaml" {
		t.Fatal("automatic mode changed")
	}
}
