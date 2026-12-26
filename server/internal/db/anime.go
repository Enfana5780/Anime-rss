package db

import (
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func nullInt(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

// UpsertWeekAnime creates or updates a lightweight anime record from a Mikan
// week-table card. It never overwrites richer Bangumi metadata.
func (db *DB) UpsertWeekAnime(mikanID int64, title, coverURL, seasonLabel string, weekdayJST, kind int) (int64, error) {
	var id int64
	err := db.SQL.QueryRow(`SELECT id FROM anime WHERE mikan_bangumi_id = ?`, mikanID).Scan(&id)
	if err == nil {
		kindName := "tv"
		if weekdayJST == 7 {
			kindName = "movie"
		} else if weekdayJST == 8 {
			kindName = "ova"
		}
		_, err = db.SQL.Exec(`UPDATE anime SET title=?, cover_url=?, season_label=?, weekday_jst=?, kind=?, updated_at=? WHERE id=?`,
			title, coverURL, seasonLabel, weekdayJST, kindName, util.NowString(), id)
		return id, err
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	now := util.NowString()
	kindName := "tv"
	if kind == 7 {
		kindName = "movie"
	} else if kind == 8 {
		kindName = "ova"
	}
	res, err := db.SQL.Exec(`INSERT INTO anime(mikan_bangumi_id,title,title_cn,cover_url,season_label,weekday_jst,status,kind,created_at,updated_at)
		VALUES(?,?,?,?,?,?,'airing',?,?,?)`, mikanID, title, title, coverURL, seasonLabel, weekdayJST, kindName, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func scanAnime(scanner interface{ Scan(...any) error }) (*model.Anime, error) {
	var a model.Anime
	var bgm, mikan sql.NullInt64
	err := scanner.Scan(&a.ID, &bgm, &mikan, &a.MoeTagID, &a.Title, &a.TitleCN, &a.TitleJP, &a.AliasesJSON,
		&a.SeasonLabel, &a.WeekdayJST, &a.AirStart, &a.EndDate, &a.TotalEpisodes, &a.Status,
		&a.CoverFile, &a.CoverURL, &a.Summary, &a.OfficialSite, &a.MetadataFetchedAt, &a.LastMikanUpdate, &a.CreatedAt, &a.UpdatedAt, &a.Kind)
	if err != nil {
		return nil, err
	}
	if bgm.Valid {
		a.BGMSubjectID = bgm.Int64
	}
	if mikan.Valid {
		a.MikanBangumiID = mikan.Int64
	}
	a.UnmarshalAliases()
	return &a, nil
}

const animeCols = `id,bgm_subject_id,mikan_bangumi_id,COALESCE(moe_tag_id,''),title,title_cn,title_jp,aliases_json,season_label,weekday_jst,air_start,end_date,total_episodes,status,cover_file,cover_url,summary,official_site,metadata_fetched_at,last_mikan_update,created_at,updated_at,kind`

func (db *DB) GetAnime(id int64) (*model.Anime, error) {
	row := db.SQL.QueryRow(`SELECT `+animeCols+` FROM anime WHERE id=?`, id)
	a, err := scanAnime(row)
	if err != nil {
		return nil, err
	}
	a.Subgroups, _ = db.ListSubgroups(a.ID)
	return a, nil
}

func (db *DB) GetAnimeByBGM(bgmID int64) (*model.Anime, error) {
	row := db.SQL.QueryRow(`SELECT `+animeCols+` FROM anime WHERE bgm_subject_id=?`, bgmID)
	a, err := scanAnime(row)
	if err != nil {
		return nil, err
	}
	a.Subgroups, _ = db.ListSubgroups(a.ID)
	return a, nil
}

func (db *DB) GetAnimeByMikan(mikanID int64) (*model.Anime, error) {
	row := db.SQL.QueryRow(`SELECT `+animeCols+` FROM anime WHERE mikan_bangumi_id=?`, mikanID)
	return scanAnime(row)
}

func (db *DB) GetAnimeByMoeTag(tagID string) (*model.Anime, error) {
	row := db.SQL.QueryRow(`SELECT `+animeCols+` FROM anime WHERE moe_tag_id=?`, tagID)
	return scanAnime(row)
}

func (db *DB) CreateAnime(a *model.Anime) (int64, error) {
	if a.Status == "" {
		a.Status = "airing"
	}
	if a.Kind == "" {
		a.Kind = "tv"
	}
	now := util.NowString()
	a.CreatedAt, a.UpdatedAt = now, now
	if a.AliasesJSON == "" {
		b, _ := json.Marshal(a.Aliases)
		a.AliasesJSON = string(b)
	}
	res, err := db.SQL.Exec(`INSERT INTO anime(bgm_subject_id,mikan_bangumi_id,moe_tag_id,title,title_cn,title_jp,aliases_json,season_label,weekday_jst,air_start,end_date,total_episodes,status,cover_file,cover_url,summary,official_site,metadata_fetched_at,last_mikan_update,created_at,updated_at,kind)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		nullInt(a.BGMSubjectID), nullInt(a.MikanBangumiID), nullIfEmpty(a.MoeTagID), a.Title, a.TitleCN, a.TitleJP, a.AliasesJSON,
		a.SeasonLabel, a.WeekdayJST, a.AirStart, a.EndDate, a.TotalEpisodes, a.Status, a.CoverFile, a.CoverURL, a.Summary,
		a.OfficialSite, a.MetadataFetchedAt, a.LastMikanUpdate, a.CreatedAt, a.UpdatedAt, a.Kind)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (db *DB) UpdateAnime(a *model.Anime) error {
	a.UpdatedAt = util.NowString()
	b, _ := json.Marshal(a.Aliases)
	kind := a.Kind
	if kind == "" {
		kind = "tv"
	}
	_, err := db.SQL.Exec(`UPDATE anime SET bgm_subject_id=?, mikan_bangumi_id=?, moe_tag_id=?, title=?, title_cn=?, title_jp=?, aliases_json=?, season_label=?, weekday_jst=?, air_start=?, end_date=?, total_episodes=?, cover_file=?, cover_url=?, summary=?, official_site=?, metadata_fetched_at=?, last_mikan_update=?, updated_at=?, kind=? WHERE id=?`,
		nullInt(a.BGMSubjectID), nullInt(a.MikanBangumiID), nullIfEmpty(a.MoeTagID), a.Title, a.TitleCN, a.TitleJP, string(b),
		a.SeasonLabel, a.WeekdayJST, a.AirStart, a.EndDate, a.TotalEpisodes, a.CoverFile, a.CoverURL, a.Summary,
		a.OfficialSite, a.MetadataFetchedAt, a.LastMikanUpdate, a.UpdatedAt, kind, a.ID)
	return err
}

func (db *DB) UpdateAnimeStatus(id int64, status string) error {
	_, err := db.SQL.Exec(`UPDATE anime SET status=?, updated_at=? WHERE id=? AND status!='archived'`, status, util.NowString(), id)
	return err
}

func (db *DB) SetAnimeCover(id int64, file, url string) error {
	_, err := db.SQL.Exec(`UPDATE anime SET cover_file=?, cover_url=?, updated_at=? WHERE id=?`, file, url, util.NowString(), id)
	return err
}

func (db *DB) SetAnimeMikanID(id, mikanID int64) error {
	_, err := db.SQL.Exec(`UPDATE anime SET mikan_bangumi_id=?, updated_at=? WHERE id=?`, mikanID, util.NowString(), id)
	return err
}

func (db *DB) SetAnimeBGMID(id, bgmID int64) error {
	_, err := db.SQL.Exec(`UPDATE anime SET bgm_subject_id=?, updated_at=? WHERE id=?`, bgmID, util.NowString(), id)
	return err
}

func (db *DB) SetAnimeMoeTag(id int64, tagID string) error {
	_, err := db.SQL.Exec(`UPDATE anime SET moe_tag_id=?, updated_at=? WHERE id=?`, tagID, util.NowString(), id)
	return err
}

func (db *DB) ListAnimeBySeason(seasonLabel string) ([]model.Anime, error) {
	rows, err := db.SQL.Query(`SELECT `+animeCols+` FROM anime WHERE season_label=? ORDER BY weekday_jst, title`, seasonLabel)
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

func (db *DB) ListAllAnime() ([]model.Anime, error) {
	rows, err := db.SQL.Query(`SELECT ` + animeCols + ` FROM anime ORDER BY id`)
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

// ---------- Subgroups ----------

func (db *DB) UpsertSubgroup(sg *model.Subgroup) error {
	_, err := db.SQL.Exec(`INSERT INTO subgroups(anime_id,source,subgroup_key,name,source_group_id,priority,latest_date,item_count)
		VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(anime_id,source,subgroup_key) DO UPDATE SET name=excluded.name,source_group_id=excluded.source_group_id,latest_date=excluded.latest_date,item_count=excluded.item_count`,
		sg.AnimeID, sg.Source, sg.SubgroupKey, sg.Name, sg.SourceGroupID,
		sg.Priority, sg.LatestDate, sg.ItemCount)
	return err
}

func (db *DB) ListSubgroups(animeID int64) ([]model.Subgroup, error) {
	rows, err := db.SQL.Query(`SELECT id,anime_id,source,subgroup_key,name,source_group_id,priority,latest_date,item_count FROM subgroups WHERE anime_id=? ORDER BY priority, name`, animeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Subgroup{}
	for rows.Next() {
		var s model.Subgroup
		if err := rows.Scan(&s.ID, &s.AnimeID, &s.Source, &s.SubgroupKey, &s.Name, &s.SourceGroupID, &s.Priority, &s.LatestDate, &s.ItemCount); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (db *DB) FindSubgroup(animeID int64, source, key string) (*model.Subgroup, error) {
	var s model.Subgroup
	err := db.SQL.QueryRow(`SELECT id,anime_id,source,subgroup_key,name,source_group_id,priority,latest_date,item_count FROM subgroups WHERE anime_id=? AND source=? AND subgroup_key=?`,
		animeID, source, key).Scan(&s.ID, &s.AnimeID, &s.Source, &s.SubgroupKey, &s.Name, &s.SourceGroupID, &s.Priority, &s.LatestDate, &s.ItemCount)
	return &s, err
}

func (db *DB) SaveTeamName(source, teamID, name, norm string) {
	if teamID == "" || name == "" {
		return
	}
	_, _ = db.SQL.Exec(`INSERT INTO team_names(source,team_id,name,name_normalized) VALUES(?,?,?,?)
		ON CONFLICT(source,team_id) DO UPDATE SET name=excluded.name,name_normalized=excluded.name_normalized`, source, teamID, name, norm)
}

func (db *DB) TeamName(source, teamID string) string {
	var name string
	_ = db.SQL.QueryRow(`SELECT name FROM team_names WHERE source=? AND team_id=?`, source, teamID).Scan(&name)
	return name
}

func nullIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func (db *DB) ClearAnimeCovers() error {
	_, err := db.SQL.Exec(`UPDATE anime SET cover_file=''`)
	return err
}
