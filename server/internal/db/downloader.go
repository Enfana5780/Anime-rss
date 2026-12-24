package db

import (
	"database/sql"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func (db *DB) ListDownloaders() ([]model.Downloader, error) {
	rows, err := db.SQL.Query(`SELECT id,kind,name,url,username,password_enc,save_root,max_concurrent,delay_seconds,auto_delete_completed,first_priority,enabled,is_default,created_at,updated_at,last_error FROM downloaders ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Downloader{}
	for rows.Next() {
		var d model.Downloader
		var en, def int
		var autoDel, first int
		if err := rows.Scan(&d.ID, &d.Kind, &d.Name, &d.URL, &d.Username, &d.PasswordEnc, &d.SaveRoot, &d.MaxConcurrent, &d.DelaySeconds, &autoDel, &first, &en, &def, &d.CreatedAt, &d.UpdatedAt, &d.LastError); err != nil {
			return nil, err
		}
		d.Enabled, d.IsDefault = en == 1, def == 1
		d.AutoDeleteCompleted, d.FirstPriority = autoDel == 1, first == 1
		d.HasPassword = d.PasswordEnc != ""
		out = append(out, d)
	}
	return out, rows.Err()
}

func (db *DB) GetDownloader(id int64) (*model.Downloader, error) {
	list, err := db.ListDownloaders()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, sql.ErrNoRows
}

func (db *DB) DefaultDownloader() (*model.Downloader, error) {
	var id int64
	err := db.SQL.QueryRow(`SELECT id FROM downloaders WHERE enabled=1 ORDER BY is_default DESC, id LIMIT 1`).Scan(&id)
	if err != nil {
		return nil, err
	}
	return db.GetDownloader(id)
}

func (db *DB) CreateDownloader(d *model.Downloader) (int64, error) {
	now := util.NowString()
	d.CreatedAt, d.UpdatedAt = now, now
	tx, err := db.SQL.Begin()
	if err != nil {
		return 0, err
	}
	if d.IsDefault {
		_, _ = tx.Exec(`UPDATE downloaders SET is_default=0`)
	}
	res, err := tx.Exec(`INSERT INTO downloaders(kind,name,url,username,password_enc,save_root,max_concurrent,delay_seconds,auto_delete_completed,first_priority,enabled,is_default,created_at,updated_at,last_error)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, d.Kind, d.Name, d.URL, d.Username, d.PasswordEnc, d.SaveRoot, d.MaxConcurrent, d.DelaySeconds, util.BoolInt(d.AutoDeleteCompleted), util.BoolInt(d.FirstPriority), util.BoolInt(d.Enabled), util.BoolInt(d.IsDefault), d.CreatedAt, d.UpdatedAt, d.LastError)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	id, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	d.ID = id
	return id, nil
}

func (db *DB) UpdateDownloader(d *model.Downloader) error {
	tx, err := db.SQL.Begin()
	if err != nil {
		return err
	}
	if d.IsDefault {
		_, _ = tx.Exec(`UPDATE downloaders SET is_default=0`)
	}
	if d.PasswordEnc == "" {
		_, err = tx.Exec(`UPDATE downloaders SET kind=?,name=?,url=?,username=?,save_root=?,max_concurrent=?,delay_seconds=?,auto_delete_completed=?,first_priority=?,enabled=?,is_default=?,updated_at=? WHERE id=?`,
			d.Kind, d.Name, d.URL, d.Username, d.SaveRoot, d.MaxConcurrent, d.DelaySeconds, util.BoolInt(d.AutoDeleteCompleted), util.BoolInt(d.FirstPriority), util.BoolInt(d.Enabled), util.BoolInt(d.IsDefault), util.NowString(), d.ID)
	} else {
		_, err = tx.Exec(`UPDATE downloaders SET kind=?,name=?,url=?,username=?,password_enc=?,save_root=?,max_concurrent=?,delay_seconds=?,auto_delete_completed=?,first_priority=?,enabled=?,is_default=?,updated_at=? WHERE id=?`,
			d.Kind, d.Name, d.URL, d.Username, d.PasswordEnc, d.SaveRoot, d.MaxConcurrent, d.DelaySeconds, util.BoolInt(d.AutoDeleteCompleted), util.BoolInt(d.FirstPriority), util.BoolInt(d.Enabled), util.BoolInt(d.IsDefault), util.NowString(), d.ID)
	}
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (db *DB) SetDefaultDownloader(id int64) error {
	tx, err := db.SQL.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE downloaders SET is_default=0`); err != nil {
		_ = tx.Rollback()
		return err
	}
	res, err := tx.Exec(`UPDATE downloaders SET is_default=1 WHERE id=? AND enabled=1`, id)
	if err == nil {
		if n, _ := res.RowsAffected(); n != 1 {
			err = sql.ErrNoRows
		}
	}
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (db *DB) DeleteDownloader(id int64) error {
	_, err := db.SQL.Exec(`DELETE FROM downloaders WHERE id=?`, id)
	return err
}
