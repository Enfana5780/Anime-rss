package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Enfana5780/anime-rss/internal/downloader"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func fxSubscription(t *testing.T, a *App, subject int64, total int) (int64, int64) {
	t.Helper()
	aid, err := a.DB.CreateAnime(&model.Anime{Title: "FX战士久留美", MikanBangumiID: 123, BGMSubjectID: subject, TotalEpisodes: total, MetadataFetchedAt: util.NowString()})
	if err != nil {
		t.Fatal(err)
	}
	sid, err := a.DB.CreateSubscription(&model.Subscription{AnimeID: &aid, Title: "FX战士久留美", Enabled: true, NotifyEnabled: true, Mode: "bangumi_subgroup", SourceID: "mikan", SaveTemplate: "${title}"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.DB.SQL.Exec("UPDATE schedule SET state='MISSED_WEEK', missed_weeks=1 WHERE subscription_id=?", sid); err != nil {
		t.Fatal(err)
	}
	return aid, sid
}

func fxRecord(t *testing.T, a *App, aid, sid int64, ep float64, status string) *model.DownloadRecord {
	t.Helper()
	rec := &model.DownloadRecord{SubscriptionID: &sid, AnimeID: &aid, Episode: &ep, Status: status, SavePath: "/vol3/private/video.mp4"}
	if status == "completed" {
		rec.CompletedAt = util.NowString()
		rec.PostprocessStatus = "done"
	}
	id, err := a.DB.CreateDownloadRecord(rec)
	if err != nil {
		t.Fatal(err)
	}
	rec.ID = id
	return rec
}

func TestFXFinaleRecovery(t *testing.T) {
	for _, mode := range []string{"upgrade", "scheduled", "live", "download-only", "notify-off"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			messages := make(chan string, 8)
			a := legacyMikanApp(t, func(req *http.Request) string {
				switch req.URL.Path {
				case "/Home/Bangumi/123":
					calls++
					return `<a href="https://example.invalid/subject/3">广告</a><a href="//bangumi.tv/subject/622288?ref=mikan">番组计划</a>`
				case "/v0/subjects/622288":
					calls++
					return `{"id":622288,"name_cn":"FX战士久留美","infobox":[{"key":"话数","value":"12"}]}`
				case "/notify":
					buf, _ := io.ReadAll(req.Body)
					messages <- string(buf)
					return "{}"
				default:
					t.Errorf("unexpected request %s", req.URL)
					return ""
				}
			})
			var err error
			a.Cipher, err = util.LoadOrCreateCipher(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			aid, sid := fxSubscription(t, a, 0, 0)
			if err = a.DB.CachePut("mikan_page", "page:123", `{"items_loaded":true,"bgm_subject_id":0}`, 3600, ""); err != nil {
				t.Fatal(err)
			}
			if err = a.DB.SaveNotificationPreferences("cat", ""); err != nil {
				t.Fatal(err)
			}
			events := []string{"finished", "download_completed", "missed_week"}
			if mode == "download-only" {
				events = []string{"download_completed"}
			}
			if mode == "notify-off" {
				if _, err = a.DB.SQL.Exec("UPDATE subscriptions SET notify_enabled=0 WHERE id=?", sid); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = a.DB.CreateNotification(&model.Notification{Name: "test", Enabled: true, Channel: "webhook", Config: map[string]any{"url": "https://fixture.invalid/notify"}, Events: events}); err != nil {
				t.Fatal(err)
			}
			for i := 1; i < 12; i++ {
				fxRecord(t, a, aid, sid, float64(i), "completed")
			}
			rec := fxRecord(t, a, aid, sid, 12, "completed")
			switch mode {
			case "upgrade":
				a.updateLifecycle()
			case "scheduled":
				if res, err := a.CheckSubscription(context.Background(), sid, "scheduled"); err != nil || !res.LogSkipped {
					t.Fatal(res, err)
				}
			default:
				a.processCompleted(rec, &downloader.TaskStatus{Completed: true, ContentPath: rec.SavePath})
			}
			sub, err := a.DB.GetSubscription(sid)
			if err != nil || sub.TotalEpisodes != 12 || sub.Enabled || sub.AnimeStatus != "archived" || sub.Schedule.MissedWeeks != 0 || sub.Schedule.NextPollAt != "" {
				t.Fatalf("not archived: %+v %v", sub, err)
			}
			a.updateLifecycle()
			a.refreshSubscriptionsMetadata()
			if calls != 2 {
				t.Fatal("expected one Mikan and one Bangumi lookup", calls)
			}
			if mode != "notify-off" {
				select {
				case raw := <-messages:
					var payload struct {
						Text  string
						Event string
					}
					if err = json.Unmarshal([]byte(raw), &payload); err != nil || payload.Event != "finished" || strings.Count(payload.Text, "\n") != 1 || !strings.HasSuffix(payload.Text, "🏁 本季完结 · FX战士久留美 第 12 集下载完成，已归档") || strings.Contains(raw, "/vol3/") {
						t.Fatal(raw, err)
					}
				case <-time.After(time.Second):
					t.Fatal("no finale notice")
				}
			}
			select {
			case m := <-messages:
				t.Fatal("unexpected extra notice", m)
			case <-time.After(25 * time.Millisecond):
			}
		})
	}
}

func TestFXMissingTotalDeduplicatesUntilNewEpisode(t *testing.T) {
	n := 0
	mikan := 0
	a := legacyMikanApp(t, func(r *http.Request) string {
		if r.URL.Path == "/Home/Bangumi/123" {
			mikan++
			return "<html></html>"
		}
		n++
		if n == 1 {
			return `{"id":622288,"total_episodes":0}`
		}
		return `{"id":622288,"eps":12}`
	})
	aid, sid := fxSubscription(t, a, 622288, 0)
	fxRecord(t, a, aid, sid, 11, "completed")
	a.updateLifecycle()
	a.refreshSubscriptionsMetadata()
	a.updateLifecycle()
	if n != 1 || mikan != 1 {
		t.Fatal(n, mikan)
	}
	final := fxRecord(t, a, aid, sid, 12, "sent")
	a.updateLifecycle()
	if n != 1 {
		t.Fatal("unconfirmed task", n)
	}
	if err := a.DB.MarkDownloadCompleted(final.ID, "file"); err != nil {
		t.Fatal(err)
	}
	if err := a.DB.SetPostprocessStatus(final.ID, "done", ""); err != nil {
		t.Fatal(err)
	}
	a.updateLifecycle()
	sub, err := a.DB.GetSubscription(sid)
	if err != nil || sub.AnimeStatus != "archived" || n != 2 {
		t.Fatal(sub, err, n)
	}
}

func TestFXOfflineFinaleDoesNotReportHiatus(t *testing.T) {
	a := legacyMikanApp(t, func(r *http.Request) string {
		if r.URL.Path != "/v0/subjects/622288" {
			t.Errorf("unexpected %s", r.URL)
		}
		return ""
	})
	aid, sid := fxSubscription(t, a, 622288, 12)
	fxRecord(t, a, aid, sid, 12, "completed")
	res, err := a.CheckSubscription(context.Background(), sid, "scheduled")
	if err != nil || !res.LogSkipped || !strings.Contains(res.Message, "待复核") {
		t.Fatal(res, err)
	}
	sub, err := a.DB.GetSubscription(sid)
	if err != nil || !sub.Enabled || sub.AnimeStatus == "archived" || sub.Schedule.State != "DAILY" {
		t.Fatal(sub, err)
	}
	list, err := a.ListSubscriptions()
	if err != nil || len(list) != 1 || !list[0].FinalePending {
		t.Fatal(list, err)
	}
}

func TestBuiltInNoticesOnlyShowGreetingAndStatus(t *testing.T) {
	for _, style := range []string{"cat", "gentle", "brief", "template"} {
		for event := range eventMeta {
			previews, err := NotificationPreview(style, legacyNotifyTemplate, event)
			if err != nil {
				t.Fatal(err)
			}
			for _, message := range previews {
				if strings.Contains(message, "qBittorrent") || strings.Contains(message, "字幕组") || strings.Contains(message, "/动画/") || strings.Contains(message, "1080p") || strings.Contains(message, "本周窗口") || strings.Count(message, "\n") > 1 {
					t.Fatal(message)
				}
			}
		}
	}
}

func TestFXOfficialPageFallback(t *testing.T) {
	for _, tc := range []struct {
		name, page string
		archived   bool
	}{
		{"verified", `<h1><a href="/subject/622288">FX</a></h1><ul id="infobox"><li><span>话数: </span>12</li></ul><a>OP</a><a>ED</a>`, true},
		{"wrong subject", `<h1><a href="/subject/42">other</a></h1><ul id="infobox"><li>话数：12</li></ul>`, false},
		{"only chapters", `<h1><a href="/subject/622288">FX</a></h1><a>12</a><a>OP</a><a>ED</a>`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := legacyMikanApp(t, func(r *http.Request) string {
				switch r.URL.Host {
				case "api.bgm.tv":
					return ""
				case "bangumi.tv":
					return tc.page
				case "mikanani.kas.pub":
					return `<p class="bangumi-info">总集数：12</p>`
				default:
					t.Errorf("unexpected request %v", r.URL)
					return ""
				}
			})
			a.Bangumi.SetAPIBase("https://api.bgm.tv")
			aid, sid := fxSubscription(t, a, 622288, 0)
			fxRecord(t, a, aid, sid, 12, "completed")
			a.updateLifecycle()
			sub, err := a.DB.GetSubscription(sid)
			if err != nil || (sub.AnimeStatus == "archived") != tc.archived {
				t.Fatal(sub, err)
			}
		})
	}
}

const fxAPI = `{"id":622288,"name_cn":"FX战士久留美","total_episodes":14,"eps":12,"infobox":[{"key":"话数","value":"12"}]}`

func TestFXRepairStored14AndResubscribe(t *testing.T) {
	for _, mode := range []string{"upgrade", "resubscribe", "manual", "parallel", "sent", "restored"} {
		t.Run(mode, func(t *testing.T) {
			a := legacyMikanApp(t, func(r *http.Request) string {
				if r.URL.Path != "/v0/subjects/622288" {
					t.Errorf("unexpected %s", r.URL.Path)
				}
				return fxAPI
			})
			aid, sid := fxSubscription(t, a, 622288, 14)
			status := "completed"
			if mode == "sent" {
				status = "sent"
			}
			fxRecord(t, a, aid, sid, 12, status)
			if mode == "resubscribe" || mode == "parallel" {
				if err := a.DeleteSubscription(sid); err != nil {
					t.Fatal(err)
				}
				add := func() int64 {
					id, err := a.DB.CreateSubscription(&model.Subscription{AnimeID: &aid, Enabled: true, SourceID: "mikan", Title: "FX战士久留美", Mode: "bangumi_subgroup"})
					if err != nil {
						t.Fatal(err)
					}
					return id
				}
				sid = add()
				if mode == "parallel" {
					add()
				}
			}
			if mode == "restored" {
				if err := a.ArchiveSubscription(sid); err != nil {
					t.Fatal(err)
				}
				if err := a.RestoreSubscription(sid); err != nil {
					t.Fatal(err)
				}
			}
			switch mode {
			case "manual":
				res, err := a.CheckSubscription(context.Background(), sid, "manual")
				if err != nil || !strings.Contains(res.Message, "已归档") {
					t.Fatal(res, err)
				}
			case "resubscribe":
				if err := a.DB.SetConfirmedTotal(aid, 0); err != nil {
					t.Fatal(err)
				}
				a.updateLifecycle()
			default:
				a.repairSeasonCounts()
			}
			sub, err := a.DB.GetSubscription(sid)
			if mode == "resubscribe" {
				rows, e := a.ListSubscriptions()
				if e != nil || len(rows) != 1 || rows[0].AvailableCount != 1 {
					t.Fatalf("completed history absent from list: %+v %v", rows, e)
				}
			}
			want := mode != "parallel" && mode != "sent" && mode != "restored"
			if err != nil || sub.TotalEpisodes != 12 || (sub.AnimeStatus == "archived") != want {
				t.Fatalf("wanted archived=%t: %+v %v", want, sub, err)
			}
		})
	}
}

func TestFXManualMetadataRefreshWithoutDownload(t *testing.T) {
	requests := 0
	a := legacyMikanApp(t, func(r *http.Request) string {
		requests++
		if r.URL.Path != "/v0/subjects/622288" {
			t.Errorf("refresh should not request feed %v", r.URL)
		}
		return fxAPI
	})
	aid, sid := fxSubscription(t, a, 622288, 0)
	if err := a.DB.CachePut("season_lookup_v3", fmt.Sprintf("%d:123:0", aid), "{}", 86400, ""); err != nil {
		t.Fatal(err)
	}
	a.refreshSubscriptionsMetadata()
	if requests != 0 {
		t.Fatal(requests)
	}
	sub, err := a.RefreshSubscriptionTotal(sid)
	if err != nil || sub.TotalEpisodes != 12 || !sub.Enabled || requests != 1 || sub.SeasonNote != "" {
		t.Fatal(sub, err, requests)
	}
}

func TestFXMikanCountDoesNotArchiveWithoutConfirmation(t *testing.T) {
	offline := true
	a := legacyMikanApp(t, func(r *http.Request) string {
		if r.URL.Path == "/Home/Bangumi/123" {
			return `<p class="bangumi-info">总集数：12</p><p class="bangumi-info"><a href="https://bgm.tv/subject/622288">Bangumi</a></p>`
		}
		if offline {
			return ""
		}
		return fxAPI
	})
	aid, sid := fxSubscription(t, a, 0, 0)
	fxRecord(t, a, aid, sid, 12, "completed")
	s, err := a.RefreshSubscriptionTotal(sid)
	if err != nil || s.TotalEpisodes != 12 || !s.Enabled || !s.FinalePending || !strings.Contains(s.SeasonNote, "蜜柑") {
		t.Fatal(s, err)
	}
	offline = false
	s, err = a.RefreshSubscriptionTotal(sid)
	if err != nil || s.Enabled || s.AnimeStatus != "archived" || s.SeasonNote != "" {
		t.Fatal(s, err)
	}
}
