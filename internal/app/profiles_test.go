package app_test

import (
	"dit/internal/app"
	"dit/internal/kernel"
	"dit/internal/kernel/mihomo"
	"dit/internal/model"
	"dit/internal/routing"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

type profileKernel struct {
	stubKernel
	active     bool
	current    string
	reject     string
	selections map[string]string
}

func (k *profileKernel) Active() bool { return k.active }
func (k *profileKernel) CompileAll(nodes []model.Node, _ routing.Config, _ kernel.StartOptions) (string, error) {
	var names []string
	for _, n := range nodes {
		names = append(names, n.Name)
	}
	return strings.Join(names, ","), nil
}
func (k *profileKernel) InjectRuntime(raw string, _ routing.Config, _ kernel.StartOptions) (string, error) {
	return raw, nil
}
func (k *profileKernel) Start(cfg string, _ kernel.StartOptions) error {
	k.active = true
	k.current = cfg
	return nil
}
func (k *profileKernel) Stop() error { k.active = false; return nil }
func (k *profileKernel) Reload(cfg string, selections map[string]string) error {
	if k.reject != "" && strings.Contains(cfg, k.reject) {
		return errors.New("rejected configuration")
	}
	k.current, k.selections = cfg, selections
	return nil
}

func profileID(t *testing.T, a *app.App, source string) string {
	t.Helper()
	state, err := a.Profiles.State()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range state.Profiles {
		if p.Subscription == source {
			return p.ID
		}
	}
	t.Fatalf("missing profile for %q", source)
	return ""
}

func TestProfilesSwitchPersistAndRollback(t *testing.T) {
	root := t.TempDir()
	k := &profileKernel{}
	a, err := app.New(root, k)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	importFeed := func(id, name string) {
		t.Helper()
		if _, err := a.Subscriptions.ImportSubscription(id, "ss://YWVzLTEyOC1nY206dGVzdA==@127.0.0.1:24443#"+name); err != nil {
			t.Fatal(err)
		}
	}
	importFeed("one", "Alpha")
	importFeed("two", "Beta")
	if err := a.StartCore(kernel.StartOptions{}); err != nil {
		t.Fatal(err)
	}
	if k.current != "Alpha,Beta" {
		t.Fatalf("legacy config = %q", k.current)
	}
	if err := a.SelectProfile(profileID(t, a, "one")); err != nil {
		t.Fatal(err)
	}
	if k.current != "Alpha" {
		t.Fatalf("one config = %q", k.current)
	}
	if err := a.Proxies.SelectGroupProxy("PROXY", "Alpha"); err != nil {
		t.Fatal(err)
	}
	nodes, err := a.Subscriptions.ListNodes()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Proxies.SetSelectedNode(nodes[0].Id); err != nil {
		t.Fatal(err)
	}
	if err := a.Proxies.SetSelectedNode(nodes[1].Id); err == nil {
		t.Fatal("accepted selection outside profile")
	}
	if err := a.Subscriptions.RemoveSubscription("one"); err == nil {
		t.Fatal("removed active profile")
	}
	oldState, err := a.Profiles.State()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SelectProfile(profileID(t, a, "two")); err != nil {
		t.Fatal(err)
	}
	if err := a.Proxies.SelectGroupProxyScoped("PROXY", "Alpha", &oldState.Revision); err == nil {
		t.Fatal("accepted stale group selection")
	}
	if err := a.Proxies.SetSelectedNodeScoped(nodes[0].Id, &oldState.Revision); err == nil {
		t.Fatal("accepted stale node selection")
	}
	if k.current != "Beta" || len(k.selections) != 0 {
		t.Fatalf("two inherited one: %q %+v", k.current, k.selections)
	}
	if err := a.Proxies.SelectGroupProxy("PROXY", "Beta"); err != nil {
		t.Fatal(err)
	}
	if err := a.Proxies.SetSelectedNode(nodes[1].Id); err != nil {
		t.Fatal(err)
	}
	k.reject = "Alpha"
	if err := a.SelectProfile(profileID(t, a, "one")); err == nil {
		t.Fatal("accepted rejected config")
	}
	if id, err := a.ActiveProfile(); err != nil || id != profileID(t, a, "two") || k.current != "Beta" {
		t.Fatalf("rollback: %q %v %q", id, err, k.current)
	}
	k.reject = ""
	if err := a.SelectProfile("missing"); err == nil {
		t.Fatal("accepted unknown profile")
	}
	if err := a.SelectProfile(profileID(t, a, "one")); err != nil {
		t.Fatal(err)
	}
	if k.current != "Alpha" || k.selections["PROXY"] != "Alpha" {
		t.Fatalf("one not restored: %q %+v", k.current, k.selections)
	}
	importFeed("one", "Alpha")
	if a.Proxies.SelectedNode() == 0 || a.Proxies.SelectedNode() == nodes[0].Id {
		t.Fatal("selection not restored after refreshed row IDs")
	}
	importFeed("two", "BetaNew")
	if k.current != "Alpha" {
		t.Fatal("inactive profile changed runtime")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	k = &profileKernel{}
	a, err = app.New(root, k)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := a.ActiveProfile(); err != nil || id != profileID(t, a, "one") {
		t.Fatalf("persisted profile: %q %v", id, err)
	}
	if err := a.StartCore(kernel.StartOptions{}); err != nil {
		t.Fatal(err)
	}
	if k.current != "Alpha" {
		t.Fatalf("reopened config = %q", k.current)
	}
	if err := a.SelectProfile(""); err != nil {
		t.Fatal(err)
	}
	if k.current != "Alpha,BetaNew" {
		t.Fatalf("automatic config = %q", k.current)
	}
}

func TestProfilesSelectOfflineClashYAML(t *testing.T) {
	k := &profileKernel{}
	a, err := app.New(t.TempDir(), k)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	for _, id := range []string{"a", "b"} {
		yaml := "proxies:\n  - {name: " + id + ", type: ss, server: 127.0.0.1, port: 24443, cipher: aes-128-gcm, password: test}\nproxy-groups:\n  - {name: PROXY, type: select, proxies: [" + id + "]}\nrules: [MATCH,PROXY]\n"
		if _, err := a.Subscriptions.ImportSubscription(id, yaml); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.SelectProfile(profileID(t, a, "b")); err != nil {
		t.Fatal(err)
	}
	if k.active {
		t.Fatal("offline profile switch started kernel")
	}
	if err := a.StartCore(kernel.StartOptions{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(k.current, "name: b,") || strings.Contains(k.current, "name: a,") {
		t.Fatalf("wrong YAML: %s", k.current)
	}
}

// Exercise the actual embedded kernel in a fresh process because Mihomo's
// cache.db and tunnel are process-wide singletons.
func TestProfilesEmbeddedKernel(t *testing.T) {
	root := os.Getenv("DIT_TEST_PROFILES_ROOT")
	if root == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestProfilesEmbeddedKernel$")
		cmd.Env = append(os.Environ(), "DIT_TEST_PROFILES_ROOT="+t.TempDir())
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}
	a, err := app.New(root, mihomo.NewEmbeddedEngine(root))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	yaml := "proxies:\n  - {name: local, type: ss, server: 127.0.0.1, port: 24443, cipher: aes-128-gcm, password: test}\nproxy-groups:\n  - {name: pick, type: select, proxies: [DIRECT, REJECT]}\nrules: ['MATCH,pick']\n"
	for _, id := range []string{"first", "second"} {
		if _, err := a.Subscriptions.ImportSubscription(id, yaml); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.SelectProfile(profileID(t, a, "first")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Subscriptions.ImportSubscription("invalid", strings.ReplaceAll(yaml, "type: select", "type: invalid")); err != nil {
		t.Fatal(err)
	}
	if err := a.SelectProfile(profileID(t, a, "invalid")); err == nil {
		t.Fatal("offline switch accepted invalid group")
	}
	if id, err := a.ActiveProfile(); err != nil || id != profileID(t, a, "first") {
		t.Fatalf("offline validate changed active profile: %q %v", id, err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	if err := a.StartCore(kernel.StartOptions{MixedPort: port}); err != nil {
		t.Fatal(err)
	}
	selected := func(want string) {
		t.Helper()
		groups, err := a.Proxies.Groups()
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range groups {
			if g.Name == "pick" {
				if g.Now != want {
					t.Fatal(fmt.Sprintf("pick = %q, want %q", g.Now, want))
				}
				return
			}
		}
		t.Fatal("missing pick group")
	}
	if err := a.Proxies.SelectGroupProxy("pick", "REJECT"); err != nil {
		t.Fatal(err)
	}
	selected("REJECT")
	if err := a.SelectProfile(profileID(t, a, "second")); err != nil {
		t.Fatal(err)
	}
	selected("DIRECT")
	if err := a.SelectProfile(profileID(t, a, "first")); err != nil {
		t.Fatal(err)
	}
	selected("REJECT")
	if _, err := a.Subscriptions.ImportSubscription("invalid", strings.ReplaceAll(yaml, "type: select", "type: invalid")); err != nil {
		t.Fatal(err)
	}
	if err := a.SelectProfile(profileID(t, a, "invalid")); err == nil {
		t.Fatal("accepted invalid kernel configuration")
	}
	if active, err := a.ActiveProfile(); err != nil || active != profileID(t, a, "first") {
		t.Fatalf("active profile: %q %v", active, err)
	}
	selected("REJECT")
}

func TestProfilesProviderCacheIsolation(t *testing.T) {
	root := os.Getenv("DIT_TEST_PROFILES_PROVIDER_ROOT")
	if root == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestProfilesProviderCacheIsolation$")
		cmd.Env = append(os.Environ(), "DIT_TEST_PROFILES_PROVIDER_ROOT="+t.TempDir())
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := "Alpha"
		if r.URL.Path == "/b" {
			name = "Beta"
		}
		fmt.Fprintf(w, "proxies:\n  - {name: %s, type: ss, server: 127.0.0.1, port: 24443, cipher: aes-128-gcm, password: test}\n", name)
	}))
	defer server.Close()
	a, err := app.New(root, mihomo.NewEmbeddedEngine(root))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	for _, id := range []string{"a", "b"} {
		yaml := fmt.Sprintf("proxies:\n  - {name: static, type: ss, server: 127.0.0.1, port: 24443, cipher: aes-128-gcm, password: test}\nproxy-providers:\n  remote: {type: http, url: '%s/%s', path: './providers/shared.yaml', interval: 3600}\nproxy-groups:\n  - {name: pick, type: select, use: [remote]}\nrules: ['MATCH,pick']\n", server.URL, id)
		if _, err := a.Subscriptions.ImportSubscription(id, yaml); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.SelectProfile(profileID(t, a, "a")); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	if err := a.StartCore(kernel.StartOptions{MixedPort: port}); err != nil {
		t.Fatal(err)
	}
	check := func(name string) {
		t.Helper()
		groups, err := a.Proxies.Groups()
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range groups {
			if g.Name == "pick" {
				if len(g.Proxies) != 1 || g.Proxies[0] != name {
					t.Fatalf("want %s, got %+v", name, g.Proxies)
				}
				return
			}
		}
		t.Fatal("missing provider group")
	}
	check("Alpha")
	if err := a.SelectProfile(profileID(t, a, "b")); err != nil {
		t.Fatal(err)
	}
	check("Beta")
	if err := a.SelectProfile(profileID(t, a, "a")); err != nil {
		t.Fatal(err)
	}
	check("Alpha")
}
