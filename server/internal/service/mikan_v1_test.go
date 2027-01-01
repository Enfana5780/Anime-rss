package service

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/sources"
)

const apiFX = `{"id":123,"title":"FX战士久留美","description":"简介","bangumiUrl":"https://bgm.tv/subject/622288","totalEpisode":"12","subtitleGroups":[{"id":202,"name":"A","episodeCount":15}]}`

func TestMikanV1Season(t *testing.T) {
	for _, tc := range []struct {
		name, page, bgm string
		initial         int
		archive         bool
		bgmCalls        int
	}{
		{"confirmed", apiFX, "", 12, true, 0},
		{"unknown before", apiFX, "", 0, true, 0},
		{"pending", apiFX, "", 12, false, 0},
		{"no subject yet", apiFX, "", 0, true, 0},
		{"missing count", strings.Replace(apiFX, `"12"`, `"0"`, 1), fxAPI, 0, true, 1},
		{"unknown and offline", strings.Replace(apiFX, `"12"`, `"0"`, 1), "", 0, false, 1},
		{"conflict", strings.Replace(apiFX, `"12"`, `"13"`, 1), fxAPI, 12, false, 1},
		{"wrong entry", strings.Replace(apiFX, "622288", "600001", 1), fxAPI, 12, false, 0},
		{"wrong id", strings.Replace(apiFX, "123", "456", 1), "", 12, false, 1},
		{"cached conflict", apiFX, "", 12, false, 1},
		{"cached rechecked", apiFX, fxAPI, 12, true, 1},
		{"cache only", "", "", 12, false, 1},
		{"mirror", apiFX, "", 12, false, 1},
		{"user opt out", apiFX, fxAPI, 12, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api, bgm := 0, 0
			a := automationApp(t, func(r *http.Request) string {
				switch r.URL.Path {
				case "/api/v1/bangumi/123":
					api++
					return tc.page
				case "/Home/Bangumi/123":
					return ""
				case "/v0/subjects/622288":
					bgm++
					return tc.bgm
				default:
					t.Errorf("unexpected request %v", r.URL)
					return ""
				}
			})
			subject := int64(622288)
			if tc.name == "no subject yet" {
				subject = 0
			}
			aid, sid := fxSubscription(t, a, subject, tc.initial)
			if strings.HasPrefix(tc.name, "cached ") {
				if err := a.DB.CachePut("bangumi", "subject:622288", `{"id":622288,"eps":13}`, 3600, ""); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "cache only" {
				if err := a.DB.CachePut("mikan_page", "v1:https://mikanani.kas.pub:123", `{"api_id":123,"total_episodes":12,"bgm_subject_id":622288}`, 86400, ""); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "mirror" {
				src, err := a.DB.GetSource("mikan")
				if err != nil {
					t.Fatal(err)
				}
				src.BaseURL = "https://mirror.invalid"
				if err = a.DB.UpdateSource(*src); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "user opt out" {
				if err := a.DB.SetSetting("mikan_archive_fallback", "false"); err != nil {
					t.Fatal(err)
				}
			}
			state := "completed"
			if tc.name == "pending" {
				state = "sent"
			}
			fxRecord(t, a, aid, sid, 12, state)
			a.checkAnimeCompletion(aid)
			sub, err := a.DB.GetSubscription(sid)
			if err != nil {
				t.Fatal(err)
			}
			if (sub.AnimeStatus == "archived") != tc.archive || bgm != tc.bgmCalls || api > 1 || (tc.archive && sub.TotalEpisodes != 12) {
				t.Fatalf("status=%s total=%d api=%d bgm=%d note=%s", sub.AnimeStatus, sub.TotalEpisodes, api, bgm, a.seasonNote(aid))
			}
			if tc.name == "conflict" && !strings.Contains(a.seasonNote(aid), "不一致") {
				t.Fatal("missing conflict note")
			}
			if tc.name == "confirmed" && api != 1 {
				t.Fatal("missing live confirmation")
			}
		})
	}
}

func apiResource(n, group int) string {
	return fmt.Sprintf(`{"title":"[ABC] Show S03E%02d [1080p]","hash":"%040x","bangumiId":123,"subtitleGroupId":%d,"subtitleGroupName":"A","size":"1.5GB","publishedAt":"2026-12-25T16:15:03.001","torrentUrl":"http://mikanani.me/Download/20261225/%040x.torrent"}`, n, n, group, n)
}

func TestMikanV1MultiGroupAndCache(t *testing.T) {
	calls := 0
	a := automationApp(t, func(r *http.Request) string {
		calls++
		if r.URL.Path != "/api/v1/bangumi/123/episodes" || r.URL.Query().Get("pageSize") != "100" || r.URL.Query().Has("subtitleGroupId") {
			t.Fatal(r.URL)
		}
		switch r.URL.Query().Get("page") {
		case "1":
			return fmt.Sprintf(`{"items":[%s,%s],"page":1,"hasMore":true}`, apiResource(1, 202), apiResource(2, 382))
		case "2":
			return fmt.Sprintf(`{"items":[%s,%s],"page":2,"hasMore":false}`, apiResource(1, 202), apiResource(3, 370))
		}
		t.Fatal(r.URL)
		return ""
	})
	sub := &model.Subscription{SourceID: "mikan", Mode: "bangumi_subgroup", Subgroups: []model.Subgroup{{Name: "A", SubgroupKey: "a", SourceGroupID: "202"}, {Name: "B", SubgroupKey: "b", SourceGroupID: "370"}}}
	for i := 0; i < 2; i++ {
		items, err := a.fetchFeeds(context.Background(), sub, &model.Anime{ID: 9, MikanBangumiID: 123}, true, nil, db.Baseline{})
		if err != nil || len(items) != 2 || calls != 2 {
			t.Fatalf("items=%v calls=%d err=%v", items, calls, err)
		}
		it := items[1]
		if it.SubgroupKey != "b" || it.SubgroupName != "B" || it.Episode == nil || *it.Episode != 3 || it.BangumiID == nil || *it.BangumiID != 9 || it.PublishedAtCST != "2026-12-26T00:15:03+08:00" || it.SizeBytes != 1500000000 || !strings.HasPrefix(it.TorrentURL, "https://mikanani.kas.pub/Download/") {
			t.Fatal(it)
		}
	}
}

func TestMikanV1DetailCache(t *testing.T) {
	calls := 0
	a := automationApp(t, func(r *http.Request) string {
		calls++
		if r.URL.Path == "/api/v1/bangumi/123" {
			return apiFX
		}
		if r.URL.Path == "/api/v1/bangumi/123/episodes" {
			return fmt.Sprintf(`{"items":[%s],"page":1}`, apiResource(1, 202))
		}
		t.Fatal(r.URL)
		return ""
	})
	ctx := context.Background()
	p, fresh, err := a.fetchMikanPage(ctx, 123, false)
	if err != nil || !fresh || calls != 1 || p.ItemsLoaded || p.TotalEpisodes != 12 {
		t.Fatal(calls, p, err)
	}
	for n := 0; n < 2; n++ {
		page, live, err := a.readMikanPage(ctx, 123, false, true)
		if err != nil || live != (n == 0) || calls != 2 || len(page.Subgroups) != 1 || len(page.Subgroups[0].Items) != 1 {
			t.Fatal(page, live, calls, err)
		}
	}
}

func TestMikanV1Fallback(t *testing.T) {
	calls := 0
	a := automationApp(t, func(r *http.Request) string {
		calls++
		switch r.URL.Path {
		case "/api/v1/bangumi/123/episodes":
			if r.URL.Query().Get("subtitleGroupId") != "202" {
				t.Fatal(r.URL)
			}
			if r.URL.Query().Get("page") == "1" {
				return fmt.Sprintf(`{"items":[%s],"page":1,"hasMore":true}`, apiResource(7, 202))
			}
			return "invalid json"
		case "/RSS/Bangumi":
			if r.URL.Query().Get("subgroupid") != "202" {
				t.Fatal(r.URL)
			}
			return feedXML(1)
		case "/api/v1/bangumi/123":
			return "unavailable"
		case "/Home/Bangumi/123":
			return `<p class="bangumi-info">总集数：12</p>`
		case "/api/v1/search":
			return "{}"
		case "/RSS/Search":
			return feedXML(2)
		}
		t.Fatal(r.URL)
		return ""
	})
	m, _ := a.Adapter("mikan")
	ctx := context.Background()
	rows, err := m.FetchItems(ctx, sources.FetchParams{MikanID: 123, Subgroups: []sources.SubgroupRef{{SubgroupID: "202"}}})
	if err != nil || len(rows) != 1 || *rows[0].Episode != 1 || calls != 3 {
		t.Fatal(rows, err, calls)
	}
	page, _, err := a.fetchMikanPage(ctx, 123, true)
	if err != nil || page.TotalEpisodes != 12 || page.APIID != 0 {
		t.Fatal(err, page)
	}
	rows, err = m.Search(ctx, "Show")
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
}

func TestMikanV1CalendarAndSearch(t *testing.T) {
	calls := 0
	a := automationApp(t, func(r *http.Request) string {
		calls++
		q := r.URL.Query()
		switch r.URL.Path {
		case "/api/v1/bangumi":
			if q.Get("year") != "2026" || q.Get("season") != "秋" {
				t.Fatal(r.URL)
			}
			return `{"items":[{"id":123,"title":"FX战士久留美","type":"TV","dayOfWeek":"星期四","coverUrl":"/cover.png"},{"id":124,"title":"Film","type":"剧场版"},{"id":125,"title":"Show","type":"OVA"}]}`
		case "/api/v1/search":
			if q.Get("q") != "乱马1/2" || q.Get("page") != "1" {
				t.Fatal(r.URL)
			}
			return fmt.Sprintf(`{"items":[%s],"page":1,"total":1}`, apiResource(12, 202))
		default:
			t.Fatal(r.URL)
			return ""
		}
	})
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		rows, err := a.Season(ctx, 2026, "秋", false)
		if err != nil || len(rows) != 9 || calls != 1 {
			t.Fatal(err, calls)
		}
		for day, kind := range map[int]string{4: "tv", 7: "movie", 8: "ova"} {
			if len(rows[day].Anime) != 1 || rows[day].Anime[0].Kind != kind {
				t.Fatal(day, rows[day])
			}
		}
	}
	m, _ := a.Adapter("mikan")
	items, err := m.Search(ctx, "乱马1/2")
	if err != nil || len(items) != 1 || items[0].Episode == nil || *items[0].Episode != 12 || items[0].BangumiID != nil || calls != 2 {
		t.Fatal(err, items, calls)
	}
}
