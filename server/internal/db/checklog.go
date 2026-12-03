package db

import (
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func (db *DB) AddCheckLog(log *model.CheckLog) {
	if log.CreatedAt == "" {
		log.CreatedAt = util.NowString()
	}
	res, err := db.SQL.Exec(`INSERT INTO check_logs(subscription_id,title,trigger,status,success,fetched,filtered,pushed,failed,new_episode,state,next_poll_at,duration_ms,message,error,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		log.SubscriptionID, log.Title, log.Trigger, log.Status, util.BoolInt(log.Success),
		log.Fetched, log.Filtered, log.Pushed, log.Failed, util.BoolInt(log.NewEpisode),
		log.State, log.NextPollAt, log.DurationMS, log.Message, log.Error, log.CreatedAt)
	if err == nil {
		log.ID, _ = res.LastInsertId()
	}
}

func (db *DB) ListCheckLogs(subID *int64, limit int) ([]model.CheckLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q := `SELECT id,subscription_id,title,trigger,status,success,fetched,filtered,pushed,failed,new_episode,state,next_poll_at,duration_ms,message,error,created_at FROM check_logs`
	args := []any{}
	if subID != nil {
		q += ` WHERE subscription_id=?`
		args = append(args, *subID)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := db.SQL.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.CheckLog{}
	for rows.Next() {
		var l model.CheckLog
		var success, newEpisode int
		if err := rows.Scan(&l.ID, &l.SubscriptionID, &l.Title, &l.Trigger, &l.Status, &success,
			&l.Fetched, &l.Filtered, &l.Pushed, &l.Failed, &newEpisode,
			&l.State, &l.NextPollAt, &l.DurationMS, &l.Message, &l.Error, &l.CreatedAt); err != nil {
			return nil, err
		}
		l.Success = success == 1
		l.NewEpisode = newEpisode == 1
		out = append(out, l)
	}
	return out, rows.Err()
}

func (db *DB) CountCheckLogs() int {
	var n int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM check_logs`).Scan(&n)
	return n
}

func (db *DB) ClearCheckLogs() error {
	_, err := db.SQL.Exec(`DELETE FROM check_logs`)
	return err
}

func (db *DB) CountNotificationLogs() int {
	var n int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM notification_logs`).Scan(&n)
	return n
}

func (db *DB) ClearNotificationLogs() error {
	_, err := db.SQL.Exec(`DELETE FROM notification_logs`)
	return err
}
