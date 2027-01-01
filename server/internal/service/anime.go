package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/Enfana5780/anime-rss/internal/metadata"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/sources"
	"github.com/Enfana5780/anime-rss/internal/titleparser"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func (a *App) GetAnimeDetail(ctx context.Context, id int64, force bool) (*model.Anime, error) {
	an, err := a.DB.GetAnime(id)
	if err != nil {
		return nil, err
	}
	if an.MikanBangumiID > 0 {
		page, fresh, err := a.readMikanPage(ctx, an.MikanBangumiID, force, true)
		if err != nil {
			a.Log.Warnf("mikan page %d: %v", an.MikanBangumiID, err)
		} else if page != nil {
			if page.Summary != "" {
				an.Summary = page.Summary
			}
			if page.OriginalTitle != "" {
				an.TitleJP = page.OriginalTitle
			}
			if page.Kind != "" && (an.Kind == "" || an.Kind == "tv") {
				an.Kind = page.Kind
			}
			if page.TotalEpisodes > 0 && an.TotalEpisodes == 0 && (an.BGMSubjectID == 0 || page.BGMSubjectID == 0 || an.BGMSubjectID == page.BGMSubjectID) {
				an.TotalEpisodes = page.TotalEpisodes
				if !fresh {
					_ = a.DB.SetMissingTotal(an.ID, page.TotalEpisodes)
				}
			}
			if page.Title != "" {
				an.Title = page.Title
			}
			if page.CoverURL != "" && an.CoverURL == "" {
				an.CoverURL = page.CoverURL
			}
			if page.WeekdayJST >= 0 && an.WeekdayJST < 0 {
				an.WeekdayJST = page.WeekdayJST
			}
			if page.AirStart != "" && an.AirStart == "" {
				an.AirStart = page.AirStart
			}
			if page.OfficialSite != "" && an.OfficialSite == "" {
				an.OfficialSite = page.OfficialSite
			}
			if page.BGMSubjectID > 0 && an.BGMSubjectID == 0 {
				if other, err := a.DB.GetAnimeByBGM(page.BGMSubjectID); err == nil && other.ID != an.ID {
					_ = other
				} else if err := a.DB.SetAnimeBGMID(an.ID, page.BGMSubjectID); err == nil {
					an.BGMSubjectID = page.BGMSubjectID
				}
			}
			for _, sg := range page.Subgroups {
				_ = a.DB.UpsertSubgroup(&model.Subgroup{
					AnimeID: an.ID, Source: "mikan", SubgroupKey: sg.Key, Name: sg.Name,
					SourceGroupID: sg.SubgroupID, Priority: 0, LatestDate: sg.LatestDate, ItemCount: sg.ItemCount,
				})
				if !fresh {
					continue
				}
				for i := range sg.Items {
					it := &sg.Items[i]
					id := an.ID
					it.BangumiID = &id
					it.SubgroupKey = sg.Key
					it.SubgroupName = sg.Name
					_, _, _ = a.DB.UpsertRSSItem(it)
				}
			}
			if fresh {
				an.LastMikanUpdate = util.NowString()
				_ = a.DB.UpdateAnime(an)
			}
		}
	}
	// Bangumi is deliberately not fetched synchronously. On the first detail
	// open only the air date, weekday and total episode count are fetched once
	// in the background; subsequent opens read the local values.
	if an.BGMSubjectID > 0 && (an.TotalEpisodes <= 0 || an.Summary == "" || an.AirStart == "" || force) {
		if a.scheduleBangumiMetadata(an.ID, force) {
			an.MetadataPending = true
		}
	}
	a.fillSubgroupItems(an)
	if subs, err := a.DB.ListSubscriptions(); err == nil {
		for _, sub := range subs {
			if sub.AnimeID != nil && *sub.AnimeID == an.ID {
				an.Subscribed = true
				break
			}
		}
	}
	an.InArchive = an.Status == "archived"
	return an, nil
}

func (a *App) fillSubgroupItems(an *model.Anime) {
	sgs, _ := a.DB.ListSubgroups(an.ID)
	for i := range sgs {
		items, _ := a.DB.ListRSSItems(an.ID, "mikan", sgs[i].SubgroupKey, 500)
		for j := range items {
			items[j].SubgroupName = sgs[i].Name
			items[j].Pushed = a.DB.ItemPushed(items[j].InfoHash)
		}
		sgs[i].Items = items
	}
	an.Subgroups = sgs
}

func (a *App) fetchMikanPage(ctx context.Context, mikanID int64, force bool) (*sources.AnimePage, bool, error) {
	return a.readMikanPage(ctx, mikanID, force, false)
}

func (a *App) readMikanPage(ctx context.Context, mikanID int64, force, withItems bool) (*sources.AnimePage, bool, error) {
	adapter, err := a.Adapter("mikan")
	if err != nil {
		return nil, false, err
	}
	m := adapter.(*sources.Mikan)
	oldKey := fmt.Sprintf("page:%d", mikanID)
	key := oldKey
	if !m.LegacyOnly {
		key = fmt.Sprintf("v1:%s:%d", m.BaseURL, mikanID)
	}
	read := func(k string) (*sources.AnimePage, time.Time) {
		raw, at, _, _, ok := a.DB.CacheGet("mikan_page", k)
		var p sources.AnimePage
		if !ok || json.Unmarshal([]byte(raw), &p) != nil || (p.APIID != 0 && p.APIID != mikanID) {
			return nil, time.Time{}
		}
		t, _ := util.ParseTime(at)
		return &p, t
	}
	cached, at := read(key)
	var page *sources.AnimePage
	if !force && cached != nil && (m.LegacyOnly || time.Since(at) < 24*time.Hour) {
		if !withItems || cached.ItemsLoaded {
			return cached, false, nil
		}
		if cached.APIID > 0 {
			page = cached
		}
	}
	if page == nil {
		page, err = m.AnimePage(ctx, mikanID)
		if err != nil {
			if cached == nil && key != oldKey {
				cached, _ = read(oldKey)
			}
			if cached != nil {
				return cached, false, nil
			}
			return nil, false, err
		}
	}
	if withItems && page.APIID > 0 && !page.ItemsLoaded {
		if err := m.LoadResources(ctx, page); err != nil {
			a.Log.Warnf("蜜柑资源加载失败 %d: %v", mikanID, err)
			if cached != nil && cached.ItemsLoaded {
				return cached, false, nil
			}
		}
	}
	// Refreshing just the count must not erase an already loaded detail view.
	if !withItems && cached != nil && cached.ItemsLoaded && page.APIID > 0 {
		return page, true, nil
	}
	if b, err := json.Marshal(page); err == nil {
		_ = a.DB.CachePut("mikan_page", key, string(b), 31536000, "")
	}
	return page, true, nil
}

func (a *App) applySubject(an *model.Anime, s *metadata.Subject) {
	if s.Name != "" {
		an.TitleJP = s.Name
	}
	if s.NameCN != "" {
		an.TitleCN = s.NameCN
	}
	if an.Kind == "" || an.Kind == "tv" {
		if k := kindFromPlatform(s.Platform, s.NameCN); k != "tv" {
			an.Kind = k
		}
	}
	if an.Title == "" {
		an.Title = an.TitleCN
		if an.Title == "" {
			an.Title = an.TitleJP
		}
	}
	if s.Date != "" {
		an.AirStart = s.Date
	}
	if s.EndDate != "" {
		an.EndDate = s.EndDate
	}
	if s.TotalEpisodes > 0 {
		an.TotalEpisodes = s.TotalEpisodes
	}
	if s.Summary != "" {
		an.Summary = s.Summary
	}
	if s.OfficialSite != "" {
		an.OfficialSite = s.OfficialSite
	}
	if s.WeekdayJST >= 0 {
		an.WeekdayJST = s.WeekdayJST
	}
	if len(s.Aliases) > 0 {
		seen := map[string]bool{}
		for _, x := range an.Aliases {
			seen[x] = true
		}
		for _, x := range s.Aliases {
			if x != "" && !seen[x] {
				an.Aliases = append(an.Aliases, x)
				seen[x] = true
			}
		}
	}
	if url := s.Images["large"]; url != "" {
		an.CoverURL = url
	} else if url := s.Images["common"]; url != "" {
		an.CoverURL = url
	}
	an.MetadataFetchedAt = util.NowString()
}

func (a *App) RefreshAnime(ctx context.Context, id int64) (*model.Anime, error) {
	return a.GetAnimeDetail(ctx, id, true)
}

func (a *App) AnimeItems(ctx context.Context, animeID int64, sourceID, subgroup string) ([]model.RSSItem, error) {
	an, err := a.DB.GetAnime(animeID)
	if err != nil {
		return nil, err
	}
	if sourceID == "" {
		if an.MikanBangumiID > 0 {
			sourceID = "mikan"
		} else {
			sourceID = "bangumi_moe"
		}
	}
	adapter, err := a.Adapter(sourceID)
	if err != nil {
		return nil, err
	}
	params := sources.FetchParams{AllGroups: subgroup == "", AnimeID: an.ID, MikanID: an.MikanBangumiID, MoeTagID: an.MoeTagID, Title: an.TitleCN, Names: animeNames(an)}
	if subgroup != "" {
		sgs, _ := a.DB.ListSubgroups(an.ID)
		for _, sg := range sgs {
			if sg.SubgroupKey == subgroup || sg.Name == subgroup || titleparser.NormalizeName(sg.Name) == subgroup {
				params.Subgroups = append(params.Subgroups, sources.SubgroupRef{Key: sg.SubgroupKey, Name: sg.Name, SourceGroupID: sg.SourceGroupID, SubgroupID: sg.SourceGroupID})
			}
		}
	}
	items, err := adapter.FetchItems(ctx, params)
	if err != nil {
		if cached, derr := a.DB.ListRSSItems(an.ID, sourceID, subgroup, 200); derr == nil {
			return cached, nil
		}
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]model.RSSItem, 0, len(items))
	for _, it := range items {
		if sourceID == "bangumi_moe" && an.MoeTagID == "" && !itemMatchesAnime(&it, an) {
			continue
		}
		if subgroup != "" && sourceID != "mikan" && !itemMatchesSubgroup(it, subgroup) {
			continue
		}
		key := it.InfoHash
		if key == "" {
			key = it.DedupeKey
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		it.BangumiID = &an.ID
		if it.MoeTeamID != "" && it.SubgroupKey != "" {
			a.DB.SaveTeamName("bangumi_moe", it.MoeTeamID, it.SubgroupKey, titleparser.NormalizeName(it.SubgroupKey))
		}
		id, _, err := a.DB.UpsertRSSItem(&it)
		if err != nil {
			continue
		}
		it.ID = id
		it.Pushed = a.DB.ItemPushed(it.InfoHash)
		out = append(out, it)
	}
	return out, nil
}

func animeNames(an *model.Anime) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	add(an.TitleCN)
	add(an.Title)
	add(an.TitleJP)
	for _, a := range an.Aliases {
		add(a)
	}
	return out
}

func (a *App) EnsureMoeTag(ctx context.Context, an *model.Anime) (string, error) {
	if an.MoeTagID != "" {
		return an.MoeTagID, nil
	}
	adapter, err := a.Adapter("bangumi_moe")
	if err != nil {
		return "", err
	}
	moe, ok := adapter.(*sources.BangumiMoe)
	if !ok {
		return "", fmt.Errorf("bangumi.moe 适配器不可用")
	}
	list, err := a.moeCurrent(ctx, moe)
	if err == nil {
		names := map[string]bool{}
		for _, n := range animeNames(an) {
			names[normalizeTitle(n)] = true
		}
		for _, bg := range list {
			if names[normalizeTitle(bg.Name)] {
				_ = a.DB.SetAnimeMoeTag(an.ID, bg.TagID)
				an.MoeTagID = bg.TagID
				return bg.TagID, nil
			}
		}
	}
	// Explicit search fallback.
	for _, n := range animeNames(an) {
		bg, err := moe.SearchBangumi(ctx, n)
		if err == nil && bg.TagID != "" {
			_ = a.DB.SetAnimeMoeTag(an.ID, bg.TagID)
			an.MoeTagID = bg.TagID
			return bg.TagID, nil
		}
	}
	return "", fmt.Errorf("未能映射到 bangumi.moe 番组，请在订阅中手动填写 tag_id")
}

func (a *App) moeCurrent(ctx context.Context, moe *sources.BangumiMoe) ([]sources.MoeBangumi, error) {
	if payload, fetchedAt, _, _, ok := a.DB.CacheGet("moe", "current"); ok {
		if t, err := util.ParseTime(fetchedAt); err == nil && time.Since(t) < 6*time.Hour {
			var list []sources.MoeBangumi
			if json.Unmarshal([]byte(payload), &list) == nil {
				return list, nil
			}
		}
	}
	list, err := moe.CurrentBangumi(ctx)
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(list)
	_ = a.DB.CachePut("moe", "current", string(b), 21600, "")
	return list, nil
}

func normalizeTitle(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func itemMatchesSubgroup(it model.RSSItem, subgroup string) bool {
	want := titleparser.NormalizeName(subgroup)
	if want == "" {
		return true
	}
	key := it.SubgroupKey
	if key == "" {
		return false
	}
	if titleparser.NormalizeName(key) == want {
		return true
	}
	for _, part := range subgroupNames(it) {
		n := titleparser.NormalizeName(part)
		if n == want || strings.Contains(n, want) || strings.Contains(want, n) {
			return true
		}
	}
	return false
}
