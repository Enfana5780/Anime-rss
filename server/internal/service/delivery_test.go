package service

import (
	"context"
	"encoding/json"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/torrent"
	"github.com/Enfana5780/anime-rss/internal/util"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNotificationTestLogAndSecretRedaction(t *testing.T) {
	a := automationApp(t, func(r *http.Request) string {
		if r.URL.Host == "offline.invalid" {
			return ""
		}
		return `{"code":200}`
	})
	var err error
	a.Cipher, err = util.LoadOrCreateCipher(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i, server := range []string{"https://offline.invalid/hidden-key", "https://ok.invalid"} {
		raw, err := a.encryptNotificationConfig(map[string]any{"server": server, "device_key": "test-key"})
		if err != nil {
			t.Fatal(err)
		}
		n := &model.Notification{Name: "Bark", Channel: "bark", ConfigJSON: raw}
		n.ID, err = a.DB.CreateNotification(n)
		if err != nil {
			t.Fatal(err)
		}
		err = a.SendNotificationTest(n)
		if (err == nil) != (i == 1) {
			t.Fatalf("wrong result: %v", err)
		}
		logs, err := a.DB.ListNotificationLogs(10)
		if err != nil || len(logs) != i+1 || logs[0].NotificationID != n.ID || logs[0].Event != "test" || logs[0].Success != (i == 1) || strings.Contains(logs[0].Error, "hidden-key") {
			t.Fatalf("logs=%v err=%v", logs, err)
		}
	}
}
func TestDeliveryRefusalAndEscaping(t *testing.T) {
	data := NotifyData{Title: "一部 \"作品\" ${text}", Text: "换行\n下一行"}
	a := automationApp(t, func(r *http.Request) string {
		if r.URL.Host == "hook.invalid" {
			var obj map[string]string
			body, _ := io.ReadAll(r.Body)
			if json.Unmarshal(body, &obj) != nil || obj["title"] != data.Title || obj["body"] != data.Text {
				t.Fatalf("bad JSON: %s", body)
			}
			return "{}"
		}
		return `{"code":400,"ok":false}`
	})
	if a.sendTelegram(map[string]any{"bot_token": "abc", "chat_id": "123"}, "hi") == nil {
		t.Fatal("Telegram accepted error")
	}
	if a.sendBark(map[string]any{"device_key": "key"}, "hi", "hi") == nil {
		t.Fatal("Bark accepted error")
	}
	if a.sendServerChan("serverchan", map[string]any{"sendkey": "test"}, "hi", "hi") == nil {
		t.Fatal("ServerChan accepted error")
	}
	if err := a.sendWebhook(map[string]any{"url": "https://hook.invalid", "body": `{"title":"${title}","body":"${text}"}`}, "", "", data); err != nil {
		t.Fatal(err)
	}
}
func TestCollectionSelection(t *testing.T) {
	info := &torrent.Info{Files: []torrent.File{{Length: 4}, {Length: 10}, {Length: 7}}}
	for _, indices := range [][]int{nil, {}, {-1}, {3}, {0, 0}} {
		if _, _, err := collectionSelection(info, indices); err == nil {
			t.Fatalf("accepted %v", indices)
		}
	}
	excluded, size, err := collectionSelection(info, []int{0, 2})
	if err != nil || size != 11 || len(excluded) != 1 || excluded[0] != 1 {
		t.Fatal(excluded, size, err)
	}
}
func TestSettingsAndMountIsolation(t *testing.T) {
	a := automationApp(t, nil)
	settings := a.DB.Settings()
	for k, v := range map[string]string{"notify_template": "custom", "proxy_enabled": "true", "proxy_port": "9001"} {
		if err := a.DB.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
		if err := a.DB.SaveSettings(settings); err != nil || a.DB.GetSetting(k) != v {
			t.Fatal("overwritten", k, err)
		}
	}
	if mapMount("/media/x", "/media", "/downloads") != "/downloads/x" || mapMount("/media2/x", "/media", "/downloads") != "/media2/x" {
		t.Fatal("incorrect mount substitution")
	}
	root := settings.SaveRoot
	p := filepath.Join(root, ".animerss_write_test")
	if err := os.WriteFile(p, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	paths := Paths{DB: a.DB}
	if err := paths.ValidateSaveRoot(root); err != nil {
		t.Fatal(err)
	}
	if value, _ := os.ReadFile(p); string(value) != "keep" {
		t.Fatal("write probe touched existing file")
	}
	if withinDownload(root, root) || withinDownload(filepath.Dir(root), root) || !withinDownload(p, root) {
		t.Fatal("rename scope")
	}
}
func TestBackupDownloaderMapping(t *testing.T) {
	a := automationApp(t, nil)
	if _, err := a.DB.CreateDownloader(&model.Downloader{Kind: "aria2", URL: "http://old.invalid", Name: "old", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	data := []byte(`{"format":"anime-rss-backup","version":1,"downloaders":[{"id":1,"name":"new","kind":"aria2","url":"http://new.invalid","enabled":true}],"subscriptions":[{"title":"Show","mode":"custom_url","source_id":"custom","params":{"url":"https://demo.invalid/rss"},"enabled":true,"downloader_id":1}]}`)
	if err := a.ImportBackup(data); err != nil {
		t.Fatal(err)
	}
	subs, err := a.DB.ListSubscriptions()
	if err != nil || len(subs) != 1 || subs[0].DownloaderID == nil || *subs[0].DownloaderID != 2 {
		t.Fatal("wrong restored downloader", subs, err)
	}
	zero := int64(0)
	updated, err := a.UpdateSubscription(context.Background(), subs[0].ID, SubscriptionRequest{DownloaderID: &zero})
	if err != nil || updated.DownloaderID != nil {
		t.Fatal("cannot reset default downloader", err)
	}
}

func TestManualArchiveIsolation(t *testing.T) {
	a := automationApp(t, nil)
	custom := addFeed(t, a, "none", false)
	if err := a.ArchiveSubscription(custom); err != nil {
		t.Fatal(err)
	}
	sub, err := a.DB.GetSubscription(custom)
	if err != nil || sub.Enabled || sub.AnimeStatus != "archived" {
		t.Fatal("custom RSS archive missing", err)
	}
	if err := a.RestoreSubscription(custom); err != nil {
		t.Fatal(err)
	}
	anID, err := a.DB.CreateAnime(&model.Anime{Title: "Dual", Status: "airing"})
	if err != nil {
		t.Fatal(err)
	}
	create := func() int64 {
		id, err := a.DB.CreateSubscription(&model.Subscription{Title: "Dual", AnimeID: &anID, Mode: "keyword", SourceID: "mikan", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first, second := create(), create()
	if err := a.ArchiveSubscription(first); err != nil {
		t.Fatal(err)
	}
	other, err := a.DB.GetSubscription(second)
	if err != nil || !other.Enabled || other.AnimeStatus != "airing" {
		t.Fatal("other subscription affected", err)
	}
	if err := a.ArchiveSubscription(second); err != nil {
		t.Fatal(err)
	}
	if err := a.RestoreSubscription(first); err != nil {
		t.Fatal(err)
	}
	other, err = a.DB.GetSubscription(second)
	if err != nil || other.Enabled || other.AnimeStatus != "archived" {
		t.Fatal("other archive lost", err)
	}
}
