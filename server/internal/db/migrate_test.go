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
	if _, err := d.SQL.Exec(`DELETE FROM schema_migrations WHERE version IN (11,12,13,14,15,16,17,18,19,20,21)`); err != nil {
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
	if got := d.GetSetting("bangumi_user_agent"); got != "AnimeRSS/0.4.18 (+https://github.com/Enfana5780/anime-rss)" {
		t.Fatalf("user agent = %q", got)
	}
	var n int
	if err := d.SQL.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version IN (11,12,13,14,15,16,17,18,19,20,21)`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 11 {
		t.Fatalf("migration 11-21 count = %d", n)
	}
}

func TestUpgradeV20WithOrWithoutBaseline(t *testing.T) {
	for _, oldTable := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "upgrade.db")
		d, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = d.SQL.Exec("DELETE FROM schema_migrations WHERE version=21"); err != nil {
			t.Fatal(err)
		}
		if !oldTable {
			if _, err = d.SQL.Exec("DROP TABLE subscription_baselines"); err != nil {
				t.Fatal(err)
			}
		}
		if err = d.SetSetting("bangumi_user_agent", "my-custom-agent"); err != nil {
			t.Fatal(err)
		}
		if err = d.Close(); err != nil {
			t.Fatal(err)
		}
		d, err = Open(path)
		if err != nil {
			t.Fatal(err)
		}
		var count int
		if err = d.SQL.QueryRow("SELECT count(*) FROM subscription_baselines").Scan(&count); err != nil {
			t.Fatal(err)
		}
		if d.GetSetting("bangumi_user_agent") != "my-custom-agent" {
			t.Fatal("lost custom agent")
		}
		if err = d.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNotificationStyleSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.SQL.Exec("DELETE FROM settings WHERE key='notify_style'"); err != nil {
		t.Fatal(err)
	}
	if err = d.SetSetting("notify_template", "旧模板"); err != nil {
		t.Fatal(err)
	}
	if err = d.Close(); err != nil {
		t.Fatal(err)
	}
	d, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if style, tpl := d.NotificationPreferences(); style != "template" || tpl != "旧模板" {
		t.Fatal(style, tpl)
	}
	if err = d.SaveNotificationPreferences("gentle", "旧模板"); err != nil {
		t.Fatal(err)
	}
	if err = d.Close(); err != nil {
		t.Fatal(err)
	}
	d, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if style, tpl := d.NotificationPreferences(); style != "gentle" || tpl != "旧模板" {
		t.Fatal(style, tpl)
	}
}
