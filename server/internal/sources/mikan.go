package sources

import (
	"bytes"
	"context"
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
	"golang.org/x/net/html"
)

type Mikan struct {
	BaseURL   string
	Client    *httpclient.Client
	ProxyMode string
}

func (m *Mikan) ID() string { return "mikan" }

func (m *Mikan) Health(ctx context.Context) error {
	_, err := m.Client.Do(ctx, m.BaseURL+"/", httpclient.RequestOptions{SourceID: "mikan", ProxyMode: m.ProxyMode, Timeout: 15 * time.Second})
	return err
}

var styleURL = regexp.MustCompile(`url\(['"]?([^'")]+)`)

func (m *Mikan) WeekTable(ctx context.Context, year int, season string) ([]WeekAnime, error) {
	u := fmt.Sprintf("%s/Home/BangumiCoverFlowByDayOfWeek?year=%d&seasonStr=%s", strings.TrimRight(m.BaseURL, "/"), year, url.QueryEscape(season))
	resp, err := m.Client.Do(ctx, u, httpclient.RequestOptions{SourceID: "mikan", ProxyMode: m.ProxyMode, Timeout: 30 * time.Second})
	if err != nil {
		return nil, err
	}
	return ParseMikanWeek(resp.Body, m.BaseURL)
}

func ParseMikanWeek(body []byte, baseURL string) ([]WeekAnime, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	var out []WeekAnime
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && hasClass(n, "sk-bangumi") {
			dayStr := attr(n, "data-dayofweek")
			day, _ := strconv.Atoi(dayStr)
			kind := "tv"
			if day == 7 {
				kind = "movie"
			} else if day == 8 {
				kind = "ova"
			}
			for _, li := range findNodes(n, func(x *html.Node) bool {
				return x.Type == html.ElementNode && x.Data == "li"
			}) {
				span := findFirst(li, func(x *html.Node) bool {
					return x.Type == html.ElementNode && attr(x, "data-bangumiid") != ""
				})
				a := findFirst(li, func(x *html.Node) bool {
					return x.Type == html.ElementNode && x.Data == "a" && hasClass(x, "an-text")
				})
				if span == nil || a == nil {
					continue
				}
				id, _ := strconv.ParseInt(attr(span, "data-bangumiid"), 10, 64)
				if id == 0 {
					continue
				}
				title := strings.TrimSpace(attr(a, "title"))
				if title == "" {
					title = textContent(a)
				}
				title = cleanMikanTitle(title)
				cover := resolveURL(baseURL, attr(span, "data-src"))
				dateText := ""
				if d := findFirst(li, func(x *html.Node) bool { return hasClass(x, "date-text") }); d != nil {
					dateText = strings.TrimSpace(textContent(d))
				}
				out = append(out, WeekAnime{MikanID: id, Title: title, CoverURL: cover, DateText: dateText, Weekday: day, Kind: kind})
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return out, nil
}

func (m *Mikan) AnimePage(ctx context.Context, mikanID int64) (*AnimePage, error) {
	u := fmt.Sprintf("%s/Home/Bangumi/%d", strings.TrimRight(m.BaseURL, "/"), mikanID)
	resp, err := m.Client.Do(ctx, u, httpclient.RequestOptions{SourceID: "mikan", ProxyMode: m.ProxyMode, Timeout: 30 * time.Second})
	if err != nil {
		return nil, err
	}
	return ParseMikanAnimePage(resp.Body, m.BaseURL)
}

func ParseMikanAnimePage(body []byte, baseURL string) (*AnimePage, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	p := &AnimePage{WeekdayJST: -1}
	if n := findFirst(doc, func(x *html.Node) bool { return hasClass(x, "bangumi-title") }); n != nil {
		p.Title = cleanMikanTitle(strings.TrimSpace(textContent(n)))
	}
	if n := findFirst(doc, func(x *html.Node) bool { return hasClass(x, "bangumi-poster") }); n != nil {
		if mm := styleURL.FindStringSubmatch(attr(n, "style")); mm != nil {
			p.CoverURL = resolveURL(baseURL, strings.TrimSpace(mm[1]))
		}
	}
	for _, info := range findNodes(doc, func(x *html.Node) bool { return hasClass(x, "bangumi-info") }) {
		text := strings.TrimSpace(textContent(info))
		switch {
		case strings.HasPrefix(text, "总集数"):
			label, value, found := strings.Cut(strings.ReplaceAll(text, "：", ":"), ":")
			if found && strings.TrimSpace(label) == "总集数" {
				if n, e := strconv.Atoi(strings.TrimSpace(value)); e == nil && n > 0 && n <= 10000 {
					p.TotalEpisodes = n
				}
			}
		case strings.HasPrefix(text, "放送日期"):
			p.WeekdayJST = parseWeekdayJST(text)
		case strings.HasPrefix(text, "放送开始"):
			raw := strings.TrimSpace(strings.TrimPrefix(text, "放送开始："))
			raw = strings.TrimPrefix(raw, "放送开始:")
			if t := util.ParseFlexibleTime(raw); !t.IsZero() {
				p.AirStart = t.Format("2006-01-02")
			} else if tt, e := parseSlashDate(strings.TrimSpace(raw)); e == nil {
				p.AirStart = tt
			}
		case strings.HasPrefix(text, "官方网站"):
			if a := findFirst(info, func(x *html.Node) bool { return x.Type == html.ElementNode && x.Data == "a" }); a != nil {
				p.OfficialSite = attr(a, "href")
			}
		}
	}
	// An icon-only link or a translated link label is still a valid mapping.
	// Never infer a subject from a title or a generic /subject/ link.
	for _, link := range findNodes(doc, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" }) {
		u, err := url.Parse(strings.TrimSpace(attr(link, "href")))
		if err != nil {
			continue
		}
		switch strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") {
		case "bgm.tv", "bangumi.tv", "chii.in":
			raw, ok := strings.CutPrefix(strings.TrimSuffix(u.Path, "/"), "/subject/")
			if !ok {
				continue
			}
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || id <= 0 {
				continue
			}
			if p.BGMSubjectID != 0 && p.BGMSubjectID != id {
				p.BGMSubjectID = 0
				break
			}
			p.BGMSubjectID = id
		default:
			continue
		}
		if p.BGMSubjectID == 0 {
			break
		}
	}
	// Subgroup blocks: #bangumi-m-<subgroupid>
	for _, n := range findNodes(doc, func(x *html.Node) bool {
		return x.Type == html.ElementNode && x.Data == "div" && strings.HasPrefix(attr(x, "id"), "bangumi-m-")
	}) {
		subID := strings.TrimPrefix(attr(n, "id"), "bangumi-m-")
		var name, groupID, latest string
		if a := findFirst(n, func(x *html.Node) bool {
			return x.Type == html.ElementNode && x.Data == "a" && hasClass(x, "title")
		}); a != nil {
			name = strings.TrimSpace(textContent(a))
		}
		if a := findFirst(n, func(x *html.Node) bool {
			return x.Type == html.ElementNode && x.Data == "a" && strings.Contains(attr(x, "href"), "/Home/PublishGroup/")
		}); a != nil {
			groupID = strings.TrimPrefix(attr(a, "href"), "/Home/PublishGroup/")
		}
		if r := findFirst(n, func(x *html.Node) bool { return hasClass(x, "remark") }); r != nil {
			latest = strings.TrimSpace(strings.TrimPrefix(textContent(r), "更新:"))
		}
		blockKey := titleparser.NormalizeName(name)
		var items []model.RSSItem
		for _, itemNode := range findNodes(n, func(x *html.Node) bool {
			return x.Type == html.ElementNode && x.Data == "div" && hasClass(x, "m-bangumi-item")
		}) {
			a := findFirst(itemNode, func(x *html.Node) bool {
				return x.Type == html.ElementNode && x.Data == "a" && strings.Contains(attr(x, "href"), "/Home/Episode/")
			})
			if a == nil {
				continue
			}
			rawTitle := strings.TrimSpace(textContent(a))
			href := attr(a, "href")
			if rawTitle == "" || href == "" {
				continue
			}
			hash := ""
			if mm := regexp.MustCompile(`/Home/Episode/([0-9a-fA-F]{40})`).FindStringSubmatch(href); mm != nil {
				hash = strings.ToLower(mm[1])
			}
			torrentHref := ""
			if tA := findFirst(itemNode, func(x *html.Node) bool {
				return x.Type == html.ElementNode && x.Data == "a" && strings.Contains(attr(x, "href"), "/Download/")
			}); tA != nil {
				torrentHref = resolveURL(baseURL, attr(tA, "href"))
			}
			dateText := ""
			if d := findFirst(itemNode, func(x *html.Node) bool { return hasClass(x, "date") }); d != nil {
				dateText = strings.TrimSpace(textContent(d))
			}
			pub := parseMikanPageDate(dateText)
			parsed := titleparser.Parse(rawTitle)
			item := model.RSSItem{
				SourceID: "mikan", InfoHash: hash, DedupeKey: hash, GUID: "mikan:" + hash,
				SubgroupKey: blockKey, SubgroupName: name, RawTitle: rawTitle,
				Episode: parsed.Episode, EpisodeAbs: parsed.EpisodeAbs, Version: parsed.Version,
				Season: parsed.Season, Resolution: parsed.Resolution, Lang: parsed.Lang, Codec: parsed.Codec,
				Kind: parsed.Kind, IsBatch: parsed.IsBatch, BatchStart: parsed.BatchStart, BatchEnd: parsed.BatchEnd,
				TorrentURL: torrentHref, PublishedAtCST: pub, ParseFailed: !parsed.Parsed,
			}
			items = append(items, item)
		}
		if name == "" || subID == "" {
			continue
		}
		p.ItemsLoaded = true
		p.Subgroups = append(p.Subgroups, SubgroupInfo{
			SubgroupID: subID, SourceGroupID: groupID, Name: name,
			Key: blockKey, LatestDate: latest, ItemCount: len(items), Items: items,
		})
	}
	if len(p.Subgroups) == 0 {
		// Fallback: leftbar list has names but not the PublishGroup ID.
		for _, li := range findNodes(doc, func(x *html.Node) bool {
			return x.Type == html.ElementNode && x.Data == "li" && hasClass(x, "leftbar-item")
		}) {
			a := findFirst(li, func(x *html.Node) bool {
				return x.Type == html.ElementNode && strings.HasPrefix(attr(x, "class"), "subgroup-name")
			})
			if a == nil {
				continue
			}
			class := attr(a, "class")
			re := regexp.MustCompile(`subgroup-(\d+)`)
			mm := re.FindStringSubmatch(class)
			if mm == nil {
				continue
			}
			name := strings.TrimSpace(textContent(a))
			p.Subgroups = append(p.Subgroups, SubgroupInfo{SubgroupID: mm[1], Name: name, Key: titleparser.NormalizeName(name)})
		}
	}
	return p, nil
}

func isTransientMikanError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "context deadline exceeded") ||
		strings.Contains(msg, "timeout") ||
		strings.Contains(msg, "eof") ||
		strings.Contains(msg, "connection reset")
}

func (m *Mikan) fetchRSSWithRetry(ctx context.Context, u string) (*httpclient.Response, error) {
	resp, err := m.Client.Do(ctx, u, httpclient.RequestOptions{SourceID: "mikan", ProxyMode: m.ProxyMode, Timeout: 20 * time.Second})
	if err == nil || !isTransientMikanError(err) || ctx.Err() != nil {
		return resp, err
	}
	t := time.NewTimer(2 * time.Second)
	select {
	case <-ctx.Done():
		t.Stop()
		return nil, ctx.Err()
	case <-t.C:
	}
	return m.Client.Do(ctx, u, httpclient.RequestOptions{SourceID: "mikan", ProxyMode: m.ProxyMode, Timeout: 20 * time.Second})
}

func (m *Mikan) FetchItems(ctx context.Context, p FetchParams) ([]model.RSSItem, error) {
	var all []model.RSSItem
	seen := map[string]bool{}
	add := func(items []model.RSSItem, err error) error {
		if err != nil {
			return err
		}
		for _, it := range items {
			key := it.InfoHash
			if key == "" {
				key = it.DedupeKey
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			if p.AnimeID > 0 {
				id := p.AnimeID
				it.BangumiID = &id
			}
			all = append(all, it)
		}
		return nil
	}
	if p.Keyword != "" {
		return m.Search(ctx, p.Keyword)
	}
	if p.MikanID == 0 {
		return nil, fmt.Errorf("Mikan 订阅缺少番组 ID")
	}
	if len(p.Subgroups) == 0 {
		return nil, fmt.Errorf("请至少选择一个字幕组")
	}
	for _, sg := range p.Subgroups {
		if sg.SubgroupID == "" {
			continue
		}
		u := fmt.Sprintf("%s/RSS/Bangumi?bangumiId=%d&subgroupid=%s", strings.TrimRight(m.BaseURL, "/"), p.MikanID, url.QueryEscape(sg.SubgroupID))
		resp, err := m.fetchRSSWithRetry(ctx, u)
		if err != nil {
			return nil, err
		}
		items, err := parseRSS(resp.Body, "mikan", m.BaseURL)
		if err != nil {
			return nil, err
		}
		// The RSS endpoint is already scoped to one subgroup. Trust the
		// subscription's group key even when the uploader prefix differs
		// (e.g. Kirara Fantasia posts under [黒ネズミたち]).
		for i := range items {
			if sg.Key != "" {
				items[i].SubgroupKey = sg.Key
			} else if sg.Name != "" {
				items[i].SubgroupKey = titleparser.NormalizeName(sg.Name)
			}
			if sg.Name != "" {
				items[i].SubgroupName = sg.Name
			}
		}
		if err := add(items, nil); err != nil {
			return nil, err
		}
	}
	return all, nil
}

func (m *Mikan) SearchHome(ctx context.Context, keyword string) ([]model.RSSItem, error) {
	u := fmt.Sprintf("%s/Home/Search?searchstr=%s", strings.TrimRight(m.BaseURL, "/"), url.QueryEscape(keyword))
	resp, err := m.Client.Do(ctx, u, httpclient.RequestOptions{SourceID: "mikan", ProxyMode: m.ProxyMode, Timeout: 45 * time.Second})
	if err != nil {
		return nil, err
	}
	doc, err := html.Parse(bytes.NewReader(resp.Body))
	if err != nil {
		return nil, err
	}
	var out []model.RSSItem
	seen := map[string]bool{}
	for _, row := range findNodes(doc, func(x *html.Node) bool {
		return x.Type == html.ElementNode && x.Data == "div" && hasClass(x, "m-search-item")
	}) {
		a := findFirst(row, func(x *html.Node) bool {
			return x.Type == html.ElementNode && x.Data == "a" && strings.Contains(attr(x, "href"), "/Home/Episode/")
		})
		if a == nil {
			continue
		}
		href := attr(a, "href")
		hash := ""
		if mm := regexp.MustCompile(`/Home/Episode/([0-9a-fA-F]{40})`).FindStringSubmatch(href); mm != nil {
			hash = strings.ToLower(mm[1])
		}
		if hash == "" || seen[hash] {
			continue
		}
		seen[hash] = true
		rawTitle := strings.TrimSpace(textContent(a))
		if rawTitle == "" {
			continue
		}
		dateText := ""
		if d := findFirst(row, func(x *html.Node) bool { return hasClass(x, "date") }); d != nil {
			dateText = strings.TrimSpace(textContent(d))
		}
		parsed := titleparser.Parse(rawTitle)
		group := parsed.Subgroup
		key := titleparser.NormalizeName(group)
		if key == "" {
			key = "unknown"
		}
		out = append(out, model.RSSItem{
			SourceID: "mikan", InfoHash: hash, DedupeKey: hash, GUID: "mikan:" + hash,
			SubgroupKey: key, SubgroupName: group, RawTitle: rawTitle,
			Episode: parsed.Episode, EpisodeAbs: parsed.EpisodeAbs, Version: parsed.Version,
			Season: parsed.Season, Resolution: parsed.Resolution, Lang: parsed.Lang, Codec: parsed.Codec,
			Kind: parsed.Kind, IsBatch: parsed.IsBatch, BatchStart: parsed.BatchStart, BatchEnd: parsed.BatchEnd,
			TorrentURL: resolveURL(m.BaseURL, href), PublishedAtCST: parseMikanPageDate(dateText), ParseFailed: !parsed.Parsed,
		})
	}
	return out, nil
}

func (m *Mikan) Search(ctx context.Context, keyword string) ([]model.RSSItem, error) {
	u := fmt.Sprintf("%s/RSS/Search?searchstr=%s", strings.TrimRight(m.BaseURL, "/"), url.QueryEscape(keyword))
	resp, err := m.Client.Do(ctx, u, httpclient.RequestOptions{SourceID: "mikan", ProxyMode: m.ProxyMode, Timeout: 20 * time.Second})
	if err != nil {
		return nil, err
	}
	return parseRSS(resp.Body, "mikan", m.BaseURL)
}

func (m *Mikan) ResolveTorrent(ctx context.Context, torrentURL string) ([]byte, error) {
	torrentURL = strings.TrimSpace(torrentURL)
	if strings.HasPrefix(torrentURL, "magnet:") {
		if i := strings.Index(torrentURL, "btih:"); i >= 0 {
			hash := torrentURL[i+5:]
			if j := strings.IndexByte(hash, '&'); j >= 0 {
				hash = hash[:j]
			}
			torrentURL = hash
		}
	}
	if len(torrentURL) == 40 && regexp.MustCompile(`^[0-9a-fA-F]{40}$`).MatchString(torrentURL) {
		torrentURL = strings.TrimRight(m.BaseURL, "/") + "/Home/Episode/" + strings.ToLower(torrentURL)
	}
	if torrentURL == "" {
		return nil, fmt.Errorf("种子地址为空")
	}
	if strings.Contains(torrentURL, "/Home/Episode/") {
		page, err := m.Client.Do(ctx, torrentURL, httpclient.RequestOptions{SourceID: "mikan", ProxyMode: m.ProxyMode, Timeout: 30 * time.Second})
		if err != nil {
			return nil, err
		}
		re := regexp.MustCompile(`href="(/Download/[^"]+\.torrent)"`)
		if mm := re.FindSubmatch(page.Body); mm != nil {
			torrentURL = resolveURL(m.BaseURL, string(mm[1]))
		} else {
			return nil, fmt.Errorf("Episode 页面未找到 .torrent 直链")
		}
	}
	resp, err := m.Client.Do(ctx, torrentURL, httpclient.RequestOptions{SourceID: "mikan", ProxyMode: m.ProxyMode, Timeout: 30 * time.Second})
	if err != nil {
		return nil, err
	}
	if len(resp.Body) < 20 {
		return nil, fmt.Errorf("种子内容为空")
	}
	return resp.Body, nil
}

func parseSlashDate(s string) (string, error) {
	parts := strings.Split(s, "/")
	if len(parts) != 3 {
		return "", fmt.Errorf("bad date")
	}
	m, _ := strconv.Atoi(parts[0])
	d, _ := strconv.Atoi(parts[1])
	y, _ := strconv.Atoi(parts[2])
	if y < 100 {
		y += 2000
	}
	return fmt.Sprintf("%04d-%02d-%02d", y, m, d), nil
}

func parseMikanPageDate(s string) string {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "发布"))
	s = strings.TrimSpace(s)
	now := time.Now().In(util.CST)
	layouts := []string{
		"1/2/2006 3:04 PM", "1/2/2006 15:04", "2006/01/02 15:04", "2006/1/2 15:04",
		"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-1-2 15:04", "2006年1月2日 15:04",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, util.CST); err == nil {
			return util.FormatTime(t)
		}
	}
	for _, prefix := range []string{"今天", "昨天"} {
		if strings.HasPrefix(s, prefix) {
			clock := strings.TrimSpace(strings.TrimPrefix(s, prefix))
			t, err := time.ParseInLocation("15:04", clock, util.CST)
			if err != nil {
				continue
			}
			day := now
			if prefix == "昨天" {
				day = day.AddDate(0, 0, -1)
			}
			return util.FormatTime(time.Date(day.Year(), day.Month(), day.Day(), t.Hour(), t.Minute(), 0, 0, util.CST))
		}
	}
	for _, layout := range []string{"1月2日 15:04", "01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, s, util.CST); err == nil {
			return util.FormatTime(time.Date(now.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, util.CST))
		}
	}
	return ""
}

func parseWeekdayJST(s string) int {
	if strings.Contains(s, "星期天") || strings.Contains(s, "周天") {
		return 0
	}
	for i, name := range []string{"日", "一", "二", "三", "四", "五", "六"} {
		if strings.Contains(s, "星期"+name) || strings.Contains(s, "周"+name) {
			return i
		}
	}
	return -1
}

func cleanMikanTitle(title string) string {
	title = strings.TrimSpace(title)
	title = strings.TrimSuffix(title, "-")
	return strings.TrimSpace(title)
}

func hasClass(n *html.Node, class string) bool {
	if n == nil {
		return false
	}
	for _, c := range strings.Fields(attr(n, "class")) {
		if c == class {
			return true
		}
	}
	return false
}

func attr(n *html.Node, key string) string {
	if n == nil {
		return ""
	}
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func textContent(n *html.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && c.Data == "script" {
				continue
			}
			walk(c)
		}
	}
	walk(n)
	return strings.TrimSpace(b.String())
}

func findFirst(n *html.Node, pred func(*html.Node) bool) *html.Node {
	if n == nil {
		return nil
	}
	if pred(n) {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if r := findFirst(c, pred); r != nil {
			return r
		}
	}
	return nil
}

func findNodes(n *html.Node, pred func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if pred(x) {
			out = append(out, x)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return out
}
