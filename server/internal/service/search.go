package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Enfana5780/anime-rss/internal/metadata"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/sources"
	"github.com/Enfana5780/anime-rss/internal/titleparser"
	"github.com/Enfana5780/anime-rss/internal/util"
)

type AnimeCandidate struct {
	metadata.SearchCandidate
	AnimeID    int64 `json:"anime_id,omitempty"`
	Subscribed bool  `json:"subscribed"`
}

type ResourceSearchRequest struct {
	Keyword          string   `json:"keyword"`
	AnimeID          int64    `json:"anime_id"`
	Names            []string `json:"names"`
	IncludeUnmatched bool     `json:"include_unmatched"`
}

type ResourceSearchResponse struct {
	Items   []model.RSSItem `json:"items"`
	Sources []string        `json:"sources"`
	Errors  []string        `json:"errors,omitempty"`
}

func (a *App) SearchAnime(ctx context.Context, keyword string) ([]AnimeCandidate, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, fmt.Errorf("请输入番名或关键词")
	}
	cands, err := a.Bangumi.Search(ctx, keyword)
	if err != nil {
		// Bangumi is the primary metadata source; return a helpful error rather
		// than silently inventing IDs.
		return nil, fmt.Errorf("Bangumi 检索失败：%w", err)
	}
	subs, _ := a.DB.ListSubscriptions()
	subByAnime := map[int64]bool{}
	for _, s := range subs {
		if s.AnimeID != nil {
			subByAnime[*s.AnimeID] = true
		}
	}
	out := make([]AnimeCandidate, 0, len(cands))
	for _, c := range cands {
		item := AnimeCandidate{SearchCandidate: c}
		if an, err := a.DB.GetAnimeByBGM(c.ID); err == nil {
			item.AnimeID = an.ID
			item.Subscribed = subByAnime[an.ID]
		}
		out = append(out, item)
	}
	return out, nil
}

func (a *App) CreateAnimeFromBGM(ctx context.Context, bgmID int64) (*model.Anime, error) {
	if an, err := a.DB.GetAnimeByBGM(bgmID); err == nil {
		return an, nil
	}
	subject, err := a.Bangumi.Subject(ctx, bgmID, false)
	if err != nil {
		return nil, err
	}
	an := &model.Anime{
		BGMSubjectID:  bgmID,
		Title:         subject.NameCN,
		TitleCN:       subject.NameCN,
		TitleJP:       subject.Name,
		AirStart:      subject.Date,
		EndDate:       subject.EndDate,
		TotalEpisodes: subject.TotalEpisodes,
		WeekdayJST:    subject.WeekdayJST,
		Status:        "airing",
		Summary:       subject.Summary,
		OfficialSite:  subject.OfficialSite,
		Aliases:       subject.Aliases,
	}
	if an.Title == "" {
		an.Title = subject.Name
	}
	if subject.Images["large"] != "" {
		an.CoverURL = subject.Images["large"]
	} else if subject.Images["common"] != "" {
		an.CoverURL = subject.Images["common"]
	}
	an.MetadataFetchedAt = util.NowString()
	id, err := a.DB.CreateAnime(an)
	if err != nil {
		return nil, err
	}
	an.ID = id
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = a.EnsureCover(ctx, id)
	}()
	return an, nil
}

func (a *App) CreateAnimeFromMikan(ctx context.Context, mikanID int64) (*model.Anime, error) {
	if an, err := a.DB.GetAnimeByMikan(mikanID); err == nil {
		return a.GetAnimeDetail(ctx, an.ID, false)
	}
	page, _, err := a.fetchMikanPage(ctx, mikanID, false)
	if err != nil {
		return nil, err
	}
	an := &model.Anime{
		MikanBangumiID: mikanID,
		TotalEpisodes:  page.TotalEpisodes,
		Kind:           kindFromPlatform("", page.Title),
		Title:          page.Title,
		TitleCN:        page.Title,
		WeekdayJST:     page.WeekdayJST,
		AirStart:       page.AirStart,
		OfficialSite:   page.OfficialSite,
		CoverURL:       page.CoverURL,
		Status:         "airing",
	}
	if page.BGMSubjectID > 0 {
		if existing, err := a.DB.GetAnimeByBGM(page.BGMSubjectID); err == nil {
			_ = a.DB.SetAnimeMikanID(existing.ID, mikanID)
			existing.MikanBangumiID = mikanID
			return existing, nil
		}
		an.BGMSubjectID = page.BGMSubjectID
	}
	id, err := a.DB.CreateAnime(an)
	if err != nil {
		return nil, err
	}
	an.ID = id
	for _, sg := range page.Subgroups {
		_ = a.DB.UpsertSubgroup(&model.Subgroup{
			AnimeID: id, Source: "mikan", SubgroupKey: sg.Key, Name: sg.Name,
			SourceGroupID: sg.SubgroupID, LatestDate: sg.LatestDate, ItemCount: sg.ItemCount,
		})
	}
	if an.BGMSubjectID > 0 {
		return a.GetAnimeDetail(ctx, id, false)
	}
	return an, nil
}

func (a *App) SearchResources(ctx context.Context, req ResourceSearchRequest) (*ResourceSearchResponse, error) {
	names := cleanNames(req.Names)
	if len(names) == 0 && req.Keyword != "" {
		names = []string{req.Keyword}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("请提供番名或关键词")
	}
	if len(names) > 3 {
		names = names[:3]
	}
	sourceList, _ := a.DB.ListSources()
	searchSources, _ := a.DB.ListSearchSources()
	enabled := map[string]bool{}
	searchTemplates := map[string]string{}
	for _, s := range searchSources {
		enabled[s.ID] = s.Enabled
		searchTemplates[s.ID] = s.URLTemplate
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var all []model.RSSItem
	var errs []string
	seenSource := map[string]bool{}
	for _, src := range sourceList {
		if !src.Enabled || src.Kind != "subscription" || src.ID == "custom" {
			continue
		}
		if !enabled[src.ID] {
			continue
		}
		adapter, err := a.Adapter(src.ID)
		if err != nil {
			continue
		}
		seenSource[src.ID] = true
		for _, name := range names {
			wg.Add(1)
			go func(adapter sources.Adapter, srcID, keyword string) {
				defer wg.Done()
				items, err := adapter.Search(ctx, keyword)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					errs = append(errs, fmt.Sprintf("%s: %v", srcID, err))
					return
				}
				all = append(all, items...)
			}(adapter, src.ID, name)
		}
	}
	wg.Wait()
	var anime *model.Anime
	if req.AnimeID > 0 {
		anime, _ = a.DB.GetAnime(req.AnimeID)
	}
	normalized := make([]string, 0, len(names))
	for _, n := range names {
		normalized = append(normalized, normalizeTitle(n))
	}
	seen := map[string]bool{}
	out := make([]model.RSSItem, 0, len(all))
	for _, it := range all {
		key := it.InfoHash
		if key == "" {
			key = it.SourceID + ":" + it.DedupeKey
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		titleNorm := normalizeTitle(it.RawTitle)
		it.Matched = false
		for _, n := range normalized {
			if n != "" && strings.Contains(titleNorm, n) {
				it.Matched = true
				break
			}
		}
		if !it.Matched && !req.IncludeUnmatched {
			continue
		}
		if anime != nil {
			id := anime.ID
			it.BangumiID = &id
			if it.SubgroupKey != "" && it.MoeTeamID != "" {
				a.DB.SaveTeamName("bangumi_moe", it.MoeTeamID, it.SubgroupKey, titleparser.NormalizeName(it.SubgroupKey))
			}
		}
		if id, _, err := a.DB.UpsertRSSItem(&it); err == nil {
			it.ID = id
			it.Pushed = a.DB.ItemPushed(it.InfoHash)
		}
		out = append(out, it)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Matched != out[j].Matched {
			return out[i].Matched
		}
		if out[i].PublishedAtCST != out[j].PublishedAtCST {
			return out[i].PublishedAtCST > out[j].PublishedAtCST
		}
		return out[i].ID > out[j].ID
	})
	srcs := make([]string, 0, len(seenSource))
	for s := range seenSource {
		srcs = append(srcs, s)
	}
	sort.Strings(srcs)
	return &ResourceSearchResponse{Items: out, Sources: srcs, Errors: errs}, nil
}

func cleanNames(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

func kindFromPlatform(platform, title string) string {
	p := strings.ToLower(platform)
	t := strings.ToLower(title)
	switch {
	case strings.Contains(p, "movie") || strings.Contains(t, "剧场版") || strings.Contains(t, "劇場版"):
		return "movie"
	case strings.Contains(p, "ova") || strings.Contains(p, "oad") || strings.Contains(t, "ova") || strings.Contains(t, "oad"):
		return "ova"
	case strings.Contains(p, "tv"):
		return "tv"
	default:
		return "tv"
	}
}

type MikanSearchGroup struct {
	Key   string          `json:"key"`
	Name  string          `json:"name"`
	Count int             `json:"count"`
	Items []model.RSSItem `json:"items"`
}

type MikanSearchResponse struct {
	Groups []MikanSearchGroup `json:"groups"`
	Total  int                `json:"total"`
	Cached bool               `json:"cached"`
	Limit  int                `json:"limit"`
}

func (a *App) SearchMikan(ctx context.Context, keyword string) (*MikanSearchResponse, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, fmt.Errorf("请输入检索关键词")
	}
	key := "home:" + keyword
	a.searchMu.Lock()
	if c, ok := a.searchCache[key]; ok && time.Since(c.At) < 15*time.Minute {
		items := append([]model.RSSItem(nil), c.Items...)
		a.searchMu.Unlock()
		return groupMikanItems(items, true), nil
	}
	a.searchMu.Unlock()
	adapter, err := a.Adapter("mikan")
	if err != nil {
		return nil, err
	}
	mikan, ok := adapter.(*sources.Mikan)
	if !ok {
		return nil, fmt.Errorf("Mikan 搜索适配器不可用")
	}
	items, err := mikan.SearchHome(ctx, keyword)
	if err != nil {
		return nil, err
	}
	out := make([]model.RSSItem, 0, len(items))
	for i := range items {
		it := &items[i]
		if id, _, err := a.DB.UpsertRSSItem(it); err == nil {
			it.ID = id
		}
		it.Pushed = a.DB.ItemPushed(it.InfoHash)
		out = append(out, *it)
	}
	a.searchMu.Lock()
	if len(a.searchCache) >= 32 {
		oldestKey, oldestAt := "", time.Time{}
		for k, entry := range a.searchCache {
			if oldestAt.IsZero() || entry.At.Before(oldestAt) {
				oldestKey, oldestAt = k, entry.At
			}
		}
		if oldestKey != "" {
			delete(a.searchCache, oldestKey)
		}
	}
	a.searchCache[key] = searchCacheEntry{At: time.Now(), Items: append([]model.RSSItem(nil), out...)}
	a.searchMu.Unlock()
	return groupMikanItems(out, false), nil
}

func groupMikanItems(items []model.RSSItem, cached bool) *MikanSearchResponse {
	order := []string{}
	byKey := map[string]*MikanSearchGroup{}
	for _, it := range items {
		key := it.SubgroupKey
		name := it.SubgroupName
		if key == "" {
			key = "unknown"
		}
		if name == "" {
			name = "未识别字幕组"
		}
		g, ok := byKey[key]
		if !ok {
			g = &MikanSearchGroup{Key: key, Name: name, Items: []model.RSSItem{}}
			byKey[key] = g
			order = append(order, key)
		}
		g.Items = append(g.Items, it)
		g.Count++
	}
	groups := make([]MikanSearchGroup, 0, len(order))
	for _, k := range order {
		groups = append(groups, *byKey[k])
	}
	return &MikanSearchResponse{Groups: groups, Total: len(items), Cached: cached, Limit: 1000}
}

func (a *App) PushSearchItems(ctx context.Context, ids []int64, title string, downloaderID *int64) ([]model.DownloadRecord, error) {
	if strings.TrimSpace(title) == "" {
		title = "Mikan 检索结果"
	}
	anime := &model.Anime{Title: title, TitleCN: title, TitleJP: ""}
	var out []model.DownloadRecord
	var lastErr error
	for _, id := range ids {
		it, err := a.DB.GetRSSItem(id)
		if err != nil {
			lastErr = err
			continue
		}
		rec, err := a.pushOneWith(ctx, nil, anime, it, downloaderID, "")
		if rec != nil {
			out = append(out, *rec)
		}
		if err != nil {
			lastErr = err
		}
	}
	return out, lastErr
}
