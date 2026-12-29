package storage

import (
	"database/sql"
	"dit/internal/model"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// Store persists subscriptions and kernel-independent nodes in SQLite.
type Store struct {
	db *sql.DB
}

func Open(root string) (*Store, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", filepath.Join(root, "dit.sqlite3")+"?_foreign_keys=on&_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(
		"CREATE TABLE IF NOT EXISTS subscriptions(id TEXT PRIMARY KEY, source TEXT, update_hours INTEGER NOT NULL DEFAULT 0, updated_at INTEGER NOT NULL DEFAULT 0);" +
			"CREATE TABLE IF NOT EXISTS nodes(id INTEGER PRIMARY KEY AUTOINCREMENT, subscription TEXT NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE, name TEXT NOT NULL, protocol TEXT NOT NULL, spec TEXT NOT NULL);" +
			"CREATE INDEX IF NOT EXISTS by_subscription ON nodes(subscription);" +
			`CREATE TABLE IF NOT EXISTS traffic(day TEXT, dimension TEXT,name TEXT,up INTEGER NOT NULL,down INTEGER NOT NULL,PRIMARY KEY(day,dimension,name)) WITHOUT ROWID;` +
			"CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY, value TEXT NOT NULL);",
	)
	if err != nil {
		db.Close()
		return nil, err
	}
	_, _ = db.Exec("ALTER TABLE subscriptions ADD COLUMN update_hours INTEGER NOT NULL DEFAULT 0")
	_, _ = db.Exec("ALTER TABLE subscriptions ADD COLUMN updated_at INTEGER NOT NULL DEFAULT 0")
	store := &Store{db: db}
	if err := store.initProfiles(); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) SubscriptionSource(id string) (string, error) {
	var url string
	err := s.db.QueryRow("SELECT source FROM subscriptions WHERE id=? AND source IS NOT NULL", id).Scan(&url)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errors.New("no remote subscription")
	}
	return url, err
}

type RemoteSubscription struct {
	Source      string
	Info        string
	UpdateHours int
	UpdatedAt   int64
}

func (s *Store) SubscriptionDetails() (map[string]RemoteSubscription, error) {
	rows, err := s.db.Query("SELECT id, source, COALESCE(value,''), update_hours, updated_at FROM subscriptions LEFT JOIN settings ON key='usage:'||id WHERE source IS NOT NULL")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]RemoteSubscription)
	for rows.Next() {
		var id, source, info string
		var updateHours int
		var updatedAt int64
		if err := rows.Scan(&id, &source, &info, &updateHours, &updatedAt); err != nil {
			return nil, err
		}
		result[id] = RemoteSubscription{
			Source:      source,
			Info:        info,
			UpdateHours: updateHours,
			UpdatedAt:   updatedAt,
		}
	}
	return result, rows.Err()
}

func (s *Store) SetSubscriptionUpdateHours(id string, hours int) error {
	if !model.ValidID(id) {
		return errors.New("invalid subscription id")
	}
	res, err := s.db.Exec("UPDATE subscriptions SET update_hours=? WHERE id=? AND source IS NOT NULL", hours, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("no remote subscription")
	}
	return nil
}

func (s *Store) ReplaceSubscription(id, source string, nodes []model.Node) (int, error) {
	return s.ReplaceWithInfo(id, source, nodes, "", "")
}

func (s *Store) ReplaceWithInfo(id, source string, nodes []model.Node, info, yaml string) (int, error) {
	if !model.ValidID(id) {
		return 0, errors.New("invalid subscription id")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	_, err = tx.Exec(
		"INSERT INTO subscriptions(id,source,updated_at) VALUES (?,NULLIF(?,''),?) ON CONFLICT(id) DO UPDATE SET source=excluded.source, updated_at=excluded.updated_at",
		id, source, now,
	)
	if err != nil {
		return 0, err
	}
	if err = ensureDefaultProfile(tx, id); err != nil {
		return 0, err
	}
	if _, err = tx.Exec("DELETE FROM nodes WHERE subscription=?", id); err != nil {
		return 0, err
	}
	stmt, err := tx.Prepare("INSERT INTO nodes(subscription,name,protocol,spec) VALUES (?,?,?,?)")
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	for _, n := range nodes {
		raw, err := json.Marshal(n)
		if err != nil {
			return 0, err
		}
		if _, err = stmt.Exec(id, n.Name, string(n.Protocol), string(raw)); err != nil {
			return 0, err
		}
	}
	for key, value := range map[string]string{"usage:" + id: info, "clash_yaml:" + id: yaml} {
		if value == "" {
			_, err = tx.Exec("DELETE FROM settings WHERE key=?", key)
		} else {
			_, err = tx.Exec("INSERT INTO settings(key,value) VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value)
		}
		if err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(nodes), nil
}

func (s *Store) RemoveSubscription(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Remove scoped state before the FK cascades the profile rows.
	if _, err := tx.Exec(`DELETE FROM settings WHERE EXISTS (SELECT 1 FROM profiles p WHERE p.subscription_id=? AND
		(settings.key='profile-node:'||lower(hex(p.id)) OR settings.key LIKE 'profile-group:'||lower(hex(p.id))||':%'))`, id); err != nil {
		return err
	}
	r, err := tx.Exec("DELETE FROM subscriptions WHERE id=?", id)
	if err != nil {
		return err
	}
	if count, _ := r.RowsAffected(); count != 1 {
		return errors.New("unknown subscription")
	}
	if _, err := tx.Exec("DELETE FROM settings WHERE key IN (?,?,?)", "usage:"+id, "clash_yaml:"+id, "pref:sub_updated:"+id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListNodes() ([]model.NodeSummary, error) {
	rows, err := s.db.Query("SELECT id,subscription,name,protocol FROM nodes ORDER BY subscription,id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.NodeSummary{}
	for rows.Next() {
		var item model.NodeSummary
		if err := rows.Scan(&item.Id, &item.Subscription, &item.Name, &item.Protocol); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetNode(id int64) (model.Node, error) {
	var sub, raw string
	if err := s.db.QueryRow("SELECT subscription, spec FROM nodes WHERE id=?", id).Scan(&sub, &raw); err != nil {
		return model.Node{}, err
	}
	var node model.Node
	if err := json.Unmarshal([]byte(raw), &node); err != nil {
		return model.Node{}, err
	}
	node.ID = id
	node.Subscription = sub
	return node, nil
}

func (s *Store) ListAllNodes() ([]model.Node, error) {
	rows, err := s.db.Query("SELECT id, subscription, spec FROM nodes ORDER BY subscription, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []model.Node
	for rows.Next() {
		var id int64
		var sub, raw string
		if err := rows.Scan(&id, &sub, &raw); err != nil {
			return nil, err
		}
		var node model.Node
		if err := json.Unmarshal([]byte(raw), &node); err != nil {
			return nil, err
		}
		node.ID = id
		node.Subscription = sub
		items = append(items, node)
	}
	return items, rows.Err()
}

func (s *Store) GetSetting(key string) (string, bool, error) {
	var val string
	err := s.db.QueryRow("SELECT value FROM settings WHERE key=?", key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return val, true, nil
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(
		"INSERT INTO settings(key,value) VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value",
		key, value,
	)
	return err
}

func (s *Store) DeleteSetting(key string) error {
	_, err := s.db.Exec("DELETE FROM settings WHERE key=?", key)
	return err
}

func (s *Store) ListSettingsByPrefix(prefix string) (map[string]string, error) {
	rows, err := s.db.Query("SELECT key, value FROM settings WHERE key LIKE ?", prefix+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k[len(prefix):]] = v
	}
	return out, rows.Err()
}
