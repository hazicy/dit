package storage

import (
	"database/sql"
	"dit/internal/model"
	"errors"
)

func (s *Store) initProfiles() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`
		CREATE TABLE IF NOT EXISTS profiles(
			id TEXT PRIMARY KEY, name TEXT NOT NULL,
			subscription_id TEXT NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
			is_default INTEGER NOT NULL DEFAULT 1 CHECK(is_default IN (0,1))
		);
		CREATE UNIQUE INDEX IF NOT EXISTS default_profile_per_subscription
			ON profiles(subscription_id) WHERE is_default=1;
		CREATE TABLE IF NOT EXISTS runtime_profile(
			singleton INTEGER PRIMARY KEY CHECK(singleton=1),
			profile_id TEXT REFERENCES profiles(id) ON DELETE RESTRICT,
			revision INTEGER NOT NULL DEFAULT 0
		);
		INSERT OR IGNORE INTO profiles(id,name,subscription_id,is_default)
			SELECT 'p-'||lower(hex(randomblob(16))), id, id, 1 FROM subscriptions;
	`)
	if err != nil {
		return err
	}
	created, err := tx.Exec(`INSERT OR IGNORE INTO runtime_profile(singleton,profile_id,revision)
		SELECT 1,(SELECT p.id FROM profiles p JOIN settings s
		ON s.value=p.subscription_id WHERE s.key='active_profile' AND p.is_default=1),0`)
	if err != nil {
		return err
	}
	n, err := created.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return tx.Commit()
	}
	// The earlier draft keyed choices by subscription. Move only during the
	// first schema migration, leaving main's automatic preferences unchanged.
	_, err = tx.Exec(`
		INSERT OR IGNORE INTO settings(key,value)
			SELECT 'profile-node:'||lower(hex(p.id)),s.value FROM profiles p JOIN settings s
			ON s.key='profile-node:'||lower(hex(p.subscription_id)) WHERE p.is_default=1;
		INSERT OR IGNORE INTO settings(key,value)
			SELECT 'profile-group:'||lower(hex(p.id))||':'||
				substr(s.key,length('profile-group:'||lower(hex(p.subscription_id))||':')+1),s.value
			FROM profiles p JOIN settings s ON s.key LIKE 'profile-group:'||lower(hex(p.subscription_id))||':%'
			WHERE p.is_default=1;
		DELETE FROM settings WHERE key='active_profile' OR key IN
			(SELECT 'profile-node:'||lower(hex(subscription_id)) FROM profiles);
		DELETE FROM settings WHERE EXISTS (SELECT 1 FROM profiles p WHERE settings.key LIKE
			'profile-group:'||lower(hex(p.subscription_id))||':%');
	`)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func ensureDefaultProfile(tx *sql.Tx, subscription string) error {
	_, err := tx.Exec("INSERT OR IGNORE INTO profiles(id,name,subscription_id,is_default) VALUES ('p-'||lower(hex(randomblob(16))),?,?,1)", subscription, subscription)
	return err
}

func (s *Store) ProfileState() (model.ProfileState, error) {
	state := model.ProfileState{Profiles: []model.Profile{}}
	tx, err := s.db.Begin()
	if err != nil {
		return state, err
	}
	defer tx.Rollback()
	err = tx.QueryRow(`SELECT COALESCE(r.profile_id,''),COALESCE(p.subscription_id,''),r.revision
		FROM runtime_profile r LEFT JOIN profiles p ON p.id=r.profile_id WHERE r.singleton=1`).Scan(&state.ActiveID, &state.ActiveSubscription, &state.Revision)
	if err != nil {
		return state, err
	}
	rows, err := tx.Query("SELECT id,name,subscription_id FROM profiles ORDER BY name,id")
	if err != nil {
		return state, err
	}
	for rows.Next() {
		var p model.Profile
		if err := rows.Scan(&p.ID, &p.Name, &p.Subscription); err != nil {
			rows.Close()
			return state, err
		}
		state.Profiles = append(state.Profiles, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return state, err
	}
	return state, tx.Commit()
}

// CommitProfile publishes the prepared profile only if nobody else has
// advanced the selection in the meantime (the app and VPN extension share DB).
func (s *Store) CommitProfile(id string, expected uint64) error {
	r, err := s.db.Exec("UPDATE runtime_profile SET profile_id=NULLIF(?,''),revision=revision+1 WHERE singleton=1 AND revision=?", id, expected)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("profile changed; reload and try again")
	}
	return nil
}
