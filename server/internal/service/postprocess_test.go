package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/downloader"
	"github.com/Enfana5780/anime-rss/internal/model"
)

func TestRenameCompleted(t *testing.T) {
	dir := t.TempDir()
	dbh, err := db.Open(filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer dbh.Close()
	_ = dbh.SetSetting("rename_mode", "pn")
	app := &App{DB: dbh}
	folder := filepath.Join(dir, "Show", "Season 01")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(folder, "Show - 01.mkv")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	anime := &model.Anime{Title: "Show", TitleCN: "Show"}
	ep := 1.0
	rec := &model.DownloadRecord{Episode: &ep}
	st := &downloader.TaskStatus{ContentPath: src}
	if err := app.renameCompleted(rec, st, nil, anime, nil); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(folder, "Show - S01E01.mkv")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("old file still exists")
	}
}
