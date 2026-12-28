package mihomo

import (
	"dit/internal/app"
	"dit/internal/kernel"
	"dit/internal/routing"
	"dit/internal/subscription"
	"strings"
	"testing"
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

func TestInvalidProfile(t *testing.T) {
	root := t.TempDir()
	a, err := app.New(root, NewEmbeddedEngine(root))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.ImportProfile("test", []byte(":::invalid")) == nil {
		t.Fatal("unchecked profile accepted")
	}
	names, err := a.ListProfiles()
	if err != nil || len(names) != 0 {
		t.Fatal("temporary profile leaked")
	}
}
