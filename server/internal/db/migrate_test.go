package db

import (
	"path/filepath"
	"testing"
)

func TestMigrateV11UpdatesOldDailyDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("daily_check", "12:00"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("bangumi_user_agent", "AnimeRSS/0.4.6 (+https://github.com/Enfana5780/anime-rss)"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SQL.Exec(`DELETE FROM schema_migrations WHERE version IN (11,12,13,14,15,16,17,18,19)`); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	d, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if got := d.GetSetting("daily_check"); got != "21:00" {
		t.Fatalf("daily_check = %q, want 21:00", got)
	}
	if got := d.GetSetting("bangumi_user_agent"); got != "AnimeRSS/0.4.15 (+https://github.com/Enfana5780/anime-rss)" {
		t.Fatalf("user agent = %q", got)
	}
	var n int
	if err := d.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version IN (11,12,13,14,15,16,17,18,19)`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 9 {
		t.Fatalf("migration 11-19 count = %d", n)
	}
}
