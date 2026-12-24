package service

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func TestNotificationStylesCoverEvents(t *testing.T) {
	var picker linePicker
	for event := range eventMeta {
		for _, style := range []string{"cat", "gentle"} {
			previews, err := NotificationPreview(style, "", event)
			if err != nil || len(previews) != 3 {
				t.Fatalf("%s %s previews: %v", style, event, err)
			}
			seen := map[string]bool{}
			for _, m := range previews {
				if seen[m] || !strings.Contains(m, eventMeta[event][1]) || strings.Contains(m, "第  集") || strings.Contains(m, "${") {
					t.Fatalf("invalid preview: %q", m)
				}
				seen[m] = true
			}
			prev := ""
			for i := 0; i < 40; i++ {
				line := picker.pick(style, event)
				if prev == line {
					t.Fatalf("duplicate opening for %s %s: %q", style, event, line)
				}
				prev = line
			}
		}
	}
	if _, err := NotificationPreview("cat", "", "other"); err == nil {
		t.Fatal("accepted unknown event")
	}
	if _, err := NotificationPreview("unknown", "", "finished"); err == nil {
		t.Fatal("accepted unknown style")
	}
	brief, err := NotificationPreview("brief", "", "download_completed")
	if err != nil || len(brief) != 1 || !strings.HasPrefix(brief[0], "✅ 下载完成") || !strings.Contains(brief[0], "第 08 集") {
		t.Fatal(brief, err)
	}
	old, err := NotificationPreview("template", "正在看 ${title} ${episodeFormat}", "download_started")
	if err != nil || len(old) != 1 || old[0] != "正在看 星空便利店 08" {
		t.Fatal(old, err)
	}
}

func TestStyleDeliveryAcrossChannels(t *testing.T) {
	got := map[string]string{}
	a := automationApp(t, func(r *http.Request) string {
		var payload struct {
			Text    string `json:"text"`
			Message string `json:"message"`
			Raw     string `json:"raw"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		switch r.URL.Path {
		case "/custom":
			if payload.Raw != "原始详情" {
				t.Fatal(payload.Raw)
			}
			got[r.URL.Path] = payload.Message
		default:
			got[r.URL.Path] = payload.Text
		}
		return "{}"
	})
	var err error
	a.Cipher, err = util.LoadOrCreateCipher(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = a.DB.SaveNotificationPreferences("cat", "保留模板 ${title}"); err != nil {
		t.Fatal(err)
	}
	var first *model.Notification
	for _, path := range []string{"/one", "/two", "/own", "/custom"} {
		cfg := map[string]any{"url": "https://fixture.invalid" + path}
		if path == "/custom" {
			cfg["body"] = `{"message":"${message}","raw":"${text}"}`
		}
		raw, err := a.encryptNotificationConfig(cfg)
		if err != nil {
			t.Fatal(err)
		}
		n := &model.Notification{Enabled: true, Name: path, Channel: "webhook", ConfigJSON: raw}
		if path == "/own" {
			n.Template = "专属 ${title}"
		}
		n.ID, err = a.DB.CreateNotification(n)
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = n
		}
	}
	var prev string
	for i := 0; i < 4; i++ {
		a.Notify("download_completed", NotifyData{Title: "名字", Text: "原始详情"})
		text := got["/one"]
		if text == prev || text != got["/two"] || text != got["/custom"] || got["/own"] != "专属 名字" || !strings.Contains(text, "原始详情") {
			t.Fatal(got)
		}
		prev = text
	}
	if err = a.SendNotificationTest(first); err != nil {
		t.Fatal(err)
	}
	opening, _, _ := strings.Cut(got["/one"], "\n")
	if !strings.Contains(got["/one"], "示例番名") || !slices.Contains(notificationLines["cat"]["download_completed"], opening) {
		t.Fatal(got)
	}
}
