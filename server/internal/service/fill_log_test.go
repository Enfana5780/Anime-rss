package service

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func TestRecordFillLog(t *testing.T) {
	d, err := db.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	a := &App{DB: d, Log: util.DiscardLogger()}
	sub := &model.Subscription{ID: 5, Title: "Show"}
	a.recordFillLog(sub, "manual_fill", time.Now(), []model.DownloadRecord{{Status: "sent"}}, nil)
	logs, err := d.ListCheckLogs(&sub.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 {
		t.Fatalf("logs = %+v", logs)
	}
	got := logs[0]
	if got.Trigger != "manual_fill" || got.Status != "success" || got.Pushed != 1 || got.Failed != 0 {
		t.Fatalf("log = %+v", got)
	}
}
