package storage

import (
	"dit/internal/subscription"
	"testing"
)

const trojan = "trojan://pass%40word@example.org:443?sni=example.org#%E9%A6%99%E6%B8%AF"
const vless = "vless://11111111-2222-3333-4444-555555555555@[::1]:443?security=tls&type=ws&path=%2Fproxy&host=example.org"
const ss = "ss://YWVzLTEyOC1nY206dGVzdA==@127.0.0.1:24443#local"

func TestSubscriptionDetails(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	nodes, err := subscription.Parse(trojan)
	if err != nil {
		t.Fatal(err)
	}
	const source = "https://example.org/sub"
	const info = "upload=100; download=200; total=1000; expire=2000000000"
	if _, err = db.ReplaceWithInfo("demo", source, nodes, info, ""); err != nil {
		t.Fatal(err)
	}
	details, err := db.SubscriptionDetails()
	if err != nil || details["demo"].Source != source || details["demo"].Info != info {
		t.Fatalf("unexpected remote details %v: %v", details, err)
	}
	if err = db.SetSubscriptionUpdateHours("demo", 6); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ReplaceWithInfo("demo", source, nodes, info, "profile"); err != nil {
		t.Fatal(err)
	}
	if rows, err := db.SubscriptionDetails(); err != nil || rows["demo"].UpdateHours != 6 {
		t.Fatal(rows, err)
	}
	if body, err := db.ActiveClashYAML(); err != nil || body != "profile" {
		t.Fatal(body, err)
	}
	if _, err = db.ReplaceSubscription("demo", "", nodes); err != nil {
		t.Fatal(err)
	}
	details, err = db.SubscriptionDetails()
	local := details["demo"]
	if err != nil || local.UpdatedAt == 0 || local.Source != "" || local.Info != "" || local.UpdateHours != 0 {
		t.Fatal("invalid local metadata", details, err)
	}
	if body, err := db.ActiveClashYAML(); err != nil || body != "" {
		t.Fatal("stale profile", body, err)
	}
}

func TestStoreLifecycle(t *testing.T) {
	root := t.TempDir()
	db, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := subscription.Parse(trojan)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ReplaceSubscription("office", "https://example.org", nodes); err != nil {
		t.Fatal(err)
	}
	db.Close()

	db, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	before, err := db.ListNodes()
	if err != nil || len(before) != 1 {
		t.Fatal(err)
	}
	id := before[0].Id
	node, err := db.GetNode(id)
	if err != nil || node.Password != "pass@word" {
		t.Fatal("failed to read node", err)
	}

	vlessNodes, err := subscription.Parse(vless)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ReplaceSubscription("office", "", vlessNodes); err != nil {
		t.Fatal(err)
	}
	if _, err = db.GetNode(id); err == nil {
		t.Fatal("stale node still accessible")
	}
	if _, err = db.SubscriptionSource("office"); err == nil {
		t.Fatal("remote source retained after local import")
	}
	if err = db.RemoveSubscription("office"); err != nil {
		t.Fatal(err)
	}
	if items, err := db.ListNodes(); err != nil || len(items) != 0 {
		t.Fatal("cascade delete failed", err)
	}
}

func TestStoreRollback(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ssNodes, err := subscription.Parse(ss)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ReplaceSubscription("demo", "", ssNodes); err != nil {
		t.Fatal(err)
	}
	if _, err = db.db.Exec("CREATE TRIGGER fail BEFORE INSERT ON nodes BEGIN SELECT RAISE(ABORT, 'fail'); END"); err != nil {
		t.Fatal(err)
	}
	vlessNodes, _ := subscription.Parse(vless)
	if _, err = db.ReplaceSubscription("demo", "", vlessNodes); err == nil {
		t.Fatal("expected trigger failure")
	}
	items, err := db.ListNodes()
	if err != nil || len(items) != 1 || items[0].Protocol != "ss" {
		t.Fatal("lost original node on rollback", err)
	}
}

func TestSelections(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, member := range []string{"A", "B", ""} {
		if err := db.SetSelection("region", member); err != nil {
			t.Fatal(err)
		}
		got, err := db.Selections()
		if err != nil || got["region"] != member || member == "" && len(got) != 0 {
			t.Fatal(got, err)
		}
	}
}
