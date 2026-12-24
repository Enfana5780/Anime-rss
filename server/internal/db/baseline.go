package db

import (
	"database/sql"
	"encoding/json"

	"github.com/Enfana5780/anime-rss/internal/model"
)

// The first check's cutoff is not a downloaded episode. Manual fills ignore it.
type Baseline struct {
	Through      float64
	ExceptLatest bool
	Other        map[int64]bool
}

func (b Baseline) Ignores(it model.RSSItem) bool {
	if it.Episode == nil || it.IsBatch {
		return b.Other[it.ID]
	}
	return *it.Episode < b.Through || (!b.ExceptLatest && *it.Episode == b.Through && b.Through > 0)
}

func (d *DB) ReadBaseline(id int64) (b Baseline, err error) {
	var raw string
	err = d.SQL.QueryRow("SELECT value FROM subscription_baselines WHERE subscription_id=?", id).Scan(&raw)
	if err == sql.ErrNoRows {
		return b, nil
	}
	if err != nil {
		return b, err
	}
	err = json.Unmarshal([]byte(raw), &b)
	return
}
func (d *DB) SaveBaseline(id int64, b Baseline) error {
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	_, err = d.SQL.Exec("INSERT OR REPLACE INTO subscription_baselines(subscription_id,value) VALUES(?,?)", id, string(raw))
	return err
}
