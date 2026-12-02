package sources

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/httpclient"
	"github.com/Enfana5780/anime-rss/internal/model"
)

type GenericRSS struct {
	IDValue        string
	BaseURL        string
	SearchTemplate string
	Client         *httpclient.Client
	ProxyMode      string
}

func (g *GenericRSS) ID() string { return g.IDValue }

func (g *GenericRSS) Health(ctx context.Context) error {
	if g.BaseURL == "" {
		return nil
	}
	_, err := g.Client.Do(ctx, g.BaseURL, httpclient.RequestOptions{SourceID: g.IDValue, ProxyMode: g.ProxyMode, Timeout: 15 * time.Second})
	return err
}

func (g *GenericRSS) FetchItems(ctx context.Context, p FetchParams) ([]model.RSSItem, error) {
	var rawURL string
	switch {
	case p.CustomURL != "":
		rawURL = p.CustomURL
	case p.Keyword != "":
		rawURL = g.searchURL(p.Keyword)
	default:
		rawURL = g.BaseURL
	}
	if rawURL == "" {
		return nil, fmt.Errorf("订阅缺少 RSS 地址")
	}
	return g.fetchRSS(ctx, rawURL, p)
}

func (g *GenericRSS) Search(ctx context.Context, keyword string) ([]model.RSSItem, error) {
	rawURL := g.searchURL(keyword)
	if rawURL == "" {
		return nil, fmt.Errorf("该源不支持搜索")
	}
	return g.fetchRSS(ctx, rawURL, FetchParams{})
}

func (g *GenericRSS) searchURL(keyword string) string {
	tpl := g.SearchTemplate
	if tpl == "" {
		switch g.IDValue {
		case "dmhy":
			tpl = "https://share.dmhy.org/topics/rss/rss.xml?keyword=%s"
		case "nyaa":
			tpl = "https://nyaa.si/?page=rss&q=%s&c=0_0&f=0"
		default:
			return ""
		}
	}
	if !strings.Contains(tpl, "%s") {
		return ""
	}
	return strings.ReplaceAll(tpl, "%s", url.QueryEscape(keyword))
}

func (g *GenericRSS) fetchRSS(ctx context.Context, rawURL string, p FetchParams) ([]model.RSSItem, error) {
	resp, err := g.Client.Do(ctx, rawURL, httpclient.RequestOptions{SourceID: g.IDValue, ProxyMode: g.ProxyMode, Timeout: 30 * time.Second})
	if err != nil {
		return nil, err
	}
	items, err := parseRSS(resp.Body, g.IDValue, g.BaseURL)
	if err != nil {
		return nil, err
	}
	if g.IDValue == "dmhy" {
		for i := range items {
			if strings.HasPrefix(strings.ToLower(items[i].TorrentURL), "magnet:") && strings.Contains(items[i].GUID, "/topics/view/") {
				// dmhy enclosures are magnets; resolve the topic's .torrent link
				// only when the user actually pushes.
				items[i].TorrentURL = items[i].GUID
			}
		}
	}
	if p.AnimeID > 0 {
		id := p.AnimeID
		for i := range items {
			items[i].BangumiID = &id
		}
	}
	return items, nil
}

func (g *GenericRSS) ResolveTorrent(ctx context.Context, torrentURL string) ([]byte, error) {
	if torrentURL == "" {
		return nil, fmt.Errorf("该条目没有种子直链")
	}
	if strings.HasPrefix(strings.ToLower(torrentURL), "magnet:") {
		return nil, fmt.Errorf("该源只提供磁力链接，无法作为 .torrent 推送")
	}
	if !strings.HasPrefix(torrentURL, "http://") && !strings.HasPrefix(torrentURL, "https://") {
		return nil, fmt.Errorf("种子地址不是 http/https")
	}
	if g.IDValue == "dmhy" && strings.Contains(torrentURL, "/topics/view/") {
		page, err := g.Client.Do(ctx, torrentURL, httpclient.RequestOptions{SourceID: g.IDValue, ProxyMode: g.ProxyMode, Timeout: 30 * time.Second})
		if err != nil {
			return nil, err
		}
		re := regexp.MustCompile(`href="(//dl\.dmhy\.org/[^"]+\.torrent)"`)
		m := re.FindSubmatch(page.Body)
		if m == nil {
			return nil, fmt.Errorf("dmhy 页面未找到种子下载链接")
		}
		torrentURL = "https:" + string(m[1])
	}
	resp, err := g.Client.Do(ctx, torrentURL, httpclient.RequestOptions{SourceID: g.IDValue, ProxyMode: g.ProxyMode, Timeout: 30 * time.Second})
	if err != nil {
		return nil, err
	}
	if len(resp.Body) < 20 {
		return nil, fmt.Errorf("种子内容为空")
	}
	return resp.Body, nil
}
