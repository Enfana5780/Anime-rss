package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func TestUpdateSubscriptionKeepsScheduleWhenUnchanged(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	sub := &model.Subscription{
		Title: "Original", Mode: "custom_url", SourceID: "custom",
		Params:       map[string]any{"url": "https://example.invalid/feed"},
		Filters:      model.Filters{EpisodeOffsetAuto: "from_one", Language: "any", Resolutions: []string{"1080p"}},
		SaveTemplate: "${title}", BackfillPolicy: "none", Enabled: true,
	}
	id, err := d.CreateSubscription(sub)
	if err != nil {
		t.Fatal(err)
	}
	sch, err := d.GetSchedule(id)
	if err != nil {
		t.Fatal(err)
	}
	sch.TCST = "21:00"
	sch.WeekdayCST = 3
	sch.NextPollAt = "2026-12-10T21:00:00+08:00"
	if err := d.SaveSchedule(sch); err != nil {
		t.Fatal(err)
	}

	a := &App{DB: d, Log: util.DiscardLogger()}
	if _, err := a.UpdateSubscription(context.Background(), id, SubscriptionRequest{Title: "Renamed"}); err != nil {
		t.Fatal(err)
	}
	got, err := d.GetSchedule(id)
	if err != nil {
		t.Fatal(err)
	}
	if got.NextPollAt != sch.NextPollAt || got.TCST != "21:00" || got.TLocked {
		t.Fatalf("schedule changed on unrelated edit: %+v", got)
	}
	if _, err := a.UpdateSubscription(context.Background(), id, SubscriptionRequest{
		Params: map[string]any{"t_cst": "21:30"},
	}); err != nil {
		t.Fatal(err)
	}
	got, err = d.GetSchedule(id)
	if err != nil {
		t.Fatal(err)
	}
	if got.TCST != "21:30" || !got.TLocked {
		t.Fatalf("T was not updated/locked: %+v", got)
	}
	if got.NextPollAt == sch.NextPollAt {
		t.Fatal("next poll should be recomputed after T change")
	}
}
