package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/httpclient"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/titleparser"
	"github.com/Enfana5780/anime-rss/internal/util"
)

// Use the configured origin and proxy even if API links point at another mirror.
func (m *Mikan) publicGET(ctx context.Context, path string, q url.Values, dest any) error {
	endpoint := strings.TrimRight(m.BaseURL, "/") + "/api/v1/" + path
	if len(q) > 0 {
		endpoint += "?" + q.Encode()
	}
	resp, err := m.Client.Do(ctx, endpoint, httpclient.RequestOptions{SourceID: "mikan_v1", ProxyMode: m.ProxyMode, Timeout: 10 * time.Second, Headers: map[string]string{"Accept": "application/json"}})
	if err != nil {
		return err
	}
	return json.Unmarshal(resp.Body, dest)
}

type apiAnime struct {
	ID                                                                    int64
	Title, TitleOriginal, Type, DayOfWeek, CoverURL, StartDate, UpdatedAt string
	Description, OfficialHomePage, BangumiURL                             string
	TotalEpisode                                                          json.RawMessage
	SubtitleGroups                                                        []struct {
		ID                int64
		Name              string
		EpisodeCount      int
		LatestPublishedAt string
	}
}

// Mikan returns zone-less publication timestamps in UTC. Explicit offsets
// take precedence. The calendar start date is a date, not a release time.
func apiTime(raw string) string {
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		t, err = time.Parse("2006-01-02T15:04:05", raw)
	}
	if err != nil {
		return ""
	}
	return util.FormatTime(t)
}

func apiDate(raw string) string {
	t, e := util.ParseTime(apiTime(raw))
	if e != nil || t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04")
}

func (a apiAnime) day() (int, string) {
	switch strings.ToLower(a.Type) {
	case "剧场版", "电影", "movie":
		return 7, "movie"
	case "ova", "oad", "sp", "特别篇":
		return 8, "ova"
	}
	return parseWeekdayJST(a.DayOfWeek), "tv"
}

func (m *Mikan) apiWeek(ctx context.Context, year int, season string) ([]WeekAnime, error) {
	var res struct {
		Items   []apiAnime
		HasMore bool
	}
	err := m.publicGET(ctx, "bangumi", url.Values{"year": {strconv.Itoa(year)}, "season": {season}}, &res)
	if err != nil {
		return nil, err
	}
	if len(res.Items) == 0 || res.HasMore {
		return nil, fmt.Errorf("蜜柑季度数据不完整")
	}
	out := make([]WeekAnime, 0, len(res.Items))
	for _, a := range res.Items {
		day, kind := a.day()
		if a.ID <= 0 || strings.TrimSpace(a.Title) == "" || day < 0 {
			return nil, fmt.Errorf("蜜柑周表缺少番组信息")
		}
		out = append(out, WeekAnime{MikanID: a.ID, Title: cleanMikanTitle(a.Title), CoverURL: resolveURL(m.BaseURL, a.CoverURL), Weekday: day, Kind: kind, DateText: apiDate(a.UpdatedAt)})
	}
	return out, nil
}

func apiTotal(raw json.RawMessage) int {
	var n json.Number
	if json.Unmarshal(raw, &n) != nil {
		return 0
	}
	count, err := n.Int64()
	if err != nil || count < 1 || count > 10000 {
		return 0
	}
	return int(count)
}

func subjectID(raw string) int64 {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return 0
	}
	switch strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") {
	case "bgm.tv", "bangumi.tv", "chii.in":
	default:
		return 0
	}
	s, ok := strings.CutPrefix(strings.TrimSuffix(u.Path, "/"), "/subject/")
	if !ok {
		return 0
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

// PublicDetail deliberately fetches no resource lists. A season check
// must not download every page of torrents just to verify the final count.
func (m *Mikan) PublicDetail(ctx context.Context, id int64) (*AnimePage, error) {
	var a apiAnime
	if err := m.publicGET(ctx, fmt.Sprintf("bangumi/%d", id), nil, &a); err != nil {
		return nil, err
	}
	return a.detail(id, m.BaseURL)
}

func (a apiAnime) detail(id int64, baseURL string) (*AnimePage, error) {
	if a.ID != id || id <= 0 || strings.TrimSpace(a.Title) == "" {
		return nil, fmt.Errorf("蜜柑番组编号或标题无效")
	}
	day, kind := a.day()
	p := &AnimePage{APIID: id, Title: cleanMikanTitle(a.Title), OriginalTitle: a.TitleOriginal, Summary: a.Description, Kind: kind,
		CoverURL: resolveURL(baseURL, a.CoverURL), BGMSubjectID: subjectID(a.BangumiURL), TotalEpisodes: apiTotal(a.TotalEpisode),
		WeekdayJST: day, OfficialSite: a.OfficialHomePage}
	if date, _, _ := strings.Cut(a.StartDate, "T"); date != "" {
		if _, err := time.Parse("2006-01-02", date); err == nil {
			p.AirStart = date
		}
	}
	for _, g := range a.SubtitleGroups {
		if g.ID <= 0 || strings.TrimSpace(g.Name) == "" {
			return nil, fmt.Errorf("蜜柑字幕组信息无效")
		}
		k := strconv.FormatInt(g.ID, 10)
		p.Subgroups = append(p.Subgroups, SubgroupInfo{SubgroupID: k, SourceGroupID: k, Name: g.Name, Key: titleparser.NormalizeName(g.Name), ItemCount: g.EpisodeCount, LatestDate: apiDate(g.LatestPublishedAt)})
	}
	return p, nil
}

type apiEpisode struct {
	BangumiID, SubtitleGroupID                                                           int64
	SubtitleGroupName, Title, Hash, Size, PublishedAt, TorrentURL, MagnetURL, EpisodeURL string
}

var apiHash = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (m *Mikan) apiItem(e apiEpisode) (model.RSSItem, error) {
	h := strings.ToLower(strings.TrimSpace(e.Hash))
	if h == "" {
		for _, ref := range []string{e.TorrentURL, e.MagnetURL, e.EpisodeURL} {
			if v := hash40.FindStringSubmatch(ref); v != nil {
				h = strings.ToLower(v[1])
				break
			}
		}
	}
	if !apiHash.MatchString(h) || strings.TrimSpace(e.Title) == "" {
		return model.RSSItem{}, fmt.Errorf("蜜柑资源缺少有效标识")
	}
	// Keep downloads on the same origin as the configured source, including
	// when the API returns absolute http://mikanani.me links on an HTTPS mirror.
	link := ""
	for _, ref := range []string{e.TorrentURL, e.EpisodeURL} {
		u, err := url.Parse(ref)
		if err != nil || !strings.Contains(strings.ToLower(u.Path), h) {
			continue
		}
		if strings.HasPrefix(u.Path, "/Download/") || strings.HasPrefix(u.Path, "/Home/Episode/") {
			link = strings.TrimRight(m.BaseURL, "/") + u.EscapedPath()
			break
		}
	}
	if link == "" {
		link = "magnet:?xt=urn:btih:" + h
	}
	p := titleparser.Parse(e.Title)
	group := strings.TrimSpace(e.SubtitleGroupName)
	if group == "" {
		group = p.Subgroup
	}
	key := titleparser.NormalizeName(group)
	if key == "" {
		key = "unknown"
	}
	return model.RSSItem{
		SourceID: "mikan", InfoHash: h, DedupeKey: h, GUID: "mikan:" + h, RawTitle: e.Title,
		SubgroupName: group, SubgroupKey: key, TorrentURL: link, SizeBytes: parseHumanSize(e.Size), PublishedAtCST: apiTime(e.PublishedAt),
		Episode: p.Episode, EpisodeAbs: p.EpisodeAbs, Version: p.Version, Season: p.Season, Resolution: p.Resolution, Lang: p.Lang, Codec: p.Codec,
		Kind: p.Kind, IsBatch: p.IsBatch, BatchStart: p.BatchStart, BatchEnd: p.BatchEnd, ParseFailed: !p.Parsed,
	}, nil
}

// Discard partial pages on failure, so an interrupted lookup cannot become
// a successful empty feed or a baseline for a new subscription.
func (m *Mikan) apiResources(ctx context.Context, id int64, keyword string, groups []SubgroupRef) ([]model.RSSItem, error) {
	q := url.Values{"pageSize": {"100"}}
	path := "search"
	wanted := map[int64]SubgroupRef{}
	if id > 0 {
		path = fmt.Sprintf("bangumi/%d/episodes", id)
		for _, g := range groups {
			n, err := strconv.ParseInt(g.SubgroupID, 10, 64)
			if err != nil || n <= 0 {
				return nil, fmt.Errorf("字幕组编号无效")
			}
			wanted[n] = g
		}
		if len(groups) == 1 {
			q.Set("subtitleGroupId", groups[0].SubgroupID)
		}
	} else {
		keyword = strings.TrimSpace(keyword)
		if len([]rune(keyword)) < 2 {
			return nil, fmt.Errorf("关键词过短")
		}
		q.Set("q", keyword)
	}
	seen := map[string]bool{}
	var items []model.RSSItem
	for page := 1; page <= 50; page++ {
		q.Set("page", strconv.Itoa(page))
		var res struct {
			Items       []apiEpisode
			Page, Total int
			HasMore     bool
		}
		if err := m.publicGET(ctx, path, q, &res); err != nil {
			return nil, err
		}
		if res.Items == nil || res.Page != page || (len(res.Items) == 0 && (res.HasMore || res.Total > 0)) {
			return nil, fmt.Errorf("蜜柑资源分页异常")
		}
		before := len(seen)
		for _, e := range res.Items {
			if id > 0 && (e.BangumiID != id || e.SubtitleGroupID <= 0) {
				return nil, fmt.Errorf("蜜柑返回了不匹配的番组或字幕组")
			}
			g, ok := wanted[e.SubtitleGroupID]
			if !ok && len(groups) == 1 {
				return nil, fmt.Errorf("蜜柑字幕组筛选未生效")
			}
			item, err := m.apiItem(e)
			if err != nil {
				return nil, err
			}
			if seen[item.InfoHash] {
				continue
			}
			seen[item.InfoHash] = true
			if !ok && len(wanted) > 0 {
				continue
			}
			if ok && g.Name != "" {
				item.SubgroupName = g.Name
			}
			if ok && g.Key != "" {
				item.SubgroupKey = g.Key
			}
			items = append(items, item)
			if id == 0 && len(items) == 1000 {
				return items, nil
			}
		}
		if !res.HasMore {
			return items, nil
		}
		if len(seen) == before {
			return nil, fmt.Errorf("蜜柑返回重复分页")
		}
	}
	return nil, fmt.Errorf("蜜柑资源超过分页上限")
}

// Fetch lists only for the interactive detail view. A metadata-only lookup
// stays cheap even for long-running series with thousands of releases.
func (m *Mikan) LoadResources(ctx context.Context, page *AnimePage) error {
	if page.APIID == 0 || page.ItemsLoaded {
		return nil
	}
	groups := map[string]int{}
	refs := make([]SubgroupRef, 0, len(page.Subgroups))
	for i, g := range page.Subgroups {
		groups[g.Key] = i
		refs = append(refs, SubgroupRef{SubgroupID: g.SubgroupID, Key: g.Key, Name: g.Name})
	}
	rows, err := m.apiResources(ctx, page.APIID, "", refs)
	if err != nil || len(groups) == 0 {
		legacy, e := m.htmlPage(ctx, page.APIID)
		if e == nil && len(legacy.Subgroups) > 0 {
			page.Subgroups = legacy.Subgroups
			page.ItemsLoaded = legacy.ItemsLoaded
			return nil
		}
		if err != nil {
			return err
		}
		if e != nil {
			return e
		}
	}
	for _, it := range rows {
		i, ok := groups[it.SubgroupKey]
		if !ok {
			continue
		}
		page.Subgroups[i].Items = append(page.Subgroups[i].Items, it)
	}
	page.ItemsLoaded = true
	return nil
}
