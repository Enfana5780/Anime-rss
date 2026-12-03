package db

import (
	"path/filepath"
	"testing"

	"github.com/Enfana5780/anime-rss/internal/model"
)

func TestCheckLogsLifecycle(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	entry := &model.CheckLog{
		SubscriptionID: 7, Title: "Test Show", Trigger: "manual",
		Status: "success", Success: true, Fetched: 3, Pushed: 1,
		DurationMS: 120, CreatedAt: "2026-12-03T21:00:00+08:00",
	}
	d.AddCheckLog(entry)
	if entry.ID == 0 {
		t.Fatal("check log id not assigned")
	}
	logs, err := d.ListCheckLogs(nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 1 || logs[0].Title != entry.Title || !logs[0].Success {
		t.Fatalf("logs = %+v", logs)
	}
	if got := d.CountCheckLogs(); got != 1 {
		t.Fatalf("count = %d", got)
	}
	if err := d.ClearCheckLogs(); err != nil {
		t.Fatal(err)
	}
	if got := d.CountCheckLogs(); got != 0 {
		t.Fatalf("count after clear = %d", got)
	}
}
