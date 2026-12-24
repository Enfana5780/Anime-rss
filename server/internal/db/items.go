package db

import (
	"database/sql"
	"strings"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func (db *DB) UpsertRSSItem(it *model.RSSItem) (int64, bool, error) {
	if it.DedupeKey == "" {
		it.DedupeKey = it.InfoHash
	}
	if it.DedupeKey == "" {
		it.DedupeKey = it.GUID
	}
	if it.DedupeKey == "" {
		it.DedupeKey = it.RawTitle
	}
	var existing int64
	err := db.SQL.QueryRow(`SELECT id FROM rss_items WHERE source_id=? AND dedupe_key=?`, it.SourceID, it.DedupeKey).Scan(&existing)
	if err == sql.ErrNoRows {
		now := util.NowString()
		if it.FirstSeenAt == "" {
			it.FirstSeenAt = now
		}
		res, err := db.SQL.Exec(`INSERT INTO rss_items(source_id,infohash,dedupe_key,guid,subscription_id,bangumi_id,subgroup_key,raw_title,episode,episode_abs,version,season,resolution,lang,codec,kind,is_batch,torrent_url,size_bytes,published_at_cst,first_seen_at,moe_team_id,moe_torrent_id)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			it.SourceID, nullIfEmpty(it.InfoHash), it.DedupeKey, it.GUID, it.SubscriptionID, it.BangumiID, it.SubgroupKey, it.RawTitle, it.Episode, it.EpisodeAbs, it.Version, it.Season, it.Resolution, it.Lang, it.Codec, it.Kind, util.BoolInt(it.IsBatch), it.TorrentURL, it.SizeBytes, it.PublishedAtCST, it.FirstSeenAt, it.MoeTeamID, it.MoeTorrentID)
		if err != nil {
			return 0, false, err
		}
		it.ID, _ = res.LastInsertId()
		return it.ID, true, nil
	}
	if err != nil {
		return 0, false, err
	}
	it.ID = existing
	_, err = db.SQL.Exec(`UPDATE rss_items SET torrent_url=?,size_bytes=?,published_at_cst=?,raw_title=?,episode=?,episode_abs=?,version=?,resolution=?,lang=?,codec=?,kind=?,is_batch=?,subgroup_key=?,moe_team_id=?,moe_torrent_id=?,
		subscription_id=COALESCE(subscription_id,?), bangumi_id=COALESCE(bangumi_id,?) WHERE id=?`,
		it.TorrentURL, it.SizeBytes, it.PublishedAtCST, it.RawTitle, it.Episode, it.EpisodeAbs, it.Version, it.Resolution, it.Lang, it.Codec, it.Kind, util.BoolInt(it.IsBatch), it.SubgroupKey, it.MoeTeamID, it.MoeTorrentID,
		it.SubscriptionID, it.BangumiID, existing)
	return existing, false, err
}

func scanRSSItem(scanner interface{ Scan(...any) error }) (*model.RSSItem, error) {
	var it model.RSSItem
	var sub, bang sql.NullInt64
	var batch int
	err := scanner.Scan(&it.ID, &it.SourceID, &it.InfoHash, &it.DedupeKey, &it.GUID, &sub, &bang, &it.SubgroupKey, &it.RawTitle, &it.Episode, &it.EpisodeAbs, &it.Version, &it.Season, &it.Resolution, &it.Lang, &it.Codec, &it.Kind, &batch, &it.TorrentURL, &it.SizeBytes, &it.PublishedAtCST, &it.FirstSeenAt, &it.MoeTeamID, &it.MoeTorrentID)
	if err != nil {
		return nil, err
	}
	if sub.Valid {
		it.SubscriptionID = &sub.Int64
	}
	if bang.Valid {
		it.BangumiID = &bang.Int64
	}
	it.IsBatch = batch == 1
	return &it, nil
}

const rssItemCols = `id,source_id,COALESCE(infohash,''),dedupe_key,guid,subscription_id,bangumi_id,subgroup_key,raw_title,episode,episode_abs,version,season,resolution,lang,codec,kind,is_batch,torrent_url,size_bytes,published_at_cst,first_seen_at,moe_team_id,moe_torrent_id`

func (db *DB) ListRSSItems(animeID int64, source, subgroup string, limit int) ([]model.RSSItem, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	query := `SELECT ` + rssItemCols + ` FROM rss_items WHERE 1=1`
	var args []any
	if animeID > 0 {
		query += ` AND bangumi_id=?`
		args = append(args, animeID)
	}
	if source != "" {
		query += ` AND source_id=?`
		args = append(args, source)
	}
	if subgroup != "" {
		query += ` AND subgroup_key=?`
		args = append(args, subgroup)
	}
	query += ` ORDER BY published_at_cst DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := db.SQL.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.RSSItem{}
	for rows.Next() {
		it, err := scanRSSItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	for i := range out {
		out[i].Pushed = db.ItemPushed(out[i].InfoHash)
	}
	return out, nil
}

func (db *DB) ItemPushed(infohash string) bool {
	if infohash == "" {
		return false
	}
	var n int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM download_records WHERE infohash=? AND status IN ('sent','completed')`, infohash).Scan(&n)
	return n > 0
}

func (db *DB) ListSubscriptionItems(subID int64, limit int) ([]model.RSSItem, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := db.SQL.Query(`SELECT `+rssItemCols+` FROM rss_items WHERE subscription_id=? ORDER BY published_at_cst DESC, id DESC LIMIT ?`, subID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.RSSItem{}
	for rows.Next() {
		it, err := scanRSSItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *it)
	}
	return out, rows.Err()
}

func (db *DB) SubscriptionEpisodeRange(subID int64) (int, int) {
	var lo, hi sql.NullInt64
	_ = db.SQL.QueryRow(`SELECT MIN(e), MAX(e) FROM (
		SELECT CAST(episode AS INTEGER) AS e FROM download_records WHERE subscription_id=? AND status IN ('sent','completed') AND episode IS NOT NULL
		UNION ALL
		SELECT CAST(episode AS INTEGER) AS e FROM rss_items WHERE subscription_id=? AND is_batch=0 AND episode IS NOT NULL
	)`, subID, subID).Scan(&lo, &hi)
	if !lo.Valid || !hi.Valid {
		return 0, 0
	}
	return int(lo.Int64), int(hi.Int64)
}

func (db *DB) MarkItemSubscription(itemID, subID int64) {
	_, _ = db.SQL.Exec(`UPDATE rss_items SET subscription_id=? WHERE id=?`, subID, itemID)
}

// ---------- Download records ----------

func (db *DB) CreateDownloadRecord(r *model.DownloadRecord) (int64, error) {
	now := util.NowString()
	if r.CreatedAt == "" {
		r.CreatedAt = now
	}
	r.UpdatedAt = now
	if r.InfoHash != "" && r.SubscriptionID != nil {
		var existing int64
		err := db.SQL.QueryRow(`SELECT id FROM download_records WHERE subscription_id=? AND infohash=?`, *r.SubscriptionID, r.InfoHash).Scan(&existing)
		if err == nil {
			return existing, nil
		}
	}
	res, err := db.SQL.Exec(`INSERT INTO download_records(subscription_id,anime_id,source_id,infohash,rss_item_id,episode,status,reason,savepath,downloader_id,remote_id,error,created_at,updated_at,completed_at,local_path,postprocess_status,postprocess_error,not_before)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.SubscriptionID, r.AnimeID, r.SourceID, r.InfoHash, r.RSSItemID, r.Episode, r.Status, r.Reason, r.SavePath, r.DownloaderID, r.RemoteID, r.Error, r.CreatedAt, r.UpdatedAt, r.CompletedAt, r.LocalPath, r.PostprocessStatus, r.PostprocessError, r.NotBefore)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (db *DB) UpdateDownloadRecord(rec *model.DownloadRecord) error {
	// Retrying a failed push may attach the first working downloader.
	// A later duplicate must never erase a sent or completed record.
	_, err := db.SQL.Exec("UPDATE download_records SET status=?,reason=?,remote_id=?,error=?,updated_at=?,downloader_id=COALESCE(?,downloader_id),episode=?,savepath=? WHERE id=? AND status NOT IN ('sent','completed')",
		rec.Status, rec.Reason, rec.RemoteID, rec.Error, util.NowString(), rec.DownloaderID, rec.Episode, rec.SavePath, rec.ID)
	return err
}

func (db *DB) GetDownloadRecord(id int64) (*model.DownloadRecord, error) {
	var r model.DownloadRecord
	var sub, anime, item, dl sql.NullInt64
	err := db.SQL.QueryRow(`SELECT id,subscription_id,anime_id,source_id,infohash,rss_item_id,episode,status,reason,savepath,downloader_id,remote_id,error,created_at,updated_at,completed_at,local_path,postprocess_status,postprocess_error,not_before FROM download_records WHERE id=?`, id).
		Scan(&r.ID, &sub, &anime, &r.SourceID, &r.InfoHash, &item, &r.Episode, &r.Status, &r.Reason, &r.SavePath, &dl, &r.RemoteID, &r.Error, &r.CreatedAt, &r.UpdatedAt, &r.CompletedAt, &r.LocalPath, &r.PostprocessStatus, &r.PostprocessError, &r.NotBefore)
	if err != nil {
		return nil, err
	}
	if sub.Valid {
		r.SubscriptionID = &sub.Int64
	}
	if anime.Valid {
		r.AnimeID = &anime.Int64
	}
	if item.Valid {
		r.RSSItemID = &item.Int64
	}
	if dl.Valid {
		r.DownloaderID = &dl.Int64
	}
	return &r, nil
}

func (db *DB) ListDownloadRecords(status, downloader string, limit int) ([]model.DownloadRecord, error) {
	if limit <= 0 || limit > 2000 {
		limit = 300
	}
	q := `SELECT d.id,d.subscription_id,d.anime_id,d.source_id,d.infohash,d.rss_item_id,d.episode,d.status,d.reason,d.savepath,d.downloader_id,d.remote_id,d.error,d.created_at,d.updated_at,d.completed_at,d.local_path,d.postprocess_status,d.postprocess_error,d.not_before,
		COALESCE(a.title_cn,a.title,''),COALESCE(dl.name,''),COALESCE(ri.raw_title,'')
		FROM download_records d LEFT JOIN anime a ON a.id=d.anime_id LEFT JOIN downloaders dl ON dl.id=d.downloader_id LEFT JOIN rss_items ri ON ri.id=d.rss_item_id WHERE 1=1`
	var args []any
	if status != "" {
		q += ` AND d.status=?`
		args = append(args, status)
	}
	if downloader != "" {
		q += ` AND d.downloader_id=?`
		args = append(args, downloader)
	}
	q += ` ORDER BY d.id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := db.SQL.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.DownloadRecord{}
	for rows.Next() {
		var r model.DownloadRecord
		var sub, anime, item, dl sql.NullInt64
		if err := rows.Scan(&r.ID, &sub, &anime, &r.SourceID, &r.InfoHash, &item, &r.Episode, &r.Status, &r.Reason, &r.SavePath, &dl, &r.RemoteID, &r.Error, &r.CreatedAt, &r.UpdatedAt, &r.CompletedAt, &r.LocalPath, &r.PostprocessStatus, &r.PostprocessError, &r.NotBefore, &r.AnimeTitle, &r.DownloaderName, &r.RawTitle); err != nil {
			return nil, err
		}
		if sub.Valid {
			r.SubscriptionID = &sub.Int64
		}
		if anime.Valid {
			r.AnimeID = &anime.Int64
		}
		if item.Valid {
			r.RSSItemID = &item.Int64
		}
		if dl.Valid {
			r.DownloaderID = &dl.Int64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (db *DB) HasDownload(subID int64, infohash string) bool {
	if infohash == "" {
		return false
	}
	var n int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM download_records WHERE subscription_id=? AND infohash=? AND status IN ('sent','completed')`, subID, infohash).Scan(&n)
	return n > 0
}

func (db *DB) CountDownloads() int {
	var n int
	_ = db.SQL.QueryRow(`SELECT COUNT(*) FROM download_records`).Scan(&n)
	return n
}

func (db *DB) GetRSSItem(id int64) (*model.RSSItem, error) {
	row := db.SQL.QueryRow(`SELECT `+rssItemCols+` FROM rss_items WHERE id=?`, id)
	return scanRSSItem(row)
}

func (db *DB) ListRSSItemsByIDs(ids []int64) ([]model.RSSItem, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	ph := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		ph[i] = "?"
		args[i] = id
	}
	rows, err := db.SQL.Query(`SELECT `+rssItemCols+` FROM rss_items WHERE id IN (`+strings.Join(ph, ",")+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.RSSItem
	for rows.Next() {
		it, err := scanRSSItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *it)
	}
	return out, rows.Err()
}

func (db *DB) DownloadedEpisodes(subID int64) map[int]bool {
	out := map[int]bool{}
	rows, err := db.SQL.Query(`SELECT DISTINCT CAST(episode AS INTEGER) FROM download_records WHERE subscription_id=? AND status IN ('sent','completed') AND episode IS NOT NULL`, subID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var e int
		if rows.Scan(&e) == nil {
			out[e] = true
		}
	}
	return out
}

func (db *DB) RecordsForSubscription(subID int64) ([]model.DownloadRecord, error) {
	return db.ListDownloadRecordsBySub(subID)
}

func (db *DB) ListDownloadRecordsBySub(subID int64) ([]model.DownloadRecord, error) {
	rows, err := db.SQL.Query(`SELECT id,subscription_id,anime_id,source_id,infohash,rss_item_id,episode,status,reason,savepath,downloader_id,remote_id,error,created_at,updated_at,completed_at,local_path,postprocess_status,postprocess_error,not_before FROM download_records WHERE subscription_id=? ORDER BY id DESC`, subID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.DownloadRecord
	for rows.Next() {
		var r model.DownloadRecord
		var sub, anime, item, dl sql.NullInt64
		if err := rows.Scan(&r.ID, &sub, &anime, &r.SourceID, &r.InfoHash, &item, &r.Episode, &r.Status, &r.Reason, &r.SavePath, &dl, &r.RemoteID, &r.Error, &r.CreatedAt, &r.UpdatedAt, &r.CompletedAt, &r.LocalPath, &r.PostprocessStatus, &r.PostprocessError, &r.NotBefore); err != nil {
			return nil, err
		}
		if sub.Valid {
			r.SubscriptionID = &sub.Int64
		}
		if anime.Valid {
			r.AnimeID = &anime.Int64
		}
		if item.Valid {
			r.RSSItemID = &item.Int64
		}
		if dl.Valid {
			r.DownloaderID = &dl.Int64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (db *DB) ListSPItems(limit int) ([]model.RSSItem, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := db.SQL.Query(`SELECT `+rssItemCols+` FROM rss_items WHERE kind IN ('sp','movie','ova') ORDER BY published_at_cst DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.RSSItem
	for rows.Next() {
		it, err := scanRSSItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	for i := range out {
		out[i].Pushed = db.ItemPushed(out[i].InfoHash)
	}
	return out, nil
}

func (db *DB) ListSentRecordsBefore(limit int, before int64) ([]model.DownloadRecord, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := db.SQL.Query(`SELECT id,subscription_id,anime_id,source_id,infohash,rss_item_id,episode,status,reason,savepath,downloader_id,remote_id,error,created_at,updated_at,completed_at,local_path,postprocess_status,postprocess_error,not_before FROM download_records WHERE status='sent' AND (?=0 OR id<?) ORDER BY id DESC LIMIT ?`, before, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.DownloadRecord
	for rows.Next() {
		var r model.DownloadRecord
		var sub, anime, item, dl sql.NullInt64
		if err := rows.Scan(&r.ID, &sub, &anime, &r.SourceID, &r.InfoHash, &item, &r.Episode, &r.Status, &r.Reason, &r.SavePath, &dl, &r.RemoteID, &r.Error, &r.CreatedAt, &r.UpdatedAt, &r.CompletedAt, &r.LocalPath, &r.PostprocessStatus, &r.PostprocessError, &r.NotBefore); err != nil {
			return nil, err
		}
		if sub.Valid {
			r.SubscriptionID = &sub.Int64
		}
		if anime.Valid {
			r.AnimeID = &anime.Int64
		}
		if item.Valid {
			r.RSSItemID = &item.Int64
		}
		if dl.Valid {
			r.DownloaderID = &dl.Int64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (db *DB) MarkDownloadCompleted(id int64, localPath string) error {
	now := util.NowString()
	_, err := db.SQL.Exec(`UPDATE download_records SET status='completed',completed_at=?,local_path=?,updated_at=? WHERE id=? AND status='sent'`, now, localPath, now, id)
	return err
}

func (db *DB) SetPostprocessStatus(id int64, status, errMsg string) error {
	_, err := db.SQL.Exec(`UPDATE download_records SET postprocess_status=?,postprocess_error=?,updated_at=? WHERE id=?`, status, errMsg, util.NowString(), id)
	return err
}

func (db *DB) SetRecordNotBefore(id int64, when string, reason string) error {
	_, err := db.SQL.Exec(`UPDATE download_records SET not_before=?,reason=?,updated_at=? WHERE id=?`, when, reason, util.NowString(), id)
	return err
}

func (db *DB) ListPendingForDispatch(now string, limit int) ([]model.DownloadRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := db.SQL.Query(`SELECT id,subscription_id,anime_id,source_id,infohash,rss_item_id,episode,status,reason,savepath,downloader_id,remote_id,error,created_at,updated_at,completed_at,local_path,postprocess_status,postprocess_error,not_before FROM download_records WHERE status='pending' AND (subscription_id IS NULL OR subscription_id IN (SELECT s.id FROM subscriptions s LEFT JOIN anime a ON a.id=s.anime_id WHERE s.enabled=1 AND COALESCE(a.status,'')!='archived')) AND (not_before='' OR not_before<=?) ORDER BY id LIMIT ?`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.DownloadRecord
	for rows.Next() {
		var r model.DownloadRecord
		var sub, anime, item, dl sql.NullInt64
		if err := rows.Scan(&r.ID, &sub, &anime, &r.SourceID, &r.InfoHash, &item, &r.Episode, &r.Status, &r.Reason, &r.SavePath, &dl, &r.RemoteID, &r.Error, &r.CreatedAt, &r.UpdatedAt, &r.CompletedAt, &r.LocalPath, &r.PostprocessStatus, &r.PostprocessError, &r.NotBefore); err != nil {
			return nil, err
		}
		if sub.Valid {
			r.SubscriptionID = &sub.Int64
		}
		if anime.Valid {
			r.AnimeID = &anime.Int64
		}
		if item.Valid {
			r.RSSItemID = &item.Int64
		}
		if dl.Valid {
			r.DownloaderID = &dl.Int64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (db *DB) UpdateDownloaderLastError(id int64, msg string) {
	_, _ = db.SQL.Exec(`UPDATE downloaders SET last_error=? WHERE id=?`, msg, id)
}

func (db *DB) EpisodeRecordVersions(subID int64) map[int]int {
	out := map[int]int{}
	rows, err := db.SQL.Query(`SELECT CAST(d.episode AS INTEGER), COALESCE(MAX(ri.version),0)
		FROM download_records d LEFT JOIN rss_items ri ON ri.id=d.rss_item_id
		WHERE d.subscription_id=? AND d.status IN ('sent','completed') AND d.episode IS NOT NULL GROUP BY CAST(d.episode AS INTEGER)`, subID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var ep, v int
		if rows.Scan(&ep, &v) == nil {
			out[ep] = v
		}
	}
	return out
}
