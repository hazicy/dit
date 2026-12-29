package storage

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestProfileMigrationPreservesSubscriptionSchedule(t *testing.T) {
	for _, tc := range []struct {
		name, schema, values string
		hours                int
		at                   int64
	}{
		{"before-scheduler", "id TEXT PRIMARY KEY, source TEXT", "'remote','https://example.org/sub'", 0, 0},
		{"with-scheduler", "id TEXT PRIMARY KEY, source TEXT, update_hours INTEGER NOT NULL DEFAULT 0, updated_at INTEGER NOT NULL DEFAULT 0", "'remote','https://example.org/sub',12,1700000000", 12, 1700000000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			raw, err := sql.Open("sqlite3", filepath.Join(root, "dit.sqlite3"))
			if err != nil {
				t.Fatal(err)
			}
			_, err = raw.Exec("CREATE TABLE subscriptions(" + tc.schema + "); INSERT INTO subscriptions VALUES (" + tc.values + ");")
			raw.Close()
			if err != nil {
				t.Fatal(err)
			}
			s, err := Open(root)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			details, err := s.SubscriptionDetails()
			if err != nil {
				t.Fatal(err)
			}
			detail := details["remote"]
			if detail.UpdateHours != tc.hours || detail.UpdatedAt != tc.at {
				t.Fatalf("migration lost refresh schedule: %+v", detail)
			}
			state, err := s.ProfileState()
			if err != nil {
				t.Fatal(err)
			}
			if state.ActiveID != "" || len(state.Profiles) != 1 || state.Profiles[0].Subscription != "remote" {
				t.Fatalf("invalid profile migration: %+v", state)
			}
		})
	}
}
