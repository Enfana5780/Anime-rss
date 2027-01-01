package api

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Enfana5780/anime-rss/internal/service"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func TestApplicationWorkflow(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", dir)
	log := util.DiscardLogger()
	app, err := service.New(service.Config{DataDir: dir, CoverDir: filepath.Join(dir, "covers"), LogDir: dir, BinDir: dir}, log)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("ui"), 0600); err != nil {
		t.Fatal(err)
	}
	handler := New(app, log, dir, false).Handler()
	call := func(method, path, body string, code int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://nas.local"+path, strings.NewReader(body))
		r.Header.Set("X-Trim-Isadmin", "true")
		r.Header.Set("X-Requested-With", "XMLHttpRequest")
		r.Header.Set("Origin", "http://nas.local")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s returned %d: %s", method, path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	if !strings.Contains(call("GET", Prefix+"/metadata-sources", "", 200), `"api_v1":true`) {
		t.Fatal("missing public API default")
	}
	call("PUT", Prefix+"/metadata-sources", `{"bangumi":{"proxy_mode":"bad"}}`, 400)
	call("PUT", Prefix+"/metadata-sources", `{"bangumi":{"proxy_mode":"proxy"},"mikan":{"api_v1":false,"archive_fallback":false}}`, 200)
	meta := call("GET", Prefix+"/metadata-sources", "", 200)
	if !strings.Contains(meta, `"api_v1":false`) || !strings.Contains(meta, `"proxy_mode":"proxy"`) || !strings.Contains(meta, `"archive_fallback":false`) || app.DB.GetSetting("bangumi_proxy_mode") != "proxy" {
		t.Fatal(meta)
	}
	if probe := call("POST", Prefix+"/metadata-sources/bangumi/test", "{}", 200); !strings.Contains(probe, "代理不可用") {
		t.Fatal(probe)
	}
	call("PUT", Prefix+"/metadata-sources", `{"bangumi":{"proxy_mode":"auto"},"mikan":{"api_v1":true,"archive_fallback":true}}`, 200)
	if call("GET", UIPrefix+"subscriptions", "", 200) != "ui" {
		t.Fatal("missing SPA fallback")
	}
	for _, path := range []string{"/health", "/status", "/settings", "/subscriptions", "/downloads", "/notifications", "/notifications/logs", "/sources", "/templates", "/downloaders", "/paths/authorized"} {
		if !json.Valid([]byte(call("GET", Prefix+path, "", 200))) {
			t.Fatal(path)
		}
	}
	call("POST", Prefix+"/subscriptions/1/fill", `{"item_ids":[]}`, 400)
	call("POST", Prefix+"/subscriptions/1/fill", `{"mode":`, 400)
	call("PUT", Prefix+"/notifications/template", `{"template":"new-template"}`, 200)
	response := call("POST", Prefix+"/notifications", `{"name":"hook","channel":"webhook","enabled":true,"config":{"url":"https://fixture.invalid","headers":{"Authorization":"Bearer ABCDEFGHIJK"}}}`, 200)
	if strings.Contains(response, "ABCDEFGHIJK") {
		t.Fatal("leaked headers")
	}
	call("PUT", Prefix+"/notifications/1", response, 200)
	stored, err := app.DB.GetNotification(1)
	if err != nil || decryptNotificationConfig(&Server{App: app}, stored.ConfigJSON)["headers"].(map[string]any)["Authorization"] != "Bearer ABCDEFGHIJK" {
		t.Fatal("masked header changed")
	}
	call("PUT", Prefix+"/notifications/1", `{"channel":"webhook","config":{"headers":[]}}`, 400)
	call("PUT", Prefix+"/notifications/1", `{"channel":"webhook","config":{"headers":{}}}`, 200)
	if strings.Contains(call("GET", Prefix+"/notifications", "", 200), "Authorization") {
		t.Fatal("could not clear headers")
	}
	if !strings.Contains(call("GET", Prefix+"/notifications", "", 200), "new-template") {
		t.Fatal("missing template")
	}
	call("DELETE", Prefix+"/notifications/1", "", 200)
	preview := call("POST", Prefix+"/notifications/preview", `{"style":"cat","event":"finished"}`, 200)
	if !strings.Contains(preview, "番喵") || !strings.Contains(preview, "本季完结 · 星空便利店 第 12 集下载完成，已归档") {
		t.Fatal(preview)
	}
	if logs := call("GET", Prefix+"/notifications/logs", "", 200); strings.TrimSpace(logs) != "[]" {
		t.Fatal(logs)
	}
	call("PUT", Prefix+"/notifications/template", `{"style":"bad","template":"discard"}`, 400)
	if style, tpl := app.DB.NotificationPreferences(); style != "template" || tpl != "new-template" {
		t.Fatal(style, tpl)
	}
	call("PUT", Prefix+"/notifications/template", `{"style":"cat"}`, 200)
	if style, tpl := app.DB.NotificationPreferences(); style != "cat" || tpl != "new-template" {
		t.Fatal(style, tpl)
	}
}
