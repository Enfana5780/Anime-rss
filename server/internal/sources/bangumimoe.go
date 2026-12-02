package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/httpclient"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/titleparser"
	"github.com/Enfana5780/anime-rss/internal/util"
)

type BangumiMoe struct {
	BaseURL   string
	Client    *httpclient.Client
	ProxyMode string
}

func (b *BangumiMoe) ID() string { return "bangumi_moe" }

func (b *BangumiMoe) Health(ctx context.Context) error {
	_, err := b.Client.Do(ctx, strings.TrimRight(b.BaseURL, "/")+"/api/bangumi/current", httpclient.RequestOptions{SourceID: "bangumi_moe", ProxyMode: b.ProxyMode, Timeout: 15 * time.Second})
	return err
}

type moeTorrent struct {
	ID          string   `json:"_id"`
	Title       string   `json:"title"`
	TagIDs      []string `json:"tag_ids"`
	TeamID      string   `json:"team_id"`
	PublishTime string   `json:"publish_time"`
	Magnet      string   `json:"magnet"`
	InfoHash    string   `json:"infoHash"`
	Size        string   `json:"size"`
}

type moeTorrentsResponse struct {
	Torrents  []moeTorrent `json:"torrents"`
	PageCount int          `json:"page_count"`
	Count     int          `json:"count"`
	Success   *bool        `json:"success"`
}

type MoeBangumi struct {
	ID        string `json:"_id"`
	Name      string `json:"name"`
	Credit    string `json:"credit"`
	StartDate int64  `json:"startDate"`
	EndDate   int64  `json:"endDate"`
	ShowOn    int    `json:"showOn"`
	TagID     string `json:"tag_id"`
	Icon      string `json:"icon"`
	Cover     string `json:"cover"`
}

func (b *BangumiMoe) postJSON(ctx context.Context, path string, payload any, out any) error {
	body, _ := json.Marshal(payload)
	resp, err := b.Client.Do(ctx, strings.TrimRight(b.BaseURL, "/")+path, httpclient.RequestOptions{
		SourceID: "bangumi_moe", ProxyMode: b.ProxyMode, Method: "POST", Body: body,
		Headers: map[string]string{"Content-Type": "application/json"},
		Timeout: 20 * time.Second,
	})
	if err != nil {
		return err
	}
	if err := json.Unmarshal(resp.Body, out); err != nil {
		return fmt.Errorf("bangumi.moe 返回格式异常: %w", err)
	}
	return nil
}

func (b *BangumiMoe) FetchItems(ctx context.Context, p FetchParams) ([]model.RSSItem, error) {
	if p.Keyword != "" {
		return b.Search(ctx, p.Keyword)
	}
	var torrents []moeTorrent
	if p.MoeTagID != "" {
		var resp moeTorrentsResponse
		err := b.postJSON(ctx, "/api/torrent/search", map[string]any{"type": "tag", "tag_id": p.MoeTagID, "p": 1}, &resp)
		if err != nil {
			// JSON is not official; RSS search is the fallback.
			if p.Title != "" {
				return b.searchRSS(ctx, p.Title)
			}
			return nil, err
		}
		torrents = resp.Torrents
	} else if p.Title != "" {
		return b.searchRSS(ctx, p.Title)
	}
	out := make([]model.RSSItem, 0, len(torrents))
	for _, t := range torrents {
		it := b.toItem(t)
		if p.AnimeID > 0 {
			id := p.AnimeID
			it.BangumiID = &id
		}
		out = append(out, it)
	}
	return out, nil
}

func (b *BangumiMoe) toItem(t moeTorrent) model.RSSItem {
	p := titleparser.Parse(t.Title)
	published := ""
	if tt := util.ParseFlexibleTime(t.PublishTime); !tt.IsZero() {
		published = util.FormatTime(tt)
	}
	torrentURL := strings.TrimRight(b.BaseURL, "/") + "/download/torrent/" + url.PathEscape(t.ID) + "/" + url.PathEscape(t.Title) + ".torrent"
	dedupe := t.InfoHash
	if dedupe == "" {
		dedupe = t.ID
	}
	return model.RSSItem{
		SourceID:       "bangumi_moe",
		InfoHash:       strings.ToLower(t.InfoHash),
		DedupeKey:      dedupe,
		GUID:           t.ID,
		SubgroupKey:    titleparser.NormalizeName(p.Subgroup),
		RawTitle:       t.Title,
		Episode:        p.Episode,
		EpisodeAbs:     p.EpisodeAbs,
		Version:        p.Version,
		Season:         p.Season,
		Resolution:     p.Resolution,
		Lang:           p.Lang,
		Codec:          p.Codec,
		Kind:           p.Kind,
		IsBatch:        p.IsBatch,
		BatchStart:     p.BatchStart,
		BatchEnd:       p.BatchEnd,
		TorrentURL:     torrentURL,
		SizeBytes:      parseHumanSize(t.Size),
		PublishedAtCST: published,
		MoeTeamID:      t.TeamID,
		MoeTorrentID:   t.ID,
		ParseFailed:    !p.Parsed,
	}
}

func (b *BangumiMoe) Search(ctx context.Context, keyword string) ([]model.RSSItem, error) {
	var resp moeTorrentsResponse
	err := b.postJSON(ctx, "/api/v2/torrent/search", map[string]any{"query": keyword, "p": 1}, &resp)
	if err != nil || (resp.Success != nil && !*resp.Success) {
		return b.searchRSS(ctx, keyword)
	}
	out := make([]model.RSSItem, 0, len(resp.Torrents))
	for _, t := range resp.Torrents {
		out = append(out, b.toItem(t))
	}
	return out, nil
}

func (b *BangumiMoe) searchRSS(ctx context.Context, keyword string) ([]model.RSSItem, error) {
	u := strings.TrimRight(b.BaseURL, "/") + "/rss/search/" + url.PathEscape(keyword)
	resp, err := b.Client.Do(ctx, u, httpclient.RequestOptions{SourceID: "bangumi_moe", ProxyMode: b.ProxyMode, Timeout: 20 * time.Second})
	if err != nil {
		return nil, err
	}
	items, err := parseRSS(resp.Body, "bangumi_moe", b.BaseURL)
	if err != nil {
		return nil, err
	}
	// RSS enclosure has the canonical download URL and a 0 length; keep it.
	return items, nil
}

func (b *BangumiMoe) ResolveTorrent(ctx context.Context, torrentURL string) ([]byte, error) {
	resp, err := b.Client.Do(ctx, torrentURL, httpclient.RequestOptions{SourceID: "bangumi_moe", ProxyMode: b.ProxyMode, Timeout: 30 * time.Second})
	if err != nil {
		return nil, err
	}
	if len(resp.Body) < 20 {
		return nil, fmt.Errorf("种子内容为空")
	}
	return resp.Body, nil
}

// CurrentBangumi returns the current season list. It is intentionally cached
// at the service layer because the payload is small but not tiny.
func (b *BangumiMoe) CurrentBangumi(ctx context.Context) ([]MoeBangumi, error) {
	resp, err := b.Client.Do(ctx, strings.TrimRight(b.BaseURL, "/")+"/api/bangumi/current", httpclient.RequestOptions{SourceID: "bangumi_moe", ProxyMode: b.ProxyMode, Timeout: 20 * time.Second})
	if err != nil {
		return nil, err
	}
	var list []MoeBangumi
	if err := json.Unmarshal(resp.Body, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (b *BangumiMoe) SearchBangumi(ctx context.Context, name string) (*MoeBangumi, error) {
	var out struct {
		Success bool       `json:"success"`
		Found   bool       `json:"found"`
		Bangumi MoeBangumi `json:"bangumi"`
	}
	if err := b.postJSON(ctx, "/api/bangumi/search", map[string]any{"name": name}, &out); err != nil {
		return nil, err
	}
	if !out.Found {
		return nil, fmt.Errorf("bangumi.moe 未找到番组")
	}
	return &out.Bangumi, nil
}

func (b *BangumiMoe) CoverURL(bg MoeBangumi) string {
	if bg.Cover == "" {
		return ""
	}
	return strings.TrimRight(b.BaseURL, "/") + "/" + strings.TrimLeft(bg.Cover, "/")
}
