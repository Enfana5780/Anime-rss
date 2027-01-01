package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/httpclient"
	"github.com/Enfana5780/anime-rss/internal/metadata"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

type fixtureTransport func(*http.Request) string

func (f fixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	body := f(req)
	if body == "" {
		return nil, fmt.Errorf("offline")
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}
func automationApp(t *testing.T, f fixtureTransport) *App {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", dir)
	d, err := db.Open(filepath.Join(dir, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := d.SetSetting("save_root", dir); err != nil {
		t.Fatal(err)
	}
	log := util.DiscardLogger()
	c := httpclient.NewWithTransport(log, f)
	c.SetInterval(0)
	return &App{DB: d, Log: log, Client: c, Bangumi: metadata.NewBangumi("https://fixture.invalid", c, d, log), checking: map[int64]bool{}}
}

// Exercise the rollback switch with the original HTML and RSS fixtures.
func legacyMikanApp(t *testing.T, f fixtureTransport) *App {
	t.Helper()
	a := automationApp(t, f)
	if err := a.DB.SetSetting("mikan_api_v1", "false"); err != nil {
		t.Fatal(err)
	}
	return a
}

func addFeed(t *testing.T, a *App, policy string, latest bool) int64 {
	t.Helper()
	id, err := a.DB.CreateSubscription(&model.Subscription{Title: "Show", Mode: "custom_url", SourceID: "custom", Params: map[string]any{"url": "https://example.invalid/rss"}, Filters: model.Filters{LatestOnly: latest, Resolutions: []string{"1080p"}}, Enabled: true, BackfillPolicy: policy, SaveTemplate: "${title}"})
	if err != nil {
		t.Fatal(err)
	}
	return id
}
func feedXML(n int) string {
	body := "<rss version=\"2.0\"><channel><title>Show</title>"
	for i := 1; i <= n; i++ {
		body += fmt.Sprintf(`<item><title>Show - %02d [1080p]</title><guid>%040x</guid><pubDate>Fri, 04 Dec 2026 22:30:00 +0800</pubDate><enclosure url="https://example.invalid/%d.torrent" type="application/x-bittorrent"/></item>`, i, i, i)
	}
	return body + "</channel></rss>"
}
func TestBaselineAndFeedReuse(t *testing.T) {
	requests := 0
	n := 3
	a := automationApp(t, func(*http.Request) string { requests++; return feedXML(n) })
	id := addFeed(t, a, "none", true)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		r, err := a.CheckSubscription(ctx, id, "scheduled")
		if err != nil || r.Fetched != 3 || len(r.Records) != 0 {
			t.Fatalf("pass %d: %+v %v", i, r, err)
		}
	}
	preview, err := a.FillPreview(ctx, id, "missing")
	if err != nil || len(preview.Entries) != 3 || !preview.Entries[0].Selected {
		t.Fatalf("manual fill: %+v %v", preview, err)
	}
	if requests != 1 {
		t.Fatalf("requests=%d", requests)
	}
	n = 5
	for _, e := range a.feeds {
		e.expires = time.Now().Add(-time.Minute)
	}
	r, err := a.CheckSubscription(ctx, id, "scheduled")
	if err != nil || len(r.Records) != 1 || *r.Records[0].Episode != 5 || r.Failed != 1 || r.NewEpisode {
		t.Fatalf("latest + failed push: %+v %v", r, err)
	}
	sch, _ := a.DB.GetSchedule(id)
	if sch.FoundThisWeek || sch.ConsecutiveFailures != 1 {
		t.Fatalf("push failure must retry: %+v", sch)
	}
}
func TestRepairStoredClockAndRespectManual(t *testing.T) {
	a := automationApp(t, nil)
	id := addFeed(t, a, "none", false)
	sch, _ := a.DB.GetSchedule(id)
	sch.WeekdayCST = 5
	sch.TCST = "00:15"
	sch.TLocked = true
	sch.NextPollAt = "2026-12-11T00:00:00+08:00"
	sch.LearnedSamplesJSON = ""
	sch.LearnedSamples = []string{"2026-11-13T22:35:00+08:00", "2026-11-21T01:30:00+08:00", "2026-11-27T22:30:00+08:00"}
	if err := a.DB.SaveSchedule(sch); err != nil {
		t.Fatal(err)
	}
	now, _ := util.ParseTime("2026-12-04T23:59:00+08:00")
	a.repairLearnedWindows(now)
	sch, _ = a.DB.GetSchedule(id)
	if sch.WeekdayCST != 6 || sch.TCST != "00:15" || sch.NextPollAt != "2026-12-05T00:00:00+08:00" {
		t.Fatalf("wrong day: %+v", sch)
	}
	sub, err := a.UpdateSubscription(context.Background(), id, SubscriptionRequest{Params: map[string]any{"weekday_cst": float64(5), "t_cst": "00:15", "t_locked": true}})
	if err != nil || sub.Params["weekday_cst"] != float64(5) {
		t.Fatal(sub, err)
	}
	a.repairLearnedWindows(now)
	sch, _ = a.DB.GetSchedule(id)
	if sch.WeekdayCST != 5 {
		t.Fatal("explicit civil day overwritten")
	}
}
func TestFinaleRequiresCompletionAndConfirmation(t *testing.T) {
	for _, total := range []int{0, 12, 13} {
		t.Run(fmt.Sprint(total), func(t *testing.T) {
			count := 0
			a := automationApp(t, func(*http.Request) string {
				count++
				if total == 0 {
					return ""
				}
				return fmt.Sprintf(`{"id":42,"total_episodes":%d}`, total)
			})
			aid, err := a.DB.CreateAnime(&model.Anime{Title: "Show", Kind: "tv", Status: "airing", TotalEpisodes: 12, BGMSubjectID: 42})
			if err != nil {
				t.Fatal(err)
			}
			id, err := a.DB.CreateSubscription(&model.Subscription{Title: "Show", SourceID: "mikan", Mode: "bangumi_subgroup", Enabled: true, AnimeID: &aid, SaveTemplate: "${title}"})
			if err != nil {
				t.Fatal(err)
			}
			if err := a.DB.CachePut("bangumi", "subject:42", `{"id":42,"total_episodes":12}`, 3600, ""); err != nil {
				t.Fatal(err)
			}
			a.refreshSubscriptionsMetadata()
			ep := 12.0
			rid, err := a.DB.CreateDownloadRecord(&model.DownloadRecord{SubscriptionID: &id, AnimeID: &aid, Episode: &ep, Status: "sent"})
			if err != nil {
				t.Fatal(err)
			}
			a.checkAnimeCompletion(aid)
			if count != 0 {
				t.Fatal("sent or known total triggered refresh")
			}
			if err := a.DB.MarkDownloadCompleted(rid, "episode.mkv"); err != nil {
				t.Fatal(err)
			}
			if err := a.DB.SetPostprocessStatus(rid, "done", ""); err != nil {
				t.Fatal(err)
			}
			a.updateLifecycle()
			an, _ := a.DB.GetAnime(aid)
			sub, _ := a.DB.GetSubscription(id)
			if count != 1 || (an.Status == "archived") != (total == 12) || sub.Enabled != (total != 12) {
				t.Fatalf("total=%d requests=%d status=%s enabled=%t", total, count, an.Status, sub.Enabled)
			}
			if total == 12 {
				if err := a.RestoreSubscription(id); err != nil {
					t.Fatal(err)
				}
				a.updateLifecycle()
				restored, _ := a.DB.GetSubscription(id)
				if !restored.Enabled || restored.AnimeStatus == "archived" {
					t.Fatal("manual restoration lost")
				}
			}
			if total == 13 && an.TotalEpisodes != 13 {
				t.Fatal("extension lost")
			}
		})
	}
}
func TestPriorityStopsRequests(t *testing.T) {
	calls := 0
	a := legacyMikanApp(t, func(req *http.Request) string {
		calls++
		if req.URL.Query().Get("subgroupid") != "1" {
			t.Error("unexpected fallback", req.URL)
		}
		return feedXML(1)
	})
	backup, err := a.DB.GetSource("nyaa")
	if err != nil {
		t.Fatal(err)
	}
	backup.Enabled = true
	if err := a.DB.UpdateSource(*backup); err != nil {
		t.Fatal(err)
	}
	sub := &model.Subscription{SourceID: "mikan", BackupSourceIDs: []string{"nyaa"}, Mode: "bangumi_subgroup", Subgroups: []model.Subgroup{{Name: "A", SubgroupKey: "a", SourceGroupID: "1"}, {Name: "B", SubgroupKey: "b", SourceGroupID: "2"}}}
	items, err := a.fetchFeeds(context.Background(), sub, &model.Anime{Title: "Show", MikanBangumiID: 1}, false, nil, db.Baseline{})
	if err != nil || len(items) != 1 || calls != 1 {
		t.Fatal(err, len(items), calls)
	}
}

func TestMissingTotalRefreshOnlyWhenDue(t *testing.T) {
	calls := 0
	a := automationApp(t, func(req *http.Request) string { calls++; return `{"id":42,"total_episodes":0}` })
	aid, err := a.DB.CreateAnime(&model.Anime{Title: "Show", Kind: "tv", Status: "airing", BGMSubjectID: 42})
	if err != nil {
		t.Fatal(err)
	}
	id, err := a.DB.CreateSubscription(&model.Subscription{Title: "Show", SourceID: "mikan", Mode: "bangumi_subgroup", Enabled: true, AnimeID: &aid})
	if err != nil {
		t.Fatal(err)
	}
	a.refreshSubscriptionsMetadata()
	a.refreshSubscriptionsMetadata()
	if calls != 1 {
		t.Fatalf("fresh metadata queried %d times", calls)
	}
	an, err := a.DB.GetAnime(aid)
	if err != nil {
		t.Fatal(err)
	}
	an.MetadataFetchedAt = util.FormatTime(time.Now().AddDate(0, 0, -8))
	if err := a.DB.UpdateAnime(an); err != nil {
		t.Fatal(err)
	}
	if err := a.DB.SetSubscriptionEnabled(id, false); err != nil {
		t.Fatal(err)
	}
	a.refreshSubscriptionsMetadata()
	if calls != 1 {
		t.Fatal("disabled subscription fetched")
	}
	if err := a.DB.SetSubscriptionEnabled(id, true); err != nil {
		t.Fatal(err)
	}
	a.refreshSubscriptionsMetadata()
	if calls != 2 {
		t.Fatal("week-old unknown total not refreshed")
	}
}

func TestLatestPolicyDoesNotBackfillAfterPushError(t *testing.T) {
	a := automationApp(t, func(*http.Request) string { return feedXML(3) })
	id := addFeed(t, a, "latest", false)
	for i := 0; i < 2; i++ {
		r, err := a.CheckSubscription(context.Background(), id, "scheduled")
		if err != nil || len(r.Records) != 1 || *r.Records[0].Episode != 3 {
			t.Fatalf("attempt %d %+v %v", i, r, err)
		}
	}
}
