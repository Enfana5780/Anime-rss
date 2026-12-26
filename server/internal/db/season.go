package db

import (
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func (d *DB) FinalCandidates() ([]int64, error) {
	rows, err := d.SQL.Query(`SELECT DISTINCT a.id FROM anime a
        JOIN subscriptions s ON s.anime_id=a.id
        JOIN download_records r ON ` + seasonRecordJoin + `
        LEFT JOIN rss_items i ON i.id=r.rss_item_id
        WHERE a.status!='archived' AND (s.enabled=1 OR a.status='finished')
        AND (a.total_episodes=0 OR r.episode=a.total_episodes) AND ` + completedRegularEpisode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// Deleting a subscription leaves its downloads with the old subscription ID.
// Only reuse a proven completion for the exact anime and sole replacement,
// never share evidence between parallel subscriptions or unrelated tasks.
const seasonRecordJoin = `(r.subscription_id=s.id OR (
    r.anime_id=s.anime_id AND r.subscription_id IS NOT NULL AND r.status='completed'
    AND (r.source_id='' OR r.source_id=s.source_id)
    AND NOT EXISTS (SELECT 1 FROM download_records own WHERE own.subscription_id=s.id AND own.status IN ('sent','completed'))
    AND NOT EXISTS (SELECT 1 FROM subscriptions old WHERE old.id=r.subscription_id)
    AND NOT EXISTS (SELECT 1 FROM subscriptions other WHERE other.anime_id=s.anime_id AND other.id<>s.id)
))`

func (d *DB) SetMissingTotal(id int64, total int) error {
	_, e := d.SQL.Exec("UPDATE anime SET total_episodes=? WHERE id=? AND total_episodes=0 AND status!='archived' AND ?>0", total, id, total)
	return e
}

// Keep the upgrade scan and the live completion check on the same evidence.
const completedRegularEpisode = `r.status='completed' AND r.episode>0 AND r.episode=CAST(r.episode AS INTEGER)
    AND COALESCE(i.is_batch,0)=0 AND COALESCE(i.kind,'tv') IN ('tv','')`

func (d *DB) LatestCompletedEpisode(animeID int64) (int, error) {
	var ep int
	err := d.SQL.QueryRow(`SELECT COALESCE(MAX(CAST(r.episode AS INTEGER)),0)
        FROM subscriptions s JOIN download_records r ON `+seasonRecordJoin+`
        LEFT JOIN rss_items i ON i.id=r.rss_item_id
        WHERE s.anime_id=? AND s.enabled=1 AND `+completedRegularEpisode, animeID).Scan(&ep)
	return ep, err
}

// Download records store season-relative numbers. A manually restored
// subscription must not be archived again on the basis of the old finale.
func (d *DB) CompletedSeason(id int64, total int) (map[int]bool, bool, error) {
	rows, err := d.SQL.Query("SELECT r.episode, r.completed_at, s.status_changed_at, s.created_at FROM download_records r JOIN subscriptions s ON "+seasonRecordJoin+" LEFT JOIN rss_items i ON i.id=r.rss_item_id WHERE s.id=? AND "+completedRegularEpisode, id)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	have := map[int]bool{}
	ready := false
	for rows.Next() {
		var ep float64
		var at, changed, created string
		if err := rows.Scan(&ep, &at, &changed, &created); err != nil {
			return nil, false, err
		}
		if ep != float64(int(ep)) {
			continue
		}
		have[int(ep)] = true
		completed, _ := util.ParseTime(at)
		restored, _ := util.ParseTime(changed)
		if int(ep) == total && (changed == "" || changed == created || completed.After(restored)) {
			ready = true
		}
	}
	return have, ready, rows.Err()
}

func (d *DB) SetConfirmedTotal(id int64, total int) error {
	_, err := d.SQL.Exec("UPDATE anime SET total_episodes=?,metadata_fetched_at=? WHERE id=? AND status!='archived'", total, util.NowString(), id)
	return err
}

const seasonBusySQL = `SELECT COUNT(*) FROM download_records WHERE anime_id=? AND (status='sent' OR (status='pending' AND (subscription_id IS NULL OR EXISTS (SELECT 1 FROM subscriptions s WHERE s.id=download_records.subscription_id))) OR (status='completed' AND postprocess_status='' AND completed_at!='' AND datetime(completed_at)>datetime('now','-10 minutes')))`

// Avoid repeating Bangumi requests while another task still blocks archiving.
// ArchiveSeason repeats this check inside the transaction.
func (d *DB) SeasonBusy(id int64) (bool, error) {
	var busy int
	err := d.SQL.QueryRow(seasonBusySQL, id).Scan(&busy)
	return busy > 0, err
}

func (d *DB) ArchiveSeason(an *model.Anime) (bool, error) {
	tx, err := d.SQL.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var busy int
	err = tx.QueryRow(seasonBusySQL, an.ID).Scan(&busy)
	if err != nil || busy > 0 {
		return false, err
	}
	at := util.NowString()
	res, err := tx.Exec("UPDATE anime SET status='archived',updated_at=? WHERE id=? AND status=? AND total_episodes=?", at, an.ID, an.Status, an.TotalEpisodes)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return false, err
	}
	if _, err := tx.Exec("INSERT OR IGNORE INTO subscription_archives SELECT id FROM subscriptions WHERE anime_id=?", an.ID); err != nil {
		return false, err
	}
	if _, err := tx.Exec("UPDATE subscriptions SET enabled=0,status_changed_at=? WHERE anime_id=?", at, an.ID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`UPDATE schedule SET state='DAILY',next_poll_at='',missed_weeks=0,missed_week_key=''
        WHERE subscription_id IN (SELECT id FROM subscriptions WHERE anime_id=?)`, an.ID); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// Manual archiving is per subscription. Only mark the anime when every
// associated subscription is archived, including disabled subscriptions.
func (d *DB) SetArchived(sub *model.Subscription, archived bool, at string) error {
	tx, err := d.SQL.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE subscriptions SET enabled=?,status_changed_at=? WHERE id=?", util.BoolInt(!archived), at, sub.ID); err != nil {
		return err
	}
	if archived {
		if _, err = tx.Exec("INSERT OR IGNORE INTO subscription_archives(subscription_id) VALUES(?)", sub.ID); err != nil {
			return err
		}
		if sub.AnimeID != nil {
			_, err = tx.Exec(`UPDATE anime SET status='archived',updated_at=? WHERE id=? AND NOT EXISTS
                (SELECT 1 FROM subscriptions s WHERE s.anime_id=anime.id AND s.id NOT IN (SELECT subscription_id FROM subscription_archives))`, at, *sub.AnimeID)
		}
	} else {
		if _, err = tx.Exec("DELETE FROM subscription_archives WHERE subscription_id=?", sub.ID); err != nil {
			return err
		}
		if sub.AnimeID != nil {
			if _, err = tx.Exec("UPDATE anime SET status='airing',updated_at=? WHERE id=? AND status IN ('archived','finished')", at, *sub.AnimeID); err != nil {
				return err
			}
		}
		_, err = tx.Exec("UPDATE schedule SET state='DAILY',next_poll_at=?,pause_until='' WHERE subscription_id=?", util.NowString(), sub.ID)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
