package storage

import (
	"dit/internal/subscription"
	"encoding/hex"
	"testing"
)

func TestProfileMigrationAndRevision(t *testing.T) {
	root := t.TempDir()
	db, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := subscription.Parse(ss)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b"} {
		if _, err := db.ReplaceSubscription(id, "", nodes); err != nil {
			t.Fatal(err)
		}
	}
	// Simulate the pre-Profile-table draft with a selected subscription and
	// its stored group/node choices. Existing main installations simply have no
	// active_profile key and retain automatic mode.
	if _, err := db.db.Exec("DROP TABLE runtime_profile; DROP TABLE profiles;"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetSetting("active_profile", "a"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetSetting("profile-group:61:PROXY", "local"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetSetting("profile-node:61", "local"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { db.Close() }()
	state, err := db.ProfileState()
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Profiles) != 2 || state.ActiveSubscription != "a" || state.ActiveID == "" || state.ActiveID == "a" {
		t.Fatalf("migration: %+v", state)
	}
	aID := state.ActiveID
	bID := state.Profiles[1].ID
	prefix := hex.EncodeToString([]byte(aID))
	for _, key := range []string{"profile-node:" + prefix, "profile-group:" + prefix + ":PROXY"} {
		val, ok, err := db.GetSetting(key)
		if err != nil || !ok || val != "local" {
			t.Fatalf("missing migrated %s: %q %v", key, val, err)
		}
	}
	if _, ok, _ := db.GetSetting("active_profile"); ok {
		t.Fatal("legacy selector retained")
	}
	if err := db.CommitProfile(bID, state.Revision); err != nil {
		t.Fatal(err)
	}
	if err := db.CommitProfile(aID, state.Revision); err == nil {
		t.Fatal("stale compare-and-swap succeeded")
	}
	if err := db.RemoveSubscription("b"); err == nil {
		t.Fatal("database allowed deleting active profile")
	}
	if err := db.RemoveSubscription("a"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := db.GetSetting("profile-node:" + prefix); ok {
		t.Fatal("deleted profile selection survived")
	}
	if _, err := db.ReplaceSubscription("b", "", nodes); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	after, err := db.ProfileState()
	if err != nil || after.ActiveID != bID || after.Revision != state.Revision+1 || len(after.Profiles) != 1 {
		t.Fatalf("restart/refresh: %+v %v", after, err)
	}
}
