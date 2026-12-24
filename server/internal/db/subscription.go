package db

import (
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func (db *DB) CreateSubscription(s *model.Subscription) (int64, error) {
	now := util.NowString()
	s.CreatedAt = now
	if s.BackupSourceIDsJSON == "" {
		b, _ := json.Marshal(s.BackupSourceIDs)
		s.BackupSourceIDsJSON = string(b)
	}
	if s.ParamsJSON == "" {
		b, _ := json.Marshal(s.Params)
		s.ParamsJSON = string(b)
	}
	if s.TagsJSON == "" {
		b, _ := json.Marshal(s.Tags)
		s.TagsJSON = string(b)
	}
	if s.FiltersJSON == "" {
		if s.Filters.Resolutions == nil {
			s.Filters.Resolutions = []string{"1080p"}
		}
		if s.Filters.Language == "" {
			s.Filters.Language = "any"
		}
		s.Filters.ExcludeBatch = true
		s.Filters.SkipHalfEpisode = true
		b, _ := json.Marshal(s.Filters)
		s.FiltersJSON = string(b)
	}
	tx, err := db.SQL.Begin()
	if err != nil {
		return 0, err
	}
	res, err := tx.Exec(`INSERT INTO subscriptions(anime_id,title,mode,source_id,backup_source_ids_json,params_json,downloader_id,tags_json,filters_json,save_template,movie_root,backfill_policy,enabled,notify_enabled,created_at,status_changed_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		s.AnimeID, s.Title, s.Mode, s.SourceID, s.BackupSourceIDsJSON, s.ParamsJSON, s.DownloaderID, s.TagsJSON, s.FiltersJSON,
		s.SaveTemplate, s.MovieRoot, s.BackfillPolicy, util.BoolInt(s.Enabled), util.BoolInt(s.NotifyEnabled), s.CreatedAt, s.CreatedAt)
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	id, _ := res.LastInsertId()
	for i, sg := range s.Subgroups {
		if _, err := tx.Exec(`INSERT INTO subscription_subgroups(subscription_id,subgroup_key,priority) VALUES(?,?,?) ON CONFLICT DO NOTHING`, id, sg.SubgroupKey, i); err != nil {
			_ = tx.Rollback()
			return 0, err
		}
	}
	weekday := -1
	if s.AnimeID != nil {
		var wd int
		_ = tx.QueryRow(`SELECT weekday_jst FROM anime WHERE id=?`, *s.AnimeID).Scan(&wd)
		weekday = wd
	}
	if v, ok := s.Params["weekday_cst"]; ok {
		if f, ok := v.(float64); ok {
			weekday = int(f)
		}
	}
	t := "22:00"
	if v, ok := s.Params["t_cst"].(string); ok && v != "" {
		t = v
	}
	next := timeNowString()
	if _, err := tx.Exec(`INSERT INTO schedule(subscription_id,weekday_cst,t_cst,state,next_poll_at) VALUES(?,?,?,'DAILY',?)`, id, weekday, t, next); err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	s.ID = id
	return id, nil
}

func (db *DB) UpdateSubscription(s *model.Subscription) error {
	if s.BackupSourceIDsJSON == "" {
		b, _ := json.Marshal(s.BackupSourceIDs)
		s.BackupSourceIDsJSON = string(b)
	}
	if s.ParamsJSON == "" {
		b, _ := json.Marshal(s.Params)
		s.ParamsJSON = string(b)
	}
	if s.TagsJSON == "" {
		b, _ := json.Marshal(s.Tags)
		s.TagsJSON = string(b)
	}
	if s.FiltersJSON == "" {
		b, _ := json.Marshal(s.Filters)
		s.FiltersJSON = string(b)
	}
	tx, err := db.SQL.Begin()
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE subscriptions SET anime_id=?,title=?,mode=?,source_id=?,backup_source_ids_json=?,params_json=?,downloader_id=?,tags_json=?,filters_json=?,save_template=?,movie_root=?,backfill_policy=?,enabled=?,notify_enabled=? WHERE id=?`,
		s.AnimeID, s.Title, s.Mode, s.SourceID, s.BackupSourceIDsJSON, s.ParamsJSON, s.DownloaderID, s.TagsJSON, s.FiltersJSON,
		s.SaveTemplate, s.MovieRoot, s.BackfillPolicy, util.BoolInt(s.Enabled), util.BoolInt(s.NotifyEnabled), s.ID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if s.Subgroups != nil {
		if _, err := tx.Exec(`DELETE FROM subscription_subgroups WHERE subscription_id=?`, s.ID); err != nil {
			_ = tx.Rollback()
			return err
		}
		for i, sg := range s.Subgroups {
			if _, err := tx.Exec(`INSERT INTO subscription_subgroups(subscription_id,subgroup_key,priority) VALUES(?,?,?)`, s.ID, sg.SubgroupKey, i); err != nil {
				_ = tx.Rollback()
				return err
			}
		}
	}
	return tx.Commit()
}

func (db *DB) GetSubscription(id int64) (*model.Subscription, error) {
	list, err := db.ListSubscriptions()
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

func (db *DB) ListSubscriptions() ([]model.Subscription, error) {
	rows, err := db.SQL.Query(`SELECT s.id,s.anime_id,s.title,s.mode,s.source_id,s.backup_source_ids_json,s.params_json,s.downloader_id,s.tags_json,s.filters_json,s.save_template,s.movie_root,s.backfill_policy,s.enabled,s.notify_enabled,s.created_at,s.status_changed_at,
		COALESCE(a.title,''),COALESCE(a.title_cn,''),CASE WHEN ar.subscription_id IS NOT NULL THEN 'archived' ELSE COALESCE(a.status,'') END,COALESCE(a.weekday_jst,-1),COALESCE(a.total_episodes,0)
		FROM subscriptions s LEFT JOIN anime a ON a.id=s.anime_id LEFT JOIN subscription_archives ar ON ar.subscription_id=s.id ORDER BY s.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Subscription{}
	for rows.Next() {
		var s model.Subscription
		var animeID, dlID, total sql.NullInt64
		var en, ne int
		var animeTitle, animeTitleCN, animeStatus string
		var wd int
		if err := rows.Scan(&s.ID, &animeID, &s.Title, &s.Mode, &s.SourceID, &s.BackupSourceIDsJSON, &s.ParamsJSON, &dlID, &s.TagsJSON, &s.FiltersJSON, &s.SaveTemplate, &s.MovieRoot, &s.BackfillPolicy, &en, &ne, &s.CreatedAt, &s.StatusChangedAt,
			&animeTitle, &animeTitleCN, &animeStatus, &wd, &total); err != nil {
			return nil, err
		}
		if animeID.Valid {
			s.AnimeID = &animeID.Int64
		}
		if dlID.Valid {
			s.DownloaderID = &dlID.Int64
		}
		s.Enabled, s.NotifyEnabled = en == 1, ne == 1
		s.AnimeTitle, s.AnimeStatus, s.WeekdayJST = animeTitle, animeStatus, wd
		if animeTitleCN != "" {
			s.AnimeTitle = animeTitleCN
		}
		if total.Valid {
			s.TotalEpisodes = int(total.Int64)
		}
		s.UnmarshalJSONFields()
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		s := &out[i]
		s.Subgroups = db.subscriptionSubgroups(s.ID)
		s.Schedule, _ = db.GetSchedule(s.ID)
		if s.Schedule != nil {
			s.Schedule.UnmarshalLearned()
		}
		s.DownloadedCount = db.subscriptionDownloadedCount(s.ID)
		s.LastDownloadAt = db.subscriptionLastDownload(s.ID)
		s.MissingEpisodes = db.subscriptionMissing(s.ID, s.TotalEpisodes)
	}
	return out, nil
}

func (db *DB) subscriptionSubgroups(subID int64) []model.Subgroup {
	rows, err := db.SQL.Query(`SELECT COALESCE(sg.id,0), COALESCE(sg.anime_id,0), COALESCE(sg.source,''), ss.subgroup_key, COALESCE(sg.name,ss.subgroup_key), COALESCE(sg.source_group_id,''), ss.priority, COALESCE(sg.latest_date,''), COALESCE(sg.item_count,0)
		FROM subscription_subgroups ss LEFT JOIN subscriptions s ON s.id=ss.subscription_id
		LEFT JOIN subgroups sg ON sg.anime_id=s.anime_id AND sg.subgroup_key=ss.subgroup_key
		WHERE ss.subscription_id=? ORDER BY ss.priority, ss.subgroup_key`, subID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []model.Subgroup{}
	for rows.Next() {
		var sg model.Subgroup
		if rows.Scan(&sg.ID, &sg.AnimeID, &sg.Source, &sg.SubgroupKey, &sg.Name, &sg.SourceGroupID, &sg.Priority, &sg.LatestDate, &sg.ItemCount) == nil {
			out = append(out, sg)
		}
	}
	return out
}

func (db *DB) subscriptionDownloadedCount(subID int64) int {
	var n int
	_ = db.SQL.QueryRow(`SELECT COUNT(DISTINCT episode) FROM download_records WHERE subscription_id=? AND status IN ('sent','completed') AND episode IS NOT NULL`, subID).Scan(&n)
	return n
}

func (db *DB) subscriptionLastDownload(subID int64) string {
	var t string
	_ = db.SQL.QueryRow(`SELECT COALESCE(MAX(created_at),'') FROM download_records WHERE subscription_id=?`, subID).Scan(&t)
	return t
}

func (db *DB) subscriptionMissing(subID int64, total int) []int {
	have := map[int]bool{}
	rows, _ := db.SQL.Query(`SELECT DISTINCT CAST(episode AS INTEGER) FROM download_records WHERE subscription_id=? AND status IN ('sent','completed') AND episode IS NOT NULL`, subID)
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var e int
			if rows.Scan(&e) == nil {
				have[e] = true
			}
		}
	}
	max := total
	if max <= 0 {
		for e := range have {
			if e > max {
				max = e
			}
		}
	}
	var missing []int
	for i := 1; i <= max; i++ {
		if !have[i] {
			missing = append(missing, i)
		}
	}
	return missing
}

func (db *DB) DeleteSubscription(id int64) error {
	_, err := db.SQL.Exec(`DELETE FROM subscriptions WHERE id=?`, id)
	return err
}

func (db *DB) SetSubscriptionEnabled(id int64, enabled bool) error {
	_, err := db.SQL.Exec(`UPDATE subscriptions SET enabled=? WHERE id=?`, util.BoolInt(enabled), id)
	return err
}

// ---------- Schedule ----------

func (db *DB) GetSchedule(subID int64) (*model.Schedule, error) {
	var s model.Schedule
	var found, locked int
	err := db.SQL.QueryRow(`SELECT subscription_id,weekday_cst,t_cst,t_locked,learned_samples_json,state,week_key,found_this_week,missed_weeks,missed_week_key,next_poll_at,pause_until,consecutive_failures,last_ok_at,last_error FROM schedule WHERE subscription_id=?`, subID).
		Scan(&s.SubscriptionID, &s.WeekdayCST, &s.TCST, &locked, &s.LearnedSamplesJSON, &s.State, &s.WeekKey, &found, &s.MissedWeeks, &s.MissedWeekKey, &s.NextPollAt, &s.PauseUntil, &s.ConsecutiveFailures, &s.LastOKAt, &s.LastError)
	if err != nil {
		return nil, err
	}
	s.TLocked, s.FoundThisWeek = locked == 1, found == 1
	s.UnmarshalLearned()
	return &s, nil
}

func (db *DB) SaveSchedule(s *model.Schedule) error {
	if s.LearnedSamplesJSON == "" {
		b, _ := json.Marshal(s.LearnedSamples)
		s.LearnedSamplesJSON = string(b)
	}
	_, err := db.SQL.Exec(`UPDATE schedule SET weekday_cst=?,t_cst=?,t_locked=?,learned_samples_json=?,state=?,week_key=?,found_this_week=?,missed_weeks=?,missed_week_key=?,next_poll_at=?,pause_until=?,consecutive_failures=?,last_ok_at=?,last_error=? WHERE subscription_id=?`,
		s.WeekdayCST, s.TCST, util.BoolInt(s.TLocked), s.LearnedSamplesJSON, s.State, s.WeekKey, util.BoolInt(s.FoundThisWeek), s.MissedWeeks, s.MissedWeekKey, s.NextPollAt, s.PauseUntil, s.ConsecutiveFailures, s.LastOKAt, s.LastError, s.SubscriptionID)
	return err
}

func (db *DB) DueSubscriptions(now string) ([]model.Subscription, error) {
	list, err := db.ListSubscriptions()
	if err != nil {
		return nil, err
	}
	var out []model.Subscription
	for _, s := range list {
		if !s.Enabled || s.Schedule == nil {
			continue
		}
		if s.AnimeStatus == "archived" {
			continue
		}
		if s.Schedule.PauseUntil != "" && s.Schedule.PauseUntil > now {
			continue
		}
		if s.Schedule.NextPollAt != "" && s.Schedule.NextPollAt <= now {
			out = append(out, s)
		}
	}
	return out, nil
}

func timeNowString() string { return util.NowString() }

func (db *DB) CountSubscriptions() int {
	var n int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM subscriptions`).Scan(&n)
	return n
}

func (db *DB) SearchAnimeName(q string) ([]model.Anime, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, nil
	}
	rows, err := db.SQL.Query(`SELECT `+animeCols+` FROM anime WHERE title LIKE ? OR title_cn LIKE ? OR title_jp LIKE ? LIMIT 50`, "%"+q+"%", "%"+q+"%", "%"+q+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Anime
	for rows.Next() {
		a, err := scanAnime(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (db *DB) UpdateSubscriptionFilters(id int64, filters model.Filters) error {
	b, _ := json.Marshal(filters)
	_, err := db.SQL.Exec(`UPDATE subscriptions SET filters_json=? WHERE id=?`, string(b), id)
	return err
}
