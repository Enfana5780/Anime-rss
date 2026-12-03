package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func TestStorageClearCoversAndLogs(t *testing.T) {
	root := t.TempDir()
	coverDir := filepath.Join(root, "covers")
	logDir := filepath.Join(root, "logs")
	if err := os.MkdirAll(coverDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		t.Fatal(err)
	}
	d, err := db.Open(filepath.Join(root, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	animeID, err := d.CreateAnime(&model.Anime{Title: "Show", CoverFile: "1.jpg", Status: "airing", Kind: "tv"})
	if err != nil {
		t.Fatal(err)
	}
	if animeID == 0 {
		t.Fatal("anime id missing")
	}
	if err := os.WriteFile(filepath.Join(coverDir, "1.jpg"), []byte("cover"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logDir, "mihomo.log"), []byte("mihomo"), 0o600); err != nil {
		t.Fatal(err)
	}
	logger, err := util.NewLogger(logDir, "info")
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()
	d.AddCheckLog(&model.CheckLog{SubscriptionID: 1, Title: "Show", Status: "success", Success: true})
	a := &App{DB: d, Cfg: Config{CoverDir: coverDir, LogDir: logDir}, Log: logger}
	stats := a.StorageStats()
	if stats.CoversFiles != 1 || stats.LogsFiles < 2 || stats.CheckLogs != 1 {
		t.Fatalf("stats = %+v", stats)
	}
	if _, err := a.ClearCovers(); err != nil {
		t.Fatal(err)
	}
	anime, err := d.GetAnime(animeID)
	if err != nil {
		t.Fatal(err)
	}
	if anime.CoverFile != "" {
		t.Fatalf("cover file still referenced: %q", anime.CoverFile)
	}
	if _, err := os.Stat(filepath.Join(coverDir, "1.jpg")); !os.IsNotExist(err) {
		t.Fatal("cover file was not removed")
	}
	if _, err := a.ClearLogs(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(logDir, "mihomo.log")); !os.IsNotExist(err) {
		t.Fatal("mihomo log was not removed")
	}
	if got := d.CountCheckLogs(); got != 0 {
		t.Fatalf("check logs = %d, want 0", got)
	}
}
