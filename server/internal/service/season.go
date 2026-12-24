package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Enfana5780/anime-rss/internal/httpclient"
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
	items, err := wp.WeekTable(ctx, year, season)
	if err != nil {
		a.Log.Warnf("Mikan week table %s failed: %v", key, err)
		if cached != nil {
			a.decorateSeason(cached)
			return cached, nil
		}
		rows := a.seasonFromDB(year, season)
		a.decorateSeason(rows)
		return rows, nil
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
		id, err := a.DB.UpsertWeekAnime(it.MikanID, it.Title, it.CoverURL, SeasonLabel(year, season), day, 0)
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
	go a.prefetchCovers(rows)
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

func (a *App) prefetchCovers(rows []WeekRow) {
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for i := range rows {
		for j := range rows[i].Anime {
			an := rows[i].Anime[j]
			if an.CoverFile != "" || an.CoverURL == "" {
				continue
			}
			wg.Add(1)
			sem <- struct{}{}
			go func(id int64) {
				defer wg.Done()
				defer func() { <-sem }()
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				_, _ = a.EnsureCover(ctx, id)
			}(an.ID)
		}
	}
	wg.Wait()
}

func (a *App) EnsureCover(ctx context.Context, animeID int64) (string, error) {
	an, err := a.DB.GetAnime(animeID)
	if err != nil {
		return "", err
	}
	if an.CoverFile != "" {
		p := filepath.Join(a.Cfg.CoverDir, an.CoverFile)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	if an.CoverURL == "" {
		return "", fmt.Errorf("没有封面地址")
	}
	a.coverSem <- struct{}{}
	defer func() { <-a.coverSem }()
	req, err := http.NewRequestWithContext(ctx, "GET", an.CoverURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", httpclient.DefaultUserAgent)
	resp, err := a.coverHTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("封面返回 %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	if len(body) < 16 || !(body[0] == 0x89 || body[0] == 0xFF || string(body[:4]) == "RIFF") {
		return "", fmt.Errorf("封面响应不是图片")
	}
	ext := ".jpg"
	ct := strings.ToLower(string(resp.Header.Get("Content-Type")))
	switch {
	case strings.Contains(ct, "webp"):
		ext = ".webp"
	case strings.Contains(ct, "png"):
		ext = ".png"
	}
	name := fmt.Sprintf("%d%s", an.ID, ext)
	p := filepath.Join(a.Cfg.CoverDir, name)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, body, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, p); err != nil {
		return "", err
	}
	if err := a.DB.SetAnimeCover(an.ID, name, an.CoverURL); err != nil {
		return "", err
	}
	for _, oldExt := range []string{".jpg", ".png", ".webp"} {
		if oldExt != ext {
			_ = os.Remove(filepath.Join(a.Cfg.CoverDir, fmt.Sprintf("%d%s", an.ID, oldExt)))
		}
	}
	return p, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
