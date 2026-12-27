package mihomo

import (
	"context"
	"dit/internal/app"
	"dit/internal/kernel"
	"dit/internal/routing"
	"dit/internal/subscription"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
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
	a, err := app.New(root, NewProcessEngine("dit-nonexistent-binary", root))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.ImportProfile("test", []byte("{}")) == nil {
		t.Fatal("unchecked profile accepted")
	}
	names, err := a.ListProfiles()
	if err != nil || len(names) != 0 {
		t.Fatal("temporary profile leaked")
	}
}

func TestProcessEngine(t *testing.T) {
	bin := os.Getenv("DIT_ENGINE")
	if bin == "" {
		t.Skip("set DIT_ENGINE for real mihomo")
	}
	root := t.TempDir()
	a, err := app.New(root, NewProcessEngine(bin, root))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	if _, err = a.ImportSubscription("home", "trojan://test@127.0.0.1:443"); err != nil {
		t.Fatal(err)
	}
	cfg, err := a.CompileConfig(1, kernel.StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err = a.ImportProfile("home", []byte(cfg)); err != nil {
		t.Fatal(err)
	}
	if a.ImportProfile("home", []byte(cfg)) == nil {
		t.Fatal("overwrote profile")
	}
	if err = a.RunProfile("home"); err != nil {
		t.Fatal(err)
	}
	if !a.Active() || a.Connect(1, kernel.StartOptions{}) == nil {
		t.Fatal("expected a single active process")
	}
	if err = a.Disconnect(); err != nil || a.Active() {
		t.Fatal("did not stop", err)
	}
}

func sparePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func TestRoundTrip(t *testing.T) {
	bin := os.Getenv("DIT_ENGINE")
	if bin == "" {
		t.Skip("set DIT_ENGINE for real mihomo")
	}
	root := t.TempDir()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/dit" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, "dit-response")
	}))
	defer origin.Close()

	server := NewProcessEngine(bin, root)
	ssPort := sparePort(t)
	serverCfg := fmt.Sprintf(`mode: direct
log-level: info
listeners:
  - name: ss-in
    type: shadowsocks
    port: %d
    listen: 127.0.0.1
    cipher: aes-128-gcm
    password: test
`, ssPort)
	if err := server.Start(serverCfg, kernel.StartOptions{}); err != nil {
		t.Fatal(err)
	}
	defer server.Stop()

	a, err := app.New(root, NewProcessEngine(bin, root))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	if _, err = a.ImportSubscription("test", fmt.Sprintf("ss://YWVzLTEyOC1nY206dGVzdA==@127.0.0.1:%d", ssPort)); err != nil {
		t.Fatal(err)
	}
	mixedPort := sparePort(t)
	if err = a.Connect(1, kernel.StartOptions{MixedPort: mixedPort}); err != nil {
		t.Fatal(err)
	}

	proxy, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", mixedPort))
	httpClient := http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		if !a.Active() || !server.Active() {
			t.Fatal("mihomo exited during startup")
		}
		req, _ := http.NewRequestWithContext(ctx, "GET", origin.URL+"/dit", nil)
		resp, err := httpClient.Do(req)
		if err == nil {
			data, e := io.ReadAll(resp.Body)
			resp.Body.Close()
			if e == nil && string(data) == "dit-response" {
				return
			}
		}
		if ctx.Err() != nil {
			t.Fatalf("loopback timed out: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
