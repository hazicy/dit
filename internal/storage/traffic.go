package storage

import "dit/internal/model"

func (s *Store) AddUsage(batch map[model.UsageKey]model.Bytes) error {
	if len(batch) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q, err := tx.Prepare("INSERT INTO traffic(day,dimension,name,up,down) VALUES(?,?,?,?,?) ON CONFLICT(day,dimension,name) DO UPDATE SET up=up+excluded.up,down=down+excluded.down")
	if err != nil {
		return err
	}
	defer q.Close()
	for k, v := range batch {
		if _, err = q.Exec(k.Day, k.Dimension, k.Name, v.Upload, v.Download); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Usage(from, to string) ([]model.Usage, error) {
	rows, err := s.db.Query("SELECT dimension,name,sum(up),sum(down) FROM traffic WHERE day>=? AND day<? GROUP BY dimension,name ORDER BY dimension,sum(up+down) DESC,name", from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Usage
	for rows.Next() {
		var u model.Usage
		if err = rows.Scan(&u.Dimension, &u.Name, &u.Upload, &u.Download); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
