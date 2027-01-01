package app

import (
	"context"
	"dit/internal/kernel"
	"dit/internal/kernel/mihomo"
	"dit/internal/kernel/remote"
	"dit/internal/model"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestUsageDeltas(t *testing.T) {
	var m meter
	c := model.Connection{ID: "a", Process: "browser", Chains: []string{"node", "pool"}, Download: 20}
	for _, sample := range []struct {
		day   string
		bytes int64
	}{{"2026-12-31", 20}, {"2026-12-31", 20}, {"2027-01-01", 31}, {"2027-01-01", 4}} {
		c.Download = sample.bytes
		m.record(sample.day, model.TrafficStats{Download: c.Download}, []model.Connection{c})
	}
	for dim, name := range map[string]string{"total": "", "process": "browser", "group": "pool", "node": "node"} {
		for day, want := range map[string]int64{"2026-12-31": 20, "2027-01-01": 15} {
			if got := m.pending[model.UsageKey{Day: day, Dimension: dim, Name: name}].Download; got != want {
				t.Fatalf("%s %s: %d, want %d", dim, day, got, want)
			}
		}
	}
}

// Run in a child because the embedded kernel holds a process-wide database handle.
func TestRuntimeLoopback(t *testing.T) {
	root := os.Getenv("DIT_LOOPBACK_ROOT")
	if root == "" {
		for _, transport := range []string{"local", "rpc"} {
			t.Run(transport, func(t *testing.T) {
				cmd := exec.Command(os.Args[0], "-test.run=^TestRuntimeLoopback$", "-test.timeout=30s")
				cmd.Env = append(os.Environ(), "DIT_LOOPBACK_ROOT="+t.TempDir(), "DIT_TEST_TRANSPORT="+transport)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
			})
		}
		return
	}
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, strings.Repeat("x", 16384)) }))
	defer origin.Close()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	proxy, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	tr := &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}
	client := &http.Client{Transport: tr, Timeout: 4 * time.Second}
	profile := fmt.Sprintf("mixed-port: %d\nmode: rule\nrules: ['MATCH,DIRECT']\n", port)
	open := func() *App {
		var engine kernel.Kernel = mihomo.NewEmbeddedEngine(root)
		if os.Getenv("DIT_TEST_TRANSPORT") == "rpc" {
			engine = remote.New(engine, func(context.Context) (net.Conn, error) {
				client, server := net.Pipe()
				go remote.Serve(server, mihomo.NewEmbeddedEngine(root))
				return client, nil
			})
		}
		a, err := New(root, engine)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.startKernel(profile, kernel.StartOptions{MixedPort: port}); err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := open()
	off := false
	for _, p := range []model.Overrides{{Log: "warning"}, {TCP: &off}, {MTU: 1450}} {
		if _, err := a.ApplySettings(p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.ApplySettings(model.Overrides{MTU: 50}); err == nil {
		t.Fatal("invalid MTU accepted")
	}
	for i := 0; i < 2; i++ {
		if i == 1 {
			if err := a.kernel.Reload(profile, nil); err != nil {
				t.Fatal(err)
			}
		}
		resp, err := client.Get(origin.URL)
		if err != nil {
			t.Fatal(err)
		}
		n, err := io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if err != nil || n != 16384 || resp.StatusCode != 200 {
			t.Fatalf("exchange: %d, %d, %v", n, resp.StatusCode, err)
		}
	}
	if _, err := a.Traffic.Live(); err != nil {
		t.Fatal(err)
	}
	stats, err := a.Monitor.Traffic()
	if err != nil || stats.Download < 32768 {
		t.Fatalf("proxy counters %+v %v", stats, err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	a = open()
	defer a.Close()
	state, err := a.Settings.Inspect()
	if err != nil || state.MTU != 1450 || state.TCP || state.Log != "warning" {
		t.Fatalf("restore: %+v %v", state, err)
	}
	a.Traffic.sample(true)
	usage, err := a.Traffic.usage(time.Now().AddDate(0, 0, -1), time.Now().AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, item := range usage {
		if item.Dimension == "total" {
			total += item.Download
		}
	}
	if total != stats.Download {
		t.Fatalf("history: %d, want %d", total, stats.Download)
	}
}

func TestHistoryQuery(t *testing.T) {
	a, err := New(t.TempDir(), mihomo.NewEmbeddedEngine(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	batch := map[model.UsageKey]model.Bytes{}
	for _, day := range []string{"2026-01-31", "2026-02-01", "2026-02-28", "2026-03-01"} {
		for i := 0; i < 43; i++ {
			batch[model.UsageKey{Day: day, Dimension: "node", Name: fmt.Sprint(i)}] = model.Bytes{Download: 100}
		}
	}
	if err := a.store.AddUsage(batch); err != nil {
		t.Fatal(err)
	}

	month, err := a.Traffic.History("2026-02")
	if err != nil || len(month) != 43 {
		t.Fatal(err, len(month))
	}
	for _, v := range month {
		if v.Download != 200 {
			t.Fatal(v)
		}
	}
	if _, err := a.Traffic.History("2026-02-29"); err == nil {
		t.Fatal("accepted invalid date")
	}
}
