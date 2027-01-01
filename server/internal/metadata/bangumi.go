package metadata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/httpclient"
	"github.com/Enfana5780/anime-rss/internal/util"
)

type Bangumi struct {
	mu          sync.RWMutex
	APIBase     string
	UserAgent   string
	Client      *httpclient.Client
	DB          *db.DB
	Log         *util.Logger
	proxyMode   string
	unreachable map[string]routeFailure
}

func (b *Bangumi) SetAPIBase(v string) {
	b.mu.Lock()
	b.APIBase = strings.TrimRight(v, "/")
	b.mu.Unlock()
}

func (b *Bangumi) APIBaseURL() string {
	b.mu.RLock()
	v := b.APIBase
	b.mu.RUnlock()
	return v
}

func (b *Bangumi) SetUserAgent(v string) {
	b.mu.Lock()
	b.UserAgent = v
	b.mu.Unlock()
}

func (b *Bangumi) UserAgentValue() string {
	b.mu.RLock()
	v := b.UserAgent
	b.mu.RUnlock()
	return v
}

type Subject struct {
	CountOnly     bool              `json:"-"`
	ID            int64             `json:"id"`
	Name          string            `json:"name"`
	NameCN        string            `json:"name_cn"`
	Date          string            `json:"date"`
	Platform      string            `json:"platform"`
	TotalEpisodes int               `json:"total_episodes"`
	Eps           int               `json:"eps"`
	Summary       string            `json:"summary"`
	Images        map[string]string `json:"images"`
	Infobox       []InfoBox         `json:"infobox"`
	Aliases       []string          `json:"aliases,omitempty"`
	WeekdayJST    int               `json:"weekday_jst"`
	EndDate       string            `json:"end_date,omitempty"`
	OfficialSite  string            `json:"official_site,omitempty"`
}

type InfoBox struct {
	Key   string `json:"key"`
	Value any    `json:"value"`
}

type Relation struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	NameCN   string `json:"name_cn"`
	Relation string `json:"relation"`
	Type     int    `json:"type"`
}

type SearchCandidate struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	NameCN   string `json:"name_cn"`
	Date     string `json:"date"`
	Episodes int    `json:"eps"`
	Image    string `json:"image"`
	Summary  string `json:"summary,omitempty"`
}

func NewBangumi(apiBase string, client *httpclient.Client, dbh *db.DB, log *util.Logger) *Bangumi {
	return &Bangumi{APIBase: strings.TrimRight(apiBase, "/"), UserAgent: httpclient.DefaultUserAgent, Client: client, DB: dbh, Log: log}
}

func (b *Bangumi) Subject(ctx context.Context, id int64, force bool) (*Subject, error) {
	return b.subject(ctx, id, force, true)
}

// CachedEpisodeCount is only a signal to recheck a disagreement. Cached
// values alone must never authorize archiving, even within their TTL.
func (b *Bangumi) CachedEpisodeCount(id int64) int {
	if id <= 0 {
		return 0
	}
	payload, _, _, _, ok := b.DB.CacheGet("bangumi", "subject:"+strconv.FormatInt(id, 10))
	var s Subject
	if !ok || json.Unmarshal([]byte(payload), &s) != nil || s.ID != id {
		return 0
	}
	normalizeSeasonCount(&s)
	return s.TotalEpisodes
}

// ConfirmSubject must not make an irreversible decision using stale fallback data.
func (b *Bangumi) ConfirmSubject(ctx context.Context, id int64) (*Subject, error) {
	subject, err := b.subject(ctx, id, true, false)
	if err == nil && (subject.ID != id || subject.TotalEpisodes > 0) {
		return subject, nil
	}
	// Only use the official web page for the default API. A custom endpoint
	// may be private. Never send its subject IDs to another service.
	if id > 0 && b.APIBaseURL() == "https://api.bgm.tv" && ctx.Err() == nil {
		total, e := b.webEpisodeCount(ctx, id, "https://bangumi.tv")
		if IsNetworkFailure(e) && ctx.Err() == nil {
			total, e = b.webEpisodeCount(ctx, id, "https://bgm.tv")
		}
		if e == nil {
			if subject == nil {
				subject = &Subject{ID: id, WeekdayJST: -1, CountOnly: true}
			}
			subject.TotalEpisodes = total
			return subject, nil
		}
		if IsNetworkFailure(err) && !IsNetworkFailure(e) {
			return nil, fmt.Errorf("Bangumi 网页未能核对话数: %v", e)
		}
	}
	return subject, err
}

func (b *Bangumi) subject(ctx context.Context, id int64, force, allowStale bool) (*Subject, error) {
	key := strconv.FormatInt(id, 10)
	if !force {
		if payload, fetchedAt, _, ttl, ok := b.DB.CacheGet("bangumi", "subject:"+key); ok {
			if t, err := util.ParseTime(fetchedAt); err == nil && time.Since(t) < time.Duration(ttl)*time.Second {
				var s Subject
				if json.Unmarshal([]byte(payload), &s) == nil && s.ID == id {
					normalizeSeasonCount(&s)
					return &s, nil
				}
			}
		}
	}
	u := fmt.Sprintf("%s/v0/subjects/%d", b.APIBaseURL(), id)
	headers := map[string]string{"User-Agent": b.UserAgentValue(), "Accept": "application/json"}
	if payload, _, lastModified, _, ok := b.DB.CacheGet("bangumi", "subject:"+key); ok && lastModified != "" {
		headers["If-Modified-Since"] = lastModified
		_ = payload
	}
	resp, err := b.request(ctx, u, httpclient.RequestOptions{SourceID: "bangumi", Headers: headers, Timeout: 8 * time.Second})
	if err != nil {
		if !allowStale {
			return nil, err
		}
		// Stale cache is preferable to an empty detail page.
		if payload, _, _, _, ok := b.DB.CacheGet("bangumi", "subject:"+key); ok {
			var s Subject
			if json.Unmarshal([]byte(payload), &s) == nil && s.ID == id {
				normalizeSeasonCount(&s)
				return &s, nil
			}
		}
		return nil, err
	}
	if resp.Status == 304 {
		if payload, _, _, _, ok := b.DB.CacheGet("bangumi", "subject:"+key); ok {
			var s Subject
			if json.Unmarshal([]byte(payload), &s) == nil && s.ID == id {
				normalizeSeasonCount(&s)
				return &s, nil
			}
		}
	}
	var s Subject
	if err := json.Unmarshal(resp.Body, &s); err != nil {
		return nil, fmt.Errorf("Bangumi 返回格式异常: %w", err)
	}
	if s.ID != id {
		return nil, fmt.Errorf("Bangumi 条目不匹配，预期 %d，返回 %d", id, s.ID)
	}
	enrichSubject(&s)
	payload, _ := json.Marshal(s)
	_ = b.DB.CachePut("bangumi", "subject:"+key, string(payload), 3600, resp.Header.Get("Last-Modified"))
	logCache(b.Log, "bangumi subject", id, len(resp.Body))
	return &s, nil
}

// Bangumi total_episodes may include credit sequences and specials. Prefer
// the announced season length, then the regular episode count. Apply this
// rule to old cached responses as well, including HTTP 304 responses.
func normalizeSeasonCount(s *Subject) {
	for _, box := range s.Infobox {
		if strings.TrimSpace(box.Key) == "话数" {
			if n := toInt(box.Value); n > 0 {
				s.TotalEpisodes = n
				return
			}
		}
	}
	if s.Eps > 0 {
		s.TotalEpisodes = s.Eps
	}
}

func enrichSubject(s *Subject) {
	normalizeSeasonCount(s)
	for _, box := range s.Infobox {
		switch box.Key {
		case "话数":
			if s.Eps == 0 {
				s.Eps = toInt(box.Value)
			}
		case "放送开始":
			if s.Date == "" {
				s.Date = normalizeBGMDate(toString(box.Value))
			}
		case "放送星期":
			s.WeekdayJST = parseBGMWeekday(toString(box.Value))
		case "播放结束":
			s.EndDate = normalizeBGMDate(toString(box.Value))
		case "官方网站":
			s.OfficialSite = toString(box.Value)
		case "别名":
			s.Aliases = toStringSlice(box.Value)
		case "中文名":
			if s.NameCN == "" {
				s.NameCN = toString(box.Value)
			}
		}
	}
}

func normalizeBGMDate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	for _, layout := range []string{"2006年1月2日", "2006-01-02", "2006/01/02", "2006-01"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return s
}

func parseBGMWeekday(s string) int {
	if strings.Contains(s, "天") {
		return 0
	}
	for i, name := range []string{"日", "一", "二", "三", "四", "五", "六"} {
		if strings.Contains(s, name) {
			return i
		}
	}
	return -1
}

func toInt(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		return n
	}
	return 0
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func toStringSlice(v any) []string {
	switch x := v.(type) {
	case []any:
		var out []string
		for _, item := range x {
			if m, ok := item.(map[string]any); ok {
				if s, ok := m["v"].(string); ok {
					out = append(out, s)
				}
			} else if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		if x == "" {
			return nil
		}
		return []string{x}
	}
	return nil
}

func (b *Bangumi) Search(ctx context.Context, keyword string) ([]SearchCandidate, error) {
	key := "search:" + keyword
	if payload, fetchedAt, _, _, ok := b.DB.CacheGet("bangumi", key); ok {
		if t, err := util.ParseTime(fetchedAt); err == nil && time.Since(t) < 30*time.Minute {
			var out []SearchCandidate
			if json.Unmarshal([]byte(payload), &out) == nil {
				return out, nil
			}
		}
	}
	body, _ := json.Marshal(map[string]any{"keyword": keyword, "filter": map[string]any{"type": []int{2}}})
	resp, err := b.request(ctx, b.APIBaseURL()+"/v0/search/subjects?limit=20", httpclient.RequestOptions{
		SourceID: "bangumi-search", Method: "POST", Body: body,
		Headers: map[string]string{"Content-Type": "application/json", "Accept": "application/json"},
		Timeout: 20 * time.Second,
	})
	if err == nil {
		var r struct {
			Data []struct {
				ID       int64             `json:"id"`
				Name     string            `json:"name"`
				NameCN   string            `json:"name_cn"`
				Date     string            `json:"date"`
				Eps      int               `json:"eps"`
				Summary  string            `json:"summary"`
				Images   map[string]string `json:"images"`
				Platform string            `json:"platform"`
			} `json:"data"`
		}
		if json.Unmarshal(resp.Body, &r) == nil && len(r.Data) > 0 {
			out := make([]SearchCandidate, 0, len(r.Data))
			for _, d := range r.Data {
				out = append(out, SearchCandidate{ID: d.ID, Name: d.Name, NameCN: d.NameCN, Date: d.Date, Episodes: d.Eps, Image: httpsURL(d.Images["common"]), Summary: d.Summary})
			}
			payload, _ := json.Marshal(out)
			_ = b.DB.CachePut("bangumi", key, string(payload), 1800, "")
			return out, nil
		}
	}
	return b.searchLegacy(ctx, keyword)
}

func (b *Bangumi) searchLegacy(ctx context.Context, keyword string) ([]SearchCandidate, error) {
	u := fmt.Sprintf("%s/search/subject/%s?type=2&responseGroup=large&max_results=20", b.APIBaseURL(), url.PathEscape(keyword))
	resp, err := b.request(ctx, u, httpclient.RequestOptions{
		SourceID: "bangumi-legacy", Headers: map[string]string{"User-Agent": b.UserAgentValue(), "Accept": "application/json"}, Timeout: 20 * time.Second,
	})
	if err != nil {
		return nil, err
	}
	var r struct {
		List []struct {
			ID      int64             `json:"id"`
			Name    string            `json:"name"`
			NameCN  string            `json:"name_cn"`
			AirDate string            `json:"air_date"`
			Eps     int               `json:"eps"`
			Summary string            `json:"summary"`
			Images  map[string]string `json:"images"`
		} `json:"list"`
	}
	if err := json.Unmarshal(resp.Body, &r); err != nil {
		return nil, err
	}
	out := make([]SearchCandidate, 0, len(r.List))
	for _, d := range r.List {
		out = append(out, SearchCandidate{ID: d.ID, Name: d.Name, NameCN: d.NameCN, Date: d.AirDate, Episodes: d.Eps, Image: httpsURL(d.Images["common"]), Summary: d.Summary})
	}
	payload, _ := json.Marshal(out)
	_ = b.DB.CachePut("bangumi", "search:"+keyword, string(payload), 1800, "")
	return out, nil
}

func (b *Bangumi) Relations(ctx context.Context, id int64) ([]Relation, error) {
	u := fmt.Sprintf("%s/v0/subjects/%d/subjects", b.APIBaseURL(), id)
	resp, err := b.request(ctx, u, httpclient.RequestOptions{SourceID: "bangumi", Headers: map[string]string{"User-Agent": b.UserAgentValue()}, Timeout: 20 * time.Second})
	if err != nil {
		return nil, err
	}
	var out []Relation
	if err := json.Unmarshal(resp.Body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func logCache(log *util.Logger, what string, id int64, size int) {
	if log != nil {
		log.Debugf("%s %d fetched (%d bytes)", what, id, size)
	}
}

func httpsURL(s string) string {
	if strings.HasPrefix(s, "http://") {
		return "https://" + strings.TrimPrefix(s, "http://")
	}
	return s
}
