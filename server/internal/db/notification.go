package db

import (
	"database/sql"
	"encoding/json"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func (db *DB) ListNotifications() ([]model.Notification, error) {
	rows, err := db.SQL.Query(`SELECT id,name,channel,config_json,events_json,enabled,sort,retry,template,created_at,updated_at FROM notifications ORDER BY sort,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Notification{}
	for rows.Next() {
		var n model.Notification
		var en int
		if err := rows.Scan(&n.ID, &n.Name, &n.Channel, &n.ConfigJSON, &n.EventsJSON, &en, &n.Sort, &n.Retry, &n.Template, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		n.Enabled = en == 1
		n.UnmarshalFields()
		out = append(out, n)
	}
	return out, rows.Err()
}

func (db *DB) GetNotification(id int64) (*model.Notification, error) {
	list, err := db.ListNotifications()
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

func (db *DB) CreateNotification(n *model.Notification) (int64, error) {
	now := util.NowString()
	n.CreatedAt, n.UpdatedAt = now, now
	if n.ConfigJSON == "" {
		b, _ := json.Marshal(n.Config)
		n.ConfigJSON = string(b)
	}
	if n.EventsJSON == "" {
		b, _ := json.Marshal(n.Events)
		n.EventsJSON = string(b)
	}
	if n.Retry <= 0 {
		n.Retry = 3
	}
	res, err := db.SQL.Exec(`INSERT INTO notifications(name,channel,config_json,events_json,enabled,sort,retry,template,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)`, n.Name, n.Channel, n.ConfigJSON, n.EventsJSON, util.BoolInt(n.Enabled), n.Sort, n.Retry, n.Template, n.CreatedAt, n.UpdatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (db *DB) UpdateNotification(n *model.Notification) error {
	if n.ConfigJSON == "" {
		b, _ := json.Marshal(n.Config)
		n.ConfigJSON = string(b)
	}
	if n.EventsJSON == "" {
		b, _ := json.Marshal(n.Events)
		n.EventsJSON = string(b)
	}
	if n.Retry <= 0 {
		n.Retry = 3
	}
	_, err := db.SQL.Exec(`UPDATE notifications SET name=?,channel=?,config_json=?,events_json=?,enabled=?,sort=?,retry=?,template=?,updated_at=? WHERE id=?`,
		n.Name, n.Channel, n.ConfigJSON, n.EventsJSON, util.BoolInt(n.Enabled), n.Sort, n.Retry, n.Template, util.NowString(), n.ID)
	return err
}

func (db *DB) DeleteNotification(id int64) error {
	_, err := db.SQL.Exec(`DELETE FROM notifications WHERE id=?`, id)
	return err
}

func (db *DB) AddNotificationLog(log *model.NotificationLog) {
	if log.CreatedAt == "" {
		log.CreatedAt = util.NowString()
	}
	res, err := db.SQL.Exec(`INSERT INTO notification_logs(notification_id,subscription_id,event,title,success,error,created_at) VALUES(?,?,?,?,?,?,?)`,
		log.NotificationID, log.SubscriptionID, log.Event, log.Title, util.BoolInt(log.Success), log.Error, log.CreatedAt)
	if err == nil {
		log.ID, _ = res.LastInsertId()
	}
}

func (db *DB) ListNotificationLogs(limit int) ([]model.NotificationLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := db.SQL.Query(`SELECT id,notification_id,subscription_id,event,title,success,error,created_at FROM notification_logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.NotificationLog{}
	for rows.Next() {
		var l model.NotificationLog
		var sub sql.NullInt64
		var ok int
		if err := rows.Scan(&l.ID, &l.NotificationID, &sub, &l.Event, &l.Title, &ok, &l.Error, &l.CreatedAt); err != nil {
			return nil, err
		}
		if sub.Valid {
			l.SubscriptionID = &sub.Int64
		}
		l.Success = ok == 1
		out = append(out, l)
	}
	return out, rows.Err()
}

func (db *DB) NotifiedSince(subID *int64, event string, since string) bool {
	q := `SELECT COUNT(*) FROM notification_logs WHERE event=? AND success=1 AND created_at>=?`
	args := []any{event, since}
	if subID != nil {
		q += ` AND subscription_id=?`
		args = append(args, *subID)
	}
	var n int
	_ = db.SQL.QueryRow(q, args...).Scan(&n)
	return n > 0
}

// Read and update the style/template pair atomically so a delivery never
// combines a new style with a template from an earlier save.
func (db *DB) NotificationPreferences() (style, template string) {
	_ = db.SQL.QueryRow(`SELECT COALESCE((SELECT value FROM settings WHERE key='notify_style'),'template'),
        COALESCE((SELECT value FROM settings WHERE key='notify_template'),'')`).Scan(&style, &template)
	return
}

func (db *DB) SaveNotificationPreferences(style, template string) error {
	_, err := db.SQL.Exec(`INSERT INTO settings(key,value) VALUES('notify_style',?),('notify_template',?)
        ON CONFLICT(key) DO UPDATE SET value=excluded.value`, style, template)
	return err
}
