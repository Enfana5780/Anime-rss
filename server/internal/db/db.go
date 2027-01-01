package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
	_ "modernc.org/sqlite"
)

type DB struct {
	SQL *sql.DB
}

func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetConnMaxLifetime(0)
	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	db := &DB{SQL: sqlDB}
	if err := db.Migrate(); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	_ = os.Chmod(path+"-wal", 0o600)
	_ = os.Chmod(path+"-shm", 0o600)
	return db, nil
}

func (db *DB) Close() error { return db.SQL.Close() }

func (db *DB) Migrate() error {
	_, err := db.SQL.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`)
	if err != nil {
		return err
	}
	var count int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = 1`).Scan(&count)
	if count == 0 {
		if err := db.migrateV1(); err != nil {
			return err
		}
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(1, ?)`, util.NowString())
	}
	var kindExists int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('anime') WHERE name='kind'`).Scan(&kindExists)
	if kindExists == 0 {
		if _, err := db.SQL.Exec(`ALTER TABLE anime ADD COLUMN kind TEXT NOT NULL DEFAULT 'tv'`); err != nil {
			return err
		}
	}
	var v2 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=2`).Scan(&v2)
	if v2 == 0 {
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(2, ?)`, util.NowString())
	}
	var v3 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=3`).Scan(&v3)
	if v3 == 0 {
		if err := db.migrateV3(); err != nil {
			return err
		}
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(3, ?)`, util.NowString())
	}
	var v4 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=4`).Scan(&v4)
	if v4 == 0 {
		_, _ = db.SQL.Exec(`UPDATE sources SET enabled = CASE WHEN id='mikan' THEN 1 ELSE 0 END`)
		_, _ = db.SQL.Exec(`UPDATE search_sources SET enabled = CASE WHEN id='mikan' THEN 1 ELSE 0 END`)
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(4, ?)`, util.NowString())
	}
	var v5 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=5`).Scan(&v5)
	if v5 == 0 {
		ua := "AnimeRSS/0.4.6 (+https://github.com/Enfana5780/anime-rss)"
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value IN (?,?,?,?,?)`, ua,
			"AnimeRSS/0.1.0 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.2.0 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.3.0 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.3.1 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.0 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(5, ?)`, util.NowString())
	}
	var v6 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=6`).Scan(&v6)
	if v6 == 0 {
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.6 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.1 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(6, ?)`, util.NowString())
	}
	var v7 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=7`).Scan(&v7)
	if v7 == 0 {
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.6 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.2 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(7, ?)`, util.NowString())
	}
	var v8 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=8`).Scan(&v8)
	if v8 == 0 {
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.6 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.3 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(8, ?)`, util.NowString())
	}
	var v9 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=9`).Scan(&v9)
	if v9 == 0 {
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.6 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.4 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(9, ?)`, util.NowString())
	}
	var v10 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=10`).Scan(&v10)
	if v10 == 0 {
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.6 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.5 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(10, ?)`, util.NowString())
	}
	var v11 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=11`).Scan(&v11)
	if v11 == 0 {
		_, _ = db.SQL.Exec(`UPDATE settings SET value='21:00' WHERE key='daily_check' AND value='12:00'`)
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.7 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.6 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(11, ?)`, util.NowString())
	}
	var v12 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=12`).Scan(&v12)
	if v12 == 0 {
		_, _ = db.SQL.Exec(`CREATE TABLE IF NOT EXISTS check_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			subscription_id INTEGER NOT NULL,
			title TEXT NOT NULL DEFAULT '',
			trigger TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT '',
			success INTEGER NOT NULL DEFAULT 0,
			fetched INTEGER NOT NULL DEFAULT 0,
			filtered INTEGER NOT NULL DEFAULT 0,
			pushed INTEGER NOT NULL DEFAULT 0,
			failed INTEGER NOT NULL DEFAULT 0,
			new_episode INTEGER NOT NULL DEFAULT 0,
			state TEXT NOT NULL DEFAULT '',
			next_poll_at TEXT NOT NULL DEFAULT '',
			duration_ms INTEGER NOT NULL DEFAULT 0,
			message TEXT NOT NULL DEFAULT '',
			error TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`)
		_, _ = db.SQL.Exec(`CREATE INDEX IF NOT EXISTS idx_check_logs_sub ON check_logs(subscription_id, created_at)`)
		_, _ = db.SQL.Exec(`CREATE INDEX IF NOT EXISTS idx_check_logs_created ON check_logs(created_at)`)
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.8 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.7 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(12, ?)`, util.NowString())
	}
	var v13 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=13`).Scan(&v13)
	if v13 == 0 {
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.9 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.8 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(13, ?)`, util.NowString())
	}
	var v14 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=14`).Scan(&v14)
	if v14 == 0 {
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.10 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.9 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(14, ?)`, util.NowString())
	}
	var v15 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=15`).Scan(&v15)
	if v15 == 0 {
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.11 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.10 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(15, ?)`, util.NowString())
	}
	var v16 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=16`).Scan(&v16)
	if v16 == 0 {
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.12 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.11 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(16, ?)`, util.NowString())
	}
	var v17 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=17`).Scan(&v17)
	if v17 == 0 {
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.13 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.12 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(17, ?)`, util.NowString())
	}
	var v18 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=18`).Scan(&v18)
	if v18 == 0 {
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.14 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.13 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(18, ?)`, util.NowString())
	}
	var v19 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=19`).Scan(&v19)
	if v19 == 0 {
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.15 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.14 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(19, ?)`, util.NowString())
	}
	var v20 int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=20`).Scan(&v20)
	if v20 == 0 {
		_, _ = db.SQL.Exec(`UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?`,
			"AnimeRSS/0.4.16 (+https://github.com/Enfana5780/anime-rss)",
			"AnimeRSS/0.4.15 (+https://github.com/Enfana5780/anime-rss)")
		_, _ = db.SQL.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(20, ?)`, util.NowString())
	}
	if err := db.migrateV21(); err != nil {
		return err
	}
	if _, err := db.SQL.Exec("CREATE INDEX IF NOT EXISTS idx_download_subscription_status ON download_records(subscription_id,status,episode)"); err != nil {
		return err
	}
	// Only retire the exact built-in template shipped by older versions.
	if _, err := db.SQL.Exec("UPDATE settings SET value='' WHERE key='notify_template' AND value=?", "[${emoji}] ${action}\n${title} 第 ${episodeFormat} 集\n${subgroup}\n${text}"); err != nil {
		return err
	}
	return db.seed()
}

func (db *DB) migrateV21() error {
	var done bool
	if err := db.SQL.QueryRow("SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=21)").Scan(&done); err != nil || done {
		return err
	}
	tx, err := db.SQL.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("CREATE TABLE IF NOT EXISTS subscription_baselines (subscription_id INTEGER PRIMARY KEY REFERENCES subscriptions(id) ON DELETE CASCADE, value TEXT NOT NULL)"); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value=?", "AnimeRSS/0.4.17 (+https://github.com/Enfana5780/anime-rss)", "AnimeRSS/0.4.16 (+https://github.com/Enfana5780/anime-rss)"); err != nil {
		return err
	}
	if _, err = tx.Exec("CREATE TABLE IF NOT EXISTS subscription_archives (subscription_id INTEGER PRIMARY KEY REFERENCES subscriptions(id) ON DELETE CASCADE)"); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT OR IGNORE INTO subscription_archives SELECT s.id FROM subscriptions s JOIN anime a ON a.id=s.anime_id WHERE a.status='archived'"); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE subscriptions SET enabled=0 WHERE id IN (SELECT subscription_id FROM subscription_archives)"); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO schema_migrations(version, applied_at) VALUES(21, ?)", util.NowString()); err != nil {
		return err
	}
	return tx.Commit()
}

func (db *DB) migrateV3() error {
	cols := []struct{ table, col, def string }{
		{"downloaders", "delay_seconds", "INTEGER NOT NULL DEFAULT 0"},
		{"downloaders", "auto_delete_completed", "INTEGER NOT NULL DEFAULT 0"},
		{"downloaders", "first_priority", "INTEGER NOT NULL DEFAULT 0"},
		{"downloaders", "last_error", "TEXT NOT NULL DEFAULT ''"},
		{"download_records", "completed_at", "TEXT NOT NULL DEFAULT ''"},
		{"download_records", "local_path", "TEXT NOT NULL DEFAULT ''"},
		{"download_records", "postprocess_status", "TEXT NOT NULL DEFAULT ''"},
		{"download_records", "postprocess_error", "TEXT NOT NULL DEFAULT ''"},
		{"download_records", "not_before", "TEXT NOT NULL DEFAULT ''"},
		{"sources", "failure_count", "INTEGER NOT NULL DEFAULT 0"},
		{"notifications", "name", "TEXT NOT NULL DEFAULT ''"},
		{"notifications", "template", "TEXT NOT NULL DEFAULT ''"},
		{"notifications", "created_at", "TEXT NOT NULL DEFAULT ''"},
		{"notifications", "updated_at", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, c := range cols {
		var exists int
		_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?`, c.table, c.col).Scan(&exists)
		if exists == 0 {
			if _, err := db.SQL.Exec(`ALTER TABLE ` + c.table + ` ADD COLUMN ` + c.col + ` ` + c.def); err != nil {
				return err
			}
		}
	}
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS notifications (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL DEFAULT '',
			channel TEXT NOT NULL,
			config_json TEXT NOT NULL DEFAULT '{}',
			events_json TEXT NOT NULL DEFAULT '[]',
			enabled INTEGER NOT NULL DEFAULT 1,
			sort INTEGER NOT NULL DEFAULT 0,
			retry INTEGER NOT NULL DEFAULT 3,
			template TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS notification_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			notification_id INTEGER NOT NULL,
			subscription_id INTEGER,
			event TEXT NOT NULL,
			title TEXT NOT NULL DEFAULT '',
			success INTEGER NOT NULL DEFAULT 0,
			error TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_notification_logs_sub ON notification_logs(subscription_id, event, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_download_not_before ON download_records(not_before)`,
	}
	for _, s := range stmts {
		if _, err := db.SQL.Exec(s); err != nil {
			return err
		}
	}
	return nil
}

func (db *DB) migrateV1() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS sources (
			id TEXT PRIMARY KEY,
			kind TEXT NOT NULL,
			name TEXT NOT NULL,
			base_url TEXT NOT NULL,
			mirrors_json TEXT NOT NULL DEFAULT '[]',
			enabled INTEGER NOT NULL DEFAULT 1,
			is_default INTEGER NOT NULL DEFAULT 0,
			proxy_mode TEXT NOT NULL DEFAULT 'direct',
			parser TEXT NOT NULL DEFAULT 'generic',
			interval_min INTEGER NOT NULL DEFAULT 30,
			timeout_sec INTEGER NOT NULL DEFAULT 15,
			health TEXT NOT NULL DEFAULT 'unknown',
			last_ok_at TEXT,
			last_error TEXT,
			updated_at TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS search_sources (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			url_template TEXT NOT NULL,
			enabled INTEGER NOT NULL DEFAULT 1,
			sort INTEGER NOT NULL DEFAULT 0,
			builtin INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS anime (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			bgm_subject_id INTEGER UNIQUE,
			mikan_bangumi_id INTEGER UNIQUE,
			moe_tag_id TEXT,
			title TEXT NOT NULL DEFAULT '',
			title_cn TEXT NOT NULL DEFAULT '',
			title_jp TEXT NOT NULL DEFAULT '',
			aliases_json TEXT NOT NULL DEFAULT '[]',
			season_label TEXT NOT NULL DEFAULT '',
			weekday_jst INTEGER NOT NULL DEFAULT -1,
			air_start TEXT NOT NULL DEFAULT '',
			end_date TEXT NOT NULL DEFAULT '',
			total_episodes INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'airing',
			kind TEXT NOT NULL DEFAULT 'tv',
			cover_file TEXT NOT NULL DEFAULT '',
			cover_url TEXT NOT NULL DEFAULT '',
			summary TEXT NOT NULL DEFAULT '',
			official_site TEXT NOT NULL DEFAULT '',
			metadata_fetched_at TEXT NOT NULL DEFAULT '',
			last_mikan_update TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_anime_weekday ON anime(weekday_jst)`,
		`CREATE TABLE IF NOT EXISTS subgroups (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			anime_id INTEGER NOT NULL REFERENCES anime(id) ON DELETE CASCADE,
			source TEXT NOT NULL,
			subgroup_key TEXT NOT NULL,
			name TEXT NOT NULL,
			source_group_id TEXT NOT NULL DEFAULT '',
			priority INTEGER NOT NULL DEFAULT 0,
			latest_date TEXT NOT NULL DEFAULT '',
			item_count INTEGER NOT NULL DEFAULT 0,
			UNIQUE(anime_id, source, subgroup_key)
		)`,
		`CREATE TABLE IF NOT EXISTS subscriptions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			anime_id INTEGER REFERENCES anime(id) ON DELETE SET NULL,
			title TEXT NOT NULL,
			mode TEXT NOT NULL,
			source_id TEXT NOT NULL,
			backup_source_ids_json TEXT NOT NULL DEFAULT '[]',
			params_json TEXT NOT NULL DEFAULT '{}',
			downloader_id INTEGER,
			tags_json TEXT NOT NULL DEFAULT '[]',
			filters_json TEXT NOT NULL DEFAULT '{}',
			save_template TEXT NOT NULL DEFAULT '',
			movie_root TEXT NOT NULL DEFAULT '',
			backfill_policy TEXT NOT NULL DEFAULT 'latest',
			enabled INTEGER NOT NULL DEFAULT 1,
			notify_enabled INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL,
			status_changed_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS subscription_subgroups (
			subscription_id INTEGER NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
			subgroup_key TEXT NOT NULL,
			priority INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY(subscription_id, subgroup_key)
		)`,
		`CREATE TABLE IF NOT EXISTS schedule (
			subscription_id INTEGER PRIMARY KEY REFERENCES subscriptions(id) ON DELETE CASCADE,
			weekday_cst INTEGER NOT NULL DEFAULT -1,
			t_cst TEXT NOT NULL DEFAULT '22:00',
			t_locked INTEGER NOT NULL DEFAULT 0,
			learned_samples_json TEXT NOT NULL DEFAULT '[]',
			state TEXT NOT NULL DEFAULT 'DAILY',
			week_key TEXT NOT NULL DEFAULT '',
			found_this_week INTEGER NOT NULL DEFAULT 0,
			missed_weeks INTEGER NOT NULL DEFAULT 0,
			missed_week_key TEXT NOT NULL DEFAULT '',
			next_poll_at TEXT NOT NULL,
			pause_until TEXT NOT NULL DEFAULT '',
			consecutive_failures INTEGER NOT NULL DEFAULT 0,
			last_ok_at TEXT NOT NULL DEFAULT '',
			last_error TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_schedule_next ON schedule(next_poll_at)`,
		`CREATE TABLE IF NOT EXISTS rss_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source_id TEXT NOT NULL,
			infohash TEXT,
			dedupe_key TEXT NOT NULL,
			guid TEXT NOT NULL DEFAULT '',
			subscription_id INTEGER,
			bangumi_id INTEGER,
			subgroup_key TEXT NOT NULL DEFAULT '',
			raw_title TEXT NOT NULL,
			episode REAL,
			episode_abs REAL,
			version INTEGER NOT NULL DEFAULT 0,
			season INTEGER NOT NULL DEFAULT 1,
			resolution TEXT NOT NULL DEFAULT '',
			lang TEXT NOT NULL DEFAULT '',
			codec TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT 'tv',
			is_batch INTEGER NOT NULL DEFAULT 0,
			torrent_url TEXT NOT NULL DEFAULT '',
			size_bytes INTEGER NOT NULL DEFAULT 0,
			published_at_cst TEXT NOT NULL DEFAULT '',
			first_seen_at TEXT NOT NULL,
			moe_team_id TEXT NOT NULL DEFAULT '',
			moe_torrent_id TEXT NOT NULL DEFAULT '',
			UNIQUE(source_id, dedupe_key)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_rss_items_sub ON rss_items(subscription_id)`,
		`CREATE INDEX IF NOT EXISTS idx_rss_items_anime ON rss_items(bangumi_id)`,
		`CREATE INDEX IF NOT EXISTS idx_rss_items_seen ON rss_items(first_seen_at)`,
		`CREATE TABLE IF NOT EXISTS download_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			subscription_id INTEGER,
			anime_id INTEGER,
			source_id TEXT NOT NULL DEFAULT '',
			infohash TEXT NOT NULL DEFAULT '',
			rss_item_id INTEGER,
			episode REAL,
			status TEXT NOT NULL,
			reason TEXT NOT NULL DEFAULT '',
			savepath TEXT NOT NULL DEFAULT '',
			downloader_id INTEGER,
			remote_id TEXT NOT NULL DEFAULT '',
			error TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_download_unique ON download_records(subscription_id, infohash) WHERE infohash <> ''`,
		`CREATE INDEX IF NOT EXISTS idx_download_status ON download_records(status)`,
		`CREATE TABLE IF NOT EXISTS downloaders (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			kind TEXT NOT NULL,
			name TEXT NOT NULL,
			url TEXT NOT NULL,
			username TEXT NOT NULL DEFAULT '',
			password_enc TEXT NOT NULL DEFAULT '',
			save_root TEXT NOT NULL DEFAULT '',
			max_concurrent INTEGER NOT NULL DEFAULT 0,
			enabled INTEGER NOT NULL DEFAULT 1,
			is_default INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS metadata_cache (
			provider TEXT NOT NULL,
			key TEXT NOT NULL,
			payload_json TEXT NOT NULL DEFAULT '',
			fetched_at TEXT NOT NULL,
			ttl_seconds INTEGER NOT NULL DEFAULT 3600,
			last_modified TEXT NOT NULL DEFAULT '',
			PRIMARY KEY(provider, key)
		)`,
		`CREATE TABLE IF NOT EXISTS notifications (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			channel TEXT NOT NULL,
			config_json TEXT NOT NULL DEFAULT '{}',
			events_json TEXT NOT NULL DEFAULT '[]',
			enabled INTEGER NOT NULL DEFAULT 1,
			sort INTEGER NOT NULL DEFAULT 0,
			retry INTEGER NOT NULL DEFAULT 3
		)`,
		`CREATE TABLE IF NOT EXISTS team_names (
			source TEXT NOT NULL,
			team_id TEXT NOT NULL,
			name TEXT NOT NULL,
			name_normalized TEXT NOT NULL DEFAULT '',
			PRIMARY KEY(source, team_id)
		)`,
	}
	for _, s := range stmts {
		if _, err := db.SQL.Exec(s); err != nil {
			return fmt.Errorf("migration: %w", err)
		}
	}
	return nil
}

func (db *DB) seed() error {
	if err := db.setDefault("save_root", ""); err != nil {
		return err
	}
	defaults := map[string]string{
		"movie_root":            "",
		"default_template":      "${title}/Season ${seasonFormat}",
		"daily_check":           "21:00",
		"default_t":             "22:00",
		"high_interval_min":     "15",
		"hiatus_weeks":          "3",
		"request_timeout_sec":   "15",
		"torrent_rate_per_min":  "6",
		"log_level":             "info",
		"theme":                 "light",
		"auto_switch_mirrors":   "false",
		"onboarding_done":       "false",
		"metadata_priority":     "bangumi,title_cn,total_episodes,air_date,cover",
		"proxy_enabled":         "false",
		"proxy_port":            "7890",
		"proxy_controller_port": "9090",
		"proxy_subscription":    "",
		"proxy_secret":          "",
		"tmdb_notice":           "TMDB 支持暂未启用。",
		"site_request_interval": "2",
		"last_health_check":     "",
		"bangumi_api_base":      "https://api.bgm.tv",
		"bangumi_user_agent":    "AnimeRSS/0.5.1 (+https://github.com/Enfana5780/anime-rss)",
		"geox_url":              "",
		"postprocess_enabled":   "false",
		"rename_mode":           "pn",
		"rename_template":       "${title} - S${seasonFormat}E${episodeFormat}",
		"emby_url":              "",
		"emby_api_key_enc":      "",
		"emby_library_ids":      "",
		"emby_delay_sec":        "10",
		"completed_root":        "",
		"completed_template":    "${title}",
		"auto_migrate_finished": "false",
		"auto_replace":          "false",
		"notify_style":          "template",
		"notify_template":       "",
	}
	if _, err := db.SQL.Exec("UPDATE settings SET value=? WHERE key='bangumi_user_agent' AND value IN (?,?,?,?,?,?)", defaults["bangumi_user_agent"], "AnimeRSS/0.5.0 (+https://github.com/Enfana5780/anime-rss)", "AnimeRSS/0.4.21 (+https://github.com/Enfana5780/anime-rss)", "AnimeRSS/0.4.20 (+https://github.com/Enfana5780/anime-rss)", "AnimeRSS/0.4.19 (+https://github.com/Enfana5780/anime-rss)", "AnimeRSS/0.4.18 (+https://github.com/Enfana5780/anime-rss)", "AnimeRSS/0.4.17 (+https://github.com/Enfana5780/anime-rss)"); err != nil {
		return err
	}
	for k, v := range defaults {
		if err := db.setDefault(k, v); err != nil {
			return err
		}
	}
	sources := []model.Source{
		{ID: "mikan", Kind: "subscription", Name: "Mikan", BaseURL: "https://mikanani.kas.pub", Enabled: true, IsDefault: true, ProxyMode: "direct", Parser: "classic", IntervalMin: 30, TimeoutSec: 15, Health: "unknown"},
		{ID: "bangumi_moe", Kind: "subscription", Name: "bangumi.moe", BaseURL: "https://bangumi.moe", Enabled: false, ProxyMode: "direct", Parser: "json", IntervalMin: 30, TimeoutSec: 15, Health: "unknown"},
		{ID: "dmhy", Kind: "subscription", Name: "动漫花园 dmhy", BaseURL: "https://share.dmhy.org", Enabled: false, ProxyMode: "direct", Parser: "generic", IntervalMin: 120, TimeoutSec: 15, Health: "unknown"},
		{ID: "nyaa", Kind: "subscription", Name: "Nyaa", BaseURL: "https://nyaa.si", Enabled: false, ProxyMode: "proxy", Parser: "generic", IntervalMin: 60, TimeoutSec: 20, Health: "unknown"},
	}
	for _, s := range sources {
		mj, _ := json.Marshal([]string{})
		_, err := db.SQL.Exec(`INSERT INTO sources(id, kind, name, base_url, mirrors_json, enabled, is_default, proxy_mode, parser, interval_min, timeout_sec, health, updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(id) DO NOTHING`,
			s.ID, s.Kind, s.Name, s.BaseURL, string(mj), util.BoolInt(s.Enabled), util.BoolInt(s.IsDefault), s.ProxyMode, s.Parser, s.IntervalMin, s.TimeoutSec, s.Health, util.NowString())
		if err != nil {
			return err
		}
	}
	searchSources := []model.SearchSource{
		{ID: "mikan", Name: "Mikan", URLTemplate: "https://mikanani.kas.pub/RSS/Search?searchstr=%s", Enabled: true, Sort: 1, Builtin: true},
		{ID: "bangumi_moe", Name: "bangumi.moe", URLTemplate: "", Enabled: false, Sort: 2, Builtin: true},
		{ID: "dmhy", Name: "dmhy", URLTemplate: "https://share.dmhy.org/topics/rss/rss.xml?keyword=%s", Enabled: false, Sort: 3, Builtin: true},
		{ID: "nyaa", Name: "Nyaa", URLTemplate: "https://nyaa.si/?page=rss&q=%s&c=0_0&f=0", Enabled: false, Sort: 4, Builtin: true},
	}
	for _, s := range searchSources {
		_, err := db.SQL.Exec(`INSERT INTO search_sources(id, name, url_template, enabled, sort, builtin)
			VALUES(?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING`,
			s.ID, s.Name, s.URLTemplate, util.BoolInt(s.Enabled), s.Sort, util.BoolInt(s.Builtin))
		if err != nil {
			return err
		}
	}
	_ = db.setDefault("app_display_name", "番剧订阅")
	_ = db.setDefault("app_english_name", "Anime RSS")
	_ = db.setDefault("maintainer", "Enfana5780")
	return nil
}

func (db *DB) setDefault(key, value string) error {
	_, err := db.SQL.Exec(`INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO NOTHING`, key, value)
	return err
}

func (db *DB) GetSetting(key string) string {
	var v string
	_ = db.SQL.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	return v
}

func (db *DB) SetSetting(key, value string) error {
	_, err := db.SQL.Exec(`INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (db *DB) AllSettings() map[string]string {
	out := map[string]string{}
	rows, err := db.SQL.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) == nil {
			out[k] = v
		}
	}
	return out
}

func (db *DB) Settings() model.Settings {
	m := db.AllSettings()
	i := func(k string, def int) int {
		v, err := strconv.Atoi(m[k])
		if err != nil {
			return def
		}
		return v
	}
	b := func(k string) bool { return m[k] == "true" || m[k] == "1" }
	return model.Settings{
		SaveRoot:            m["save_root"],
		MovieRoot:           m["movie_root"],
		DefaultTemplate:     m["default_template"],
		DailyCheck:          m["daily_check"],
		DefaultT:            m["default_t"],
		HighIntervalMin:     i("high_interval_min", 15),
		HiatusWeeks:         i("hiatus_weeks", 3),
		RequestTimeoutSec:   i("request_timeout_sec", 15),
		TorrentRatePerMin:   i("torrent_rate_per_min", 6),
		LogLevel:            m["log_level"],
		Theme:               m["theme"],
		AutoSwitchMirrors:   b("auto_switch_mirrors"),
		OnboardingDone:      b("onboarding_done"),
		MetadataPriority:    m["metadata_priority"],
		ProxyEnabled:        b("proxy_enabled"),
		ProxyPort:           i("proxy_port", 7890),
		ProxyControllerPort: i("proxy_controller_port", 9090),
		TMDBNotice:          m["tmdb_notice"],
		PostProcessEnabled:  b("postprocess_enabled"),
		RenameMode:          m["rename_mode"],
		RenameTemplate:      m["rename_template"],
		EmbyURL:             m["emby_url"],
		EmbyLibraryIDs:      m["emby_library_ids"],
		EmbyDelaySec:        i("emby_delay_sec", 10),
		CompletedRoot:       m["completed_root"],
		CompletedTemplate:   m["completed_template"],
		AutoMigrateFinished: b("auto_migrate_finished"),
		AutoReplace:         b("auto_replace"),
		NotifyTemplate:      m["notify_template"],
	}
}

func (db *DB) SaveSettings(s model.Settings) error {
	pairs := map[string]string{
		"save_root":            s.SaveRoot,
		"movie_root":           s.MovieRoot,
		"default_template":     s.DefaultTemplate,
		"daily_check":          s.DailyCheck,
		"default_t":            s.DefaultT,
		"high_interval_min":    strconv.Itoa(s.HighIntervalMin),
		"hiatus_weeks":         strconv.Itoa(s.HiatusWeeks),
		"request_timeout_sec":  strconv.Itoa(s.RequestTimeoutSec),
		"torrent_rate_per_min": strconv.Itoa(s.TorrentRatePerMin),
		"log_level":            s.LogLevel,
		"theme":                s.Theme,
		"auto_switch_mirrors":  boolStr(s.AutoSwitchMirrors),
		"onboarding_done":      boolStr(s.OnboardingDone),
		"metadata_priority":    s.MetadataPriority,
		// Proxy state, bound ports and notification template have dedicated writers.
		"tmdb_notice":           s.TMDBNotice,
		"postprocess_enabled":   boolStr(s.PostProcessEnabled),
		"rename_mode":           s.RenameMode,
		"rename_template":       s.RenameTemplate,
		"emby_url":              s.EmbyURL,
		"emby_library_ids":      s.EmbyLibraryIDs,
		"emby_delay_sec":        strconv.Itoa(s.EmbyDelaySec),
		"completed_root":        s.CompletedRoot,
		"completed_template":    s.CompletedTemplate,
		"auto_migrate_finished": boolStr(s.AutoMigrateFinished),
		"auto_replace":          boolStr(s.AutoReplace),
	}
	tx, err := db.SQL.Begin()
	if err != nil {
		return err
	}
	for k, v := range pairs {
		if _, err := tx.Exec(`INSERT INTO settings(key, value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// ---------- Sources ----------

func (db *DB) ListSources() ([]model.Source, error) {
	rows, err := db.SQL.Query(`SELECT id, kind, name, base_url, mirrors_json, enabled, is_default, proxy_mode, parser, interval_min, timeout_sec, health, COALESCE(last_ok_at,''), COALESCE(last_error,''), failure_count FROM sources ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Source{}
	for rows.Next() {
		var s model.Source
		var en, def int
		var mirrors string
		if err := rows.Scan(&s.ID, &s.Kind, &s.Name, &s.BaseURL, &mirrors, &en, &def, &s.ProxyMode, &s.Parser, &s.IntervalMin, &s.TimeoutSec, &s.Health, &s.LastOKAt, &s.LastError, &s.FailureCount); err != nil {
			return nil, err
		}
		s.Enabled, s.IsDefault = en == 1, def == 1
		_ = json.Unmarshal([]byte(mirrors), &s.Mirrors)
		if s.Mirrors == nil {
			s.Mirrors = []string{}
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (db *DB) GetSource(id string) (*model.Source, error) {
	list, err := db.ListSources()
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

func (db *DB) UpdateSource(s model.Source) error {
	mj, _ := json.Marshal(s.Mirrors)
	_, err := db.SQL.Exec(`UPDATE sources SET base_url=?, mirrors_json=?, enabled=?, is_default=?, proxy_mode=?, parser=?, interval_min=?, timeout_sec=?, updated_at=? WHERE id=?`,
		s.BaseURL, string(mj), util.BoolInt(s.Enabled), util.BoolInt(s.IsDefault), s.ProxyMode, s.Parser, s.IntervalMin, s.TimeoutSec, util.NowString(), s.ID)
	return err
}

func (db *DB) SetSourceHealth(id, health, errMsg string) error {
	now := util.NowString()
	_, err := db.SQL.Exec(`UPDATE sources SET health=?, last_ok_at=CASE WHEN ?='ok' THEN ? ELSE last_ok_at END, last_error=? WHERE id=?`, health, health, now, errMsg, id)
	return err
}

// ---------- Search sources ----------

func (db *DB) ListSearchSources() ([]model.SearchSource, error) {
	rows, err := db.SQL.Query(`SELECT id, name, url_template, enabled, sort, builtin FROM search_sources ORDER BY sort, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SearchSource{}
	for rows.Next() {
		var s model.SearchSource
		var en, bi int
		if err := rows.Scan(&s.ID, &s.Name, &s.URLTemplate, &en, &s.Sort, &bi); err != nil {
			return nil, err
		}
		s.Enabled, s.Builtin = en == 1, bi == 1
		out = append(out, s)
	}
	return out, rows.Err()
}

func (db *DB) SaveSearchSources(list []model.SearchSource) error {
	tx, err := db.SQL.Begin()
	if err != nil {
		return err
	}
	for _, s := range list {
		if !strings.Contains(s.URLTemplate, "%s") && s.ID != "bangumi_moe" {
			return fmt.Errorf("搜索模板必须包含 %%s：%s", s.Name)
		}
		if _, err := tx.Exec(`INSERT INTO search_sources(id,name,url_template,enabled,sort,builtin) VALUES(?,?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET name=excluded.name,url_template=excluded.url_template,enabled=excluded.enabled,sort=excluded.sort`, s.ID, s.Name, s.URLTemplate, util.BoolInt(s.Enabled), s.Sort, util.BoolInt(s.Builtin)); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// ---------- Metadata cache ----------

func (db *DB) CachePut(provider, key, payload string, ttl int, lastModified string) error {
	_, err := db.SQL.Exec(`INSERT INTO metadata_cache(provider,key,payload_json,fetched_at,ttl_seconds,last_modified) VALUES(?,?,?,?,?,?)
		ON CONFLICT(provider,key) DO UPDATE SET payload_json=excluded.payload_json,fetched_at=excluded.fetched_at,ttl_seconds=excluded.ttl_seconds,last_modified=excluded.last_modified`,
		provider, key, payload, util.NowString(), ttl, lastModified)
	return err
}

func (db *DB) CacheGet(provider, key string) (payload, fetchedAt, lastModified string, ttl int, ok bool) {
	err := db.SQL.QueryRow(`SELECT payload_json,fetched_at,ttl_seconds,last_modified FROM metadata_cache WHERE provider=? AND key=?`, provider, key).Scan(&payload, &fetchedAt, &ttl, &lastModified)
	return payload, fetchedAt, lastModified, ttl, err == nil
}

func (db *DB) CacheDelete(provider, key string) {
	_, _ = db.SQL.Exec(`DELETE FROM metadata_cache WHERE provider=? AND key=?`, provider, key)
}

func (db *DB) Cleanup() {
	cutRSS := time.Now().In(util.CST).AddDate(0, 0, -180).Format(time.RFC3339)
	cutDL := time.Now().In(util.CST).AddDate(0, 0, -365).Format(time.RFC3339)
	_, _ = db.SQL.Exec(`DELETE FROM rss_items WHERE first_seen_at < ? AND bangumi_id IS NULL AND subscription_id IS NULL AND id NOT IN (SELECT rss_item_id FROM download_records WHERE rss_item_id IS NOT NULL)`, cutRSS)
	_, _ = db.SQL.Exec(`DELETE FROM download_records WHERE created_at < ? AND subscription_id IS NULL AND status NOT IN ('sent','pending')`, cutDL)
	_, _ = db.SQL.Exec(`DELETE FROM metadata_cache WHERE provider NOT IN ('season','mikan_page') AND datetime(fetched_at) < datetime('now', '-' || ttl_seconds || ' seconds')`)
}

func (db *DB) RecordSourceFailure(id string) int {
	_, _ = db.SQL.Exec(`UPDATE sources SET failure_count=failure_count+1 WHERE id=?`, id)
	var n int
	_ = db.SQL.QueryRow(`SELECT failure_count FROM sources WHERE id=?`, id).Scan(&n)
	return n
}

func (db *DB) ResetSourceFailure(id string) {
	_, _ = db.SQL.Exec(`UPDATE sources SET failure_count=0 WHERE id=?`, id)
}

func (db *DB) SwitchSourceMirror(id string) (string, bool) {
	src, err := db.GetSource(id)
	if err != nil || len(src.Mirrors) == 0 {
		return "", false
	}
	next := src.Mirrors[0]
	rest := append(append([]string{}, src.Mirrors[1:]...), src.BaseURL)
	// Keep only valid http(s) mirror URLs.
	var clean []string
	for _, u := range rest {
		if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
			clean = append(clean, strings.TrimRight(u, "/"))
		}
	}
	if !strings.HasPrefix(next, "http://") && !strings.HasPrefix(next, "https://") {
		return "", false
	}
	next = strings.TrimRight(next, "/")
	mj, _ := json.Marshal(clean)
	_, err = db.SQL.Exec(`UPDATE sources SET base_url=?, mirrors_json=?, failure_count=0, updated_at=? WHERE id=?`, next, string(mj), util.NowString(), id)
	if err != nil {
		return "", false
	}
	return next, true
}
