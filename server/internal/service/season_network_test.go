package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Enfana5780/anime-rss/internal/httpclient"
	"github.com/Enfana5780/anime-rss/internal/model"
)

type seasonTransport func(*http.Request) (*http.Response, error)

func (f seasonTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func offlineSeasonApp(t *testing.T, html string) *App {
	a := legacyMikanApp(t, nil)
	c := httpclient.NewWithTransport(a.Log, seasonTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "mikanani.kas.pub" || html == "" {
			return nil, context.DeadlineExceeded
		}
		return fixtureTransport(func(*http.Request) string { return html }).RoundTrip(r)
	}))
	c.SetInterval(0)
	a.Client = c
	a.Bangumi.Client = c
	a.Bangumi.SetAPIBase("https://api.bgm.tv")
	return a
}

func TestSeasonNetworkFallback(t *testing.T) {
	const link = `<a href="https://bgm.tv/subject/622288">Bangumi</a>`
	const count = `<p class="bangumi-info">总集数：12</p>`
	for _, tc := range []struct {
		name, html string
		initial    int
		archive    bool
	}{
		{"same", link + count, 12, true},
		{"unknown", link + count, 0, true},
		{"disabled", link + count, 12, false},
		{"sent", link + count, 12, false},
		{"different subject", count + `<a href="https://bgm.tv/subject/33">Bangumi</a>`, 12, false},
		{"no subject", count, 12, false},
		{"no count", link, 12, false},
		{"different total", link + count, 13, false},
		{"cached only", "", 12, false},
		{"extra episode", link + count, 12, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := offlineSeasonApp(t, tc.html)
			aid, sid := fxSubscription(t, a, 622288, tc.initial)
			if tc.name == "disabled" {
				if err := a.DB.SetSetting("mikan_archive_fallback", "false"); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.DB.CachePut("mikan_page", "page:123", `{"items_loaded":true,"bgm_subject_id":622288,"total_episodes":12}`, 3600, ""); err != nil {
				t.Fatal(err)
			}
			state := "completed"
			if tc.name == "sent" {
				state = "sent"
			}
			fxRecord(t, a, aid, sid, 12, state)
			if tc.name == "extra episode" || tc.initial == 13 {
				fxRecord(t, a, aid, sid, 13, "completed")
			}
			if tc.name == "same" {
				a.checkAnimeCompletion(aid)
			} else if _, err := a.RefreshSubscriptionTotal(sid); err != nil {
				t.Fatal(err)
			}
			an, err := a.DB.GetAnime(aid)
			if err != nil {
				t.Fatal(err)
			}
			if (an.Status == "archived") != tc.archive || (tc.archive && an.TotalEpisodes != 12) {
				t.Fatalf("status=%s total=%d note=%s", an.Status, an.TotalEpisodes, a.seasonNote(aid))
			}
		})
	}
}

func TestRanmaSeasonNumbers(t *testing.T) {
	for _, mode := range []string{"records", "local"} {
		t.Run(mode, func(t *testing.T) {
			a := legacyMikanApp(t, nil)
			aid, err := a.DB.CreateAnime(&model.Anime{Title: "乱马1/2 第三季", Kind: "tv", Status: "airing"})
			if err != nil {
				t.Fatal(err)
			}
			subscribe := func() int64 {
				id, err := a.DB.CreateSubscription(&model.Subscription{AnimeID: &aid, Title: "乱马1/2 第三季", Enabled: true, Mode: "bangumi_subgroup", SourceID: "mikan", SaveTemplate: "${title}"})
				if err != nil {
					t.Fatal(err)
				}
				return id
			}
			old := subscribe()
			for i := 25; i <= 31; i++ {
				fxRecord(t, a, aid, old, float64(i), "completed")
			}
			if err := a.DeleteSubscription(old); err != nil {
				t.Fatal(err)
			}
			sid := subscribe()
			eps := map[int]bool{}
			for i := 1; i <= 12; i++ {
				if mode == "records" {
					fxRecord(t, a, aid, sid, float64(i), "completed")
				} else {
					eps[i] = true
				}
			}
			a.localCache = map[int64]localCacheEntry{sid: {At: time.Now(), Episodes: eps}}
			rows, err := a.ListSubscriptions()
			if err != nil || len(rows) != 1 {
				t.Fatalf("rows=%v err=%v", rows, err)
			}
			an, err := a.DB.GetAnime(aid)
			if err != nil {
				t.Fatal(err)
			}
			row := rows[0]
			preview := a.buildFillPreview(&row, an, nil, "missing")
			if row.AvailableCount != 12 || len(row.MissingEpisodes) != 0 || preview.Existing != 12 || len(preview.Missing) != 0 || row.FinalePending {
				t.Fatalf("list=%d missing=%v preview=%+v", row.AvailableCount, row.MissingEpisodes, preview)
			}
		})
	}
}

func TestNetworkCooldownAcrossSubscriptions(t *testing.T) {
	a := legacyMikanApp(t, nil)
	calls := map[string]int{}
	c := httpclient.NewWithTransport(a.Log, seasonTransport(func(r *http.Request) (*http.Response, error) {
		calls[r.URL.Host]++
		return nil, context.DeadlineExceeded
	}))
	c.SetInterval(0)
	a.Client = c
	a.Bangumi.Client = c
	a.Bangumi.SetAPIBase("https://api.bgm.tv")
	_, sid := fxSubscription(t, a, 622288, 0)
	if _, err := a.RefreshSubscriptionTotal(sid); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Bangumi.ConfirmSubject(context.Background(), 637802); err == nil {
		t.Fatal("expected network failure")
	}
	for _, host := range []string{"api.bgm.tv", "bangumi.tv", "bgm.tv", "mikanani.kas.pub"} {
		if calls[host] != 1 {
			t.Fatalf("duplicate or missing requests: %v", calls)
		}
	}
	a.Bangumi.SetConnectionMode("direct")
	if _, ok := a.TestBangumi(context.Background()); ok || calls["api.bgm.tv"] != 2 {
		t.Fatalf("settings did not reset cooldown: %v", calls)
	}
}
