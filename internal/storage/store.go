package storage

import (
	"database/sql"
	"dit/internal/model"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed schema.sql
var schema string

// Store persists subscriptions and kernel-independent nodes in SQLite.
type Store struct {
	db *sql.DB
}

func Open(root string) (*Store, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", filepath.Join(root, "dit.db")+"?_foreign_keys=on&_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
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

type SubscriptionInfo struct {
	Source      string
	Info        string
	UpdateHours int
	UpdatedAt   int64
}

func (s *Store) SubscriptionDetails() (map[string]SubscriptionInfo, error) {
	rows, err := s.db.Query("SELECT id, COALESCE(source,''), usage_header, update_hours, updated_at FROM subscriptions")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]SubscriptionInfo)
	for rows.Next() {
		var id string
		var info SubscriptionInfo
		if err := rows.Scan(&id, &info.Source, &info.Info, &info.UpdateHours, &info.UpdatedAt); err != nil {
			return nil, err
		}
		result[id] = info
	}
	return result, rows.Err()
}

// Select the first profile in the same order used for listing nodes.
func (s *Store) ActiveClashYAML() (string, error) {
	var body string
	err := s.db.QueryRow("SELECT clash_yaml FROM subscriptions WHERE clash_yaml IS NOT NULL ORDER BY id LIMIT 1").Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return body, err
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
	_, err = tx.Exec(`INSERT INTO subscriptions(id,source,usage_header,clash_yaml,updated_at)
        VALUES (?,NULLIF(?,''),?,NULLIF(?,''),?)
        ON CONFLICT(id) DO UPDATE SET
            source=excluded.source, usage_header=excluded.usage_header,
            clash_yaml=excluded.clash_yaml, updated_at=excluded.updated_at,
            update_hours=CASE WHEN excluded.source IS NULL THEN 0 ELSE subscriptions.update_hours END`,
		id, source, info, yaml, time.Now().Unix())
	if err != nil {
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
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(nodes), nil
}

func (s *Store) RemoveSubscription(id string) error {
	result, err := s.db.Exec("DELETE FROM subscriptions WHERE id=?", id)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return errors.New("unknown subscription")
	}
	return nil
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

func (s *Store) SetSelection(group, member string) error {
	if member == "" {
		_, err := s.db.Exec("DELETE FROM proxy_selections WHERE group_name=?", group)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO proxy_selections(group_name,member) VALUES (?,?)
        ON CONFLICT(group_name) DO UPDATE SET member=excluded.member`, group, member)
	return err
}

func (s *Store) Selections() (map[string]string, error) {
	rows, err := s.db.Query("SELECT group_name,member FROM proxy_selections")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var group, member string
		if err := rows.Scan(&group, &member); err != nil {
			return nil, err
		}
		out[group] = member
	}
	return out, rows.Err()
}
