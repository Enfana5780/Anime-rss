package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/httpclient"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func TestCheckSubscriptionLearnsScheduleFromHistory(t *testing.T) {
	const feed = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>test</title>
<item><title>Show - 01 [1080p]</title><guid>ep1</guid><pubDate>Wed, 04 Nov 2026 21:03:00 +0800</pubDate><enclosure url="https://example.invalid/1.torrent" length="1024" type="application/x-bittorrent"/></item>
<item><title>Show - 02 [1080p]</title><guid>ep2</guid><pubDate>Wed, 11 Nov 2026 21:01:00 +0800</pubDate><enclosure url="https://example.invalid/2.torrent" length="1024" type="application/x-bittorrent"/></item>
<item><title>Show - 03 [1080p]</title><guid>ep3</guid><pubDate>Wed, 18 Nov 2026 21:05:00 +0800</pubDate><enclosure url="https://example.invalid/3.torrent" length="1024" type="application/x-bittorrent"/></item>
</channel></rss>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(feed))
	}))
	defer srv.Close()

	root := t.TempDir()
	d, err := db.Open(filepath.Join(root, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	sub := &model.Subscription{
		Title: "Show", Mode: "custom_url", SourceID: "custom",
		Params: map[string]any{"url": srv.URL, "t_cst": "22:00"},
		Filters: model.Filters{
			EpisodeOffsetAuto: "from_one", Language: "any", Resolutions: []string{"1080p"},
		},
		SaveTemplate: "${title}", BackfillPolicy: "none", Enabled: true,
	}
	subID, err := d.CreateSubscription(sub)
	if err != nil {
		t.Fatal(err)
	}

	a := &App{
		DB: d, Client: httpclient.New(util.DiscardLogger()), Log: util.DiscardLogger(),
		checking: map[int64]bool{},
	}
	if _, err := a.CheckSubscription(context.Background(), subID, "test"); err != nil {
		t.Fatal(err)
	}
	sch, err := d.GetSchedule(subID)
	if err != nil {
		t.Fatal(err)
	}
	if sch.TCST != "21:01" {
		t.Fatalf("T = %q, want 21:01", sch.TCST)
	}
	if sch.WeekdayCST != 3 {
		t.Fatalf("weekday = %d, want 3 (Wednesday from RSS)", sch.WeekdayCST)
	}
	if len(sch.LearnedSamples) < 3 {
		t.Fatalf("learned samples = %d, want >= 3", len(sch.LearnedSamples))
	}
	logs, err := d.ListCheckLogs(&subID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 || logs[0].Status != "success" || logs[0].Fetched != 3 {
		t.Fatalf("check logs = %+v", logs)
	}
}

func TestCheckSubscriptionMarksExistingLatestEpisodeAsFound(t *testing.T) {
	now := time.Now().In(util.CST)
	tTime := now.Add(-10 * time.Minute)
	const hash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	feed := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>test</title>
<item><title>Show - 09 [1080p]</title><guid>` + hash + `</guid><pubDate>` + now.Format(time.RFC1123Z) + `</pubDate><enclosure url="https://example.invalid/9.torrent" length="1024" type="application/x-bittorrent"/></item>
</channel></rss>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(feed))
	}))
	defer srv.Close()

	root := t.TempDir()
	d, err := db.Open(filepath.Join(root, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.SetSetting("save_root", root); err != nil {
		t.Fatal(err)
	}
	sub := &model.Subscription{
		Title: "Show", Mode: "custom_url", SourceID: "custom",
		Params:       map[string]any{"url": srv.URL},
		Filters:      model.Filters{EpisodeOffsetAuto: "from_one", Language: "any", Resolutions: []string{"1080p"}},
		SaveTemplate: "${title}", BackfillPolicy: "none", Enabled: true,
	}
	subID, err := d.CreateSubscription(sub)
	if err != nil {
		t.Fatal(err)
	}
	ep := 9.0
	subIDCopy := subID
	if _, err := d.CreateDownloadRecord(&model.DownloadRecord{
		SubscriptionID: &subIDCopy, SourceID: "custom", InfoHash: hash, Episode: &ep, Status: "sent",
	}); err != nil {
		t.Fatal(err)
	}
	sch := &model.Schedule{
		SubscriptionID: subID, WeekdayCST: int(tTime.Weekday()), TCST: tTime.Format("15:04"),
		State: "MISSED", WeekKey: util.CSTDate(tTime), MissedWeeks: 1, NextPollAt: util.FormatTime(now),
	}
	if err := d.SaveSchedule(sch); err != nil {
		t.Fatal(err)
	}

	a := &App{
		DB: d, Client: httpclient.New(util.DiscardLogger()), Log: util.DiscardLogger(),
		checking: map[int64]bool{},
	}
	if _, err := a.CheckSubscription(context.Background(), subID, "test"); err != nil {
		t.Fatal(err)
	}
	got, err := d.GetSchedule(subID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.FoundThisWeek {
		t.Fatalf("found_this_week = false, state=%s missed=%d", got.State, got.MissedWeeks)
	}
	if got.MissedWeeks != 0 {
		t.Fatalf("missed weeks = %d, want 0", got.MissedWeeks)
	}
	if got.State != "DAILY" {
		t.Fatalf("state = %s, want DAILY", got.State)
	}
}

func TestGlobalPushedRecordDoesNotBlockNewSubscription(t *testing.T) {
	const hash = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	feed := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>test</title>
<item><title>Show - 09 [1080p]</title><guid>` + hash + `</guid><pubDate>` + time.Now().In(util.CST).Format(time.RFC1123Z) + `</pubDate><enclosure url="https://example.invalid/9.torrent" length="1024" type="application/x-bittorrent"/></item>
</channel></rss>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(feed))
	}))
	defer srv.Close()

	root := t.TempDir()
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", root)
	d, err := db.Open(filepath.Join(root, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.SetSetting("save_root", root); err != nil {
		t.Fatal(err)
	}
	oldSub := &model.Subscription{
		Title: "Old Show", Mode: "custom_url", SourceID: "custom",
		Params: map[string]any{"url": srv.URL}, SaveTemplate: "${title}", Enabled: true,
	}
	oldID, err := d.CreateSubscription(oldSub)
	if err != nil {
		t.Fatal(err)
	}
	ep := 9.0
	if _, err := d.CreateDownloadRecord(&model.DownloadRecord{
		SubscriptionID: &oldID, SourceID: "custom", InfoHash: hash, Episode: &ep, Status: "sent",
	}); err != nil {
		t.Fatal(err)
	}
	sub := &model.Subscription{
		Title: "Show", Mode: "custom_url", SourceID: "custom",
		Params:       map[string]any{"url": srv.URL},
		Filters:      model.Filters{Language: "any", Resolutions: []string{"1080p"}},
		SaveTemplate: "${title}", BackfillPolicy: "latest", Enabled: true,
	}
	subID, err := d.CreateSubscription(sub)
	if err != nil {
		t.Fatal(err)
	}

	a := &App{
		DB: d, Client: httpclient.New(util.DiscardLogger()), Log: util.DiscardLogger(),
		checking: map[int64]bool{},
	}
	result, err := a.CheckSubscription(context.Background(), subID, "test")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Records) != 1 {
		t.Fatalf("records = %+v, want one attempted push", result.Records)
	}
	rec := result.Records[0]
	if rec.Status == "duplicate" && rec.Reason == "该 infohash 已推送" {
		t.Fatalf("new subscription was blocked by the old global record: %+v", rec)
	}
	if rec.Reason != "未配置下载器" {
		t.Fatalf("reason = %q, want 未配置下载器 (attempted push)", rec.Reason)
	}
}
