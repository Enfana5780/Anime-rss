package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Enfana5780/anime-rss/internal/httpclient"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func testNotifyApp() *App {
	c := httpclient.New(util.DiscardLogger())
	c.SetInterval(0)
	return &App{Client: c, Log: util.DiscardLogger()}
}

func TestAstrBotSendOfficialPayload(t *testing.T) {
	var gotPath, gotKey string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("X-API-Key")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","message":"","data":{}}`))
	}))
	defer srv.Close()

	a := testNotifyApp()
	cfg := map[string]any{"url": srv.URL, "token": "abk_test", "umo": "aiocqhttp:FriendMessage:123"}
	if err := a.sendAstrBot(cfg, "subject", "通知内容", NotifyData{Event: "test"}); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/v1/im/messages" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotKey != "abk_test" {
		t.Fatalf("X-API-Key = %q", gotKey)
	}
	if len(gotBody) != 2 || gotBody["umo"] != "aiocqhttp:FriendMessage:123" || gotBody["message"] != "通知内容" {
		t.Fatalf("body = %#v", gotBody)
	}
}

func TestAstrBotSendFallsBackToSingular(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/api/v1/im/messages" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok","data":{}}`))
	}))
	defer srv.Close()

	a := testNotifyApp()
	if err := a.sendAstrBot(map[string]any{"url": srv.URL, "token": "abk_test", "umo": "webchat:FriendMessage:x"}, "", "hello", NotifyData{}); err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || paths[0] != "/api/v1/im/messages" || paths[1] != "/api/v1/im/message" {
		t.Fatalf("paths = %v", paths)
	}
}

func TestAstrBotSendRequiresUMO(t *testing.T) {
	a := testNotifyApp()
	err := a.sendAstrBot(map[string]any{"url": "http://127.0.0.1:6185", "token": "abk_test"}, "", "hello", NotifyData{})
	if err == nil || !strings.Contains(err.Error(), "UMO") {
		t.Fatalf("err = %v", err)
	}
}

func TestAstrBotUMOs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/sessions/active-umos" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("X-API-Key") != "abk_test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok","data":{"umos":["aiocqhttp:FriendMessage:123","webchat:FriendMessage:abc"],"umo_infos":[{"umo":"aiocqhttp:FriendMessage:123","display_name":"测试群","platform":"aiocqhttp","message_type":"GroupMessage","session_id":"123"}]}}`))
	}))
	defer srv.Close()

	a := testNotifyApp()
	umos, err := a.AstrBotUMOs(srv.URL, "abk_test", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(umos) != 2 {
		t.Fatalf("umos = %#v", umos)
	}
	if umos[0].DisplayName != "测试群" || umos[0].UMO != "aiocqhttp:FriendMessage:123" {
		t.Fatalf("first = %#v", umos[0])
	}
	if umos[1].UMO != "webchat:FriendMessage:abc" {
		t.Fatalf("second = %#v", umos[1])
	}
}

func TestAstrBotEndpointNormalization(t *testing.T) {
	cases := []struct {
		raw, path, want string
	}{
		{"", "/api/v1/im/messages", "http://127.0.0.1:6185/api/v1/im/messages"},
		{"http://nas:6185", "/api/v1/im/messages", "http://nas:6185/api/v1/im/messages"},
		{"http://nas:6185/", "/api/v1/im/messages", "http://nas:6185/api/v1/im/messages"},
		{"http://nas:6185/api/v1", "/api/v1/im/messages", "http://nas:6185/api/v1/im/messages"},
		{"http://nas:6185/api/v1/im/messages", "/api/v1/im/messages", "http://nas:6185/api/v1/im/messages"},
		{"http://nas:6185/api/v1/im/message", "/api/v1/sessions/active-umos", "http://nas:6185/api/v1/sessions/active-umos"},
		{"nas:6185", "/api/v1/im/messages", "http://nas:6185/api/v1/im/messages"},
		{"http://nas:6185/api/v1/im", "/api/v1/im/messages", "http://nas:6185/api/v1/im/messages"},
		{"http://nas:6185/api/v1/sessions/active-umos", "/api/v1/im/messages", "http://nas:6185/api/v1/im/messages"},
	}
	for _, c := range cases {
		if got := astrbotEndpoint(c.raw, c.path); got != c.want {
			t.Fatalf("astrbotEndpoint(%q, %q) = %q, want %q", c.raw, c.path, got, c.want)
		}
	}
}

func TestAstrBotCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/im/bots" || r.Header.Get("X-API-Key") != "abk_test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok","data":{"bot_ids":["aiocqhttp","telegram"]}}`))
	}))
	defer srv.Close()
	a := testNotifyApp()
	bots, err := a.AstrBotCheck(srv.URL, "abk_test", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(bots) != 2 || bots[0] != "aiocqhttp" || bots[1] != "telegram" {
		t.Fatalf("bots = %v", bots)
	}
}

func TestAstrBotCheckRejectsMaskedKey(t *testing.T) {
	a := testNotifyApp()
	if _, err := a.AstrBotCheck("http://127.0.0.1:6185", "abk_****ef", false); err == nil || !strings.Contains(err.Error(), "掩码") {
		t.Fatalf("err = %v", err)
	}
}
