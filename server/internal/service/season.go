package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/sources"
	"github.com/Enfana5780/anime-rss/internal/util"
)

var seasonNames = map[string]bool{"春": true, "夏": true, "秋": true, "冬": true}

func CurrentSeason(t time.Time) (int, string) {
	t = t.In(util.CST)
	m := int(t.Month())
	switch {
	case m <= 3:
		return t.Year(), "冬"
	case m <= 6:
		return t.Year(), "春"
	case m <= 9:
		return t.Year(), "夏"
	default:
		return t.Year(), "秋"
	}
}

func SeasonLabel(year int, season string) string { return fmt.Sprintf("%d %s", year, season) }

func (a *App) Season(ctx context.Context, year int, season string, refresh bool) ([]WeekRow, error) {
	if year < 2000 || year > 2100 {
		year, _ = CurrentSeason(time.Now())
	}
	if !seasonNames[season] {
		_, season = CurrentSeason(time.Now())
	}
	key := fmt.Sprintf("%d-%s", year, season)
	cacheKey := "season:" + key
	if a.DB.GetSetting("mikan_api_v1") != "false" {
		cacheKey = "api:" + a.SourceBase("mikan") + ":" + cacheKey
	}
	var cached []WeekRow
	if payload, _, _, _, ok := a.DB.CacheGet("season", cacheKey); ok {
		var rows []WeekRow
		if json.Unmarshal([]byte(payload), &rows) == nil && len(rows) == 9 {
			cached = rows
		}
	}
	if !refresh && cached != nil {
		a.decorateSeason(cached)
		return cached, nil
	}

	mikan, _ := a.Adapter("mikan")
	wp, ok := mikan.(sources.WeekProvider)
	if !ok {
		if cached != nil {
			a.decorateSeason(cached)
			return cached, nil
		}
		rows := a.seasonFromDB(year, season)
		a.decorateSeason(rows)
		return rows, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	if m, ok := mikan.(*sources.Mikan); ok {
		if err := a.waitProxyStartup(ctx, m.ProxyMode); err != nil {
			return nil, err
		}
	}
	items, err := wp.WeekTable(ctx, year, season)
	if err != nil {
		a.Log.Warnf("Mikan week table %s failed: %v", key, err)
		if cached != nil {
			a.decorateSeason(cached)
			return cached, nil
		}
		rows := a.seasonFromDB(year, season)
		for _, row := range rows {
			if len(row.Anime) > 0 {
				a.decorateSeason(rows)
				return rows, nil
			}
		}
		return nil, fmt.Errorf("周表加载失败，请检查蜜柑连接与代理设置")
	}
	labels := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六", "剧场版", "OVA"}
	rows := make([]WeekRow, 9)
	for i := 0; i < 9; i++ {
		rows[i] = WeekRow{Day: i, Label: labels[i], Anime: []model.Anime{}}
	}
	for _, it := range items {
		day := it.Weekday
		if day < 0 || day > 8 {
			continue
		}
		id, err := a.DB.UpsertWeekAnime(it.MikanID, it.Title, it.CoverURL, SeasonLabel(year, season), day, day)
		if err != nil {
			a.Log.Warnf("upsert week anime %d: %v", it.MikanID, err)
			continue
		}
		anime, err := a.DB.GetAnime(id)
		if err != nil {
			continue
		}
		anime.LastMikanUpdate = it.DateText
		rows[day].Anime = append(rows[day].Anime, *anime)
	}
	if b, err := json.Marshal(rows); err == nil {
		_ = a.DB.CachePut("season", cacheKey, string(b), 31536000, "")
	}
	a.decorateSeason(rows)
	return rows, nil
}

func (a *App) seasonFromDB(year int, season string) []WeekRow {
	rows := make([]WeekRow, 9)
	labels := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六", "剧场版", "OVA"}
	for i := 0; i < 9; i++ {
		rows[i] = WeekRow{Day: i, Label: labels[i], Anime: []model.Anime{}}
	}
	items, _ := a.DB.ListAnimeBySeason(SeasonLabel(year, season))
	for _, an := range items {
		day := an.WeekdayJST
		if day < 0 || day > 8 {
			continue
		}
		rows[day].Anime = append(rows[day].Anime, an)
	}
	return rows
}

func (a *App) decorateSeason(rows []WeekRow) {
	subs, _ := a.DB.ListSubscriptions()
	subByAnime := map[int64]bool{}
	states := map[int64]string{}
	for _, s := range subs {
		if s.AnimeID != nil {
			subByAnime[*s.AnimeID] = true
			states[*s.AnimeID] = s.AnimeStatus
		}
	}
	for i := range rows {
		for j := range rows[i].Anime {
			an := &rows[i].Anime[j]
			an.Subscribed = subByAnime[an.ID]
			if v := states[an.ID]; v != "" {
				an.Status = v
			}
			an.InArchive = an.Status == "archived"
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
