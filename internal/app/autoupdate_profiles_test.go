package app_test

import (
	"context"
	"database/sql"
	"dit/internal/app"
	"dit/internal/kernel"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestAutoUpdateInactiveProfile(t *testing.T) {
	const link = "ss://YWVzLTEyOC1nY206dGVzdA==@127.0.0.1:24443#"
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, link+"Beta")
		if calls.Add(1) > 1 {
			fmt.Fprintln(w, link+"BetaNew")
		}
	}))
	defer srv.Close()
	root := t.TempDir()
	k := &profileKernel{}
	a, err := app.New(root, k)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if _, err = a.Subscriptions.ImportSubscription("one", link+"Alpha"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Subscriptions.Subscribe("two", srv.URL); err != nil {
		t.Fatal(err)
	}
	if err = a.Subscriptions.SetSubscriptionUpdateHours("two", 6); err != nil {
		t.Fatal(err)
	}
	idA, idB := profileID(t, a, "one"), profileID(t, a, "two")
	if err = a.SelectProfile(idB); err != nil {
		t.Fatal(err)
	}
	if err = a.StartCore(kernel.StartOptions{}); err != nil {
		t.Fatal(err)
	}
	if err = a.Proxies.SelectGroupProxy("PROXY", "Beta"); err != nil {
		t.Fatal(err)
	}
	nodes, err := a.Subscriptions.ListNodes()
	if err != nil {
		t.Fatal(err)
	}
	var bOld int64
	for _, n := range nodes {
		if n.Subscription == "two" {
			bOld = n.Id
		}
	}
	if err = a.Proxies.SetSelectedNode(bOld); err != nil {
		t.Fatal(err)
	}
	if err = a.SelectProfile(idA); err != nil {
		t.Fatal(err)
	}
	if err = a.Proxies.SelectGroupProxy("PROXY", "Alpha"); err != nil {
		t.Fatal(err)
	}
	for _, n := range nodes {
		if n.Subscription == "one" {
			if err = a.Proxies.SetSelectedNode(n.Id); err != nil {
				t.Fatal(err)
			}
		}
	}
	before, err := a.Profiles.State()
	if err != nil {
		t.Fatal(err)
	}
	aNode := a.Proxies.SelectedNode()
	// Age the remote subscription without waiting for an hour to pass.
	db, err := sql.Open("sqlite3", filepath.Join(root, "dit.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("UPDATE subscriptions SET updated_at=0 WHERE id='two'")
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	app.RefreshDueSubscriptionsForTest(a.Subscriptions, context.Background())
	after, err := a.Profiles.State()
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || after.ActiveID != idA || after.Revision != before.Revision || k.current != "Alpha" || a.Proxies.SelectedNode() != aNode || aNode == 0 {
		t.Fatalf("inactive refresh affected active profile: calls=%d before=%+v after=%+v config=%q node=%d", calls.Load(), before, after, k.current, a.Proxies.SelectedNode())
	}
	details, err := a.Subscriptions.SubscriptionDetails()
	if err != nil {
		t.Fatal(err)
	}
	if details["two"].UpdateHours != 6 || details["two"].UpdatedAt <= 0 || profileID(t, a, "two") != idB {
		t.Fatalf("refresh lost metadata or identity: %+v", details["two"])
	}
	if err = a.SelectProfile(idB); err != nil {
		t.Fatal(err)
	}
	if k.current != "Beta,BetaNew" || k.selections["PROXY"] != "Beta" || a.Proxies.SelectedNode() == 0 || a.Proxies.SelectedNode() == bOld {
		t.Fatalf("refreshed B did not restore its selection: config=%q selections=%v node=%d", k.current, k.selections, a.Proxies.SelectedNode())
	}
}
