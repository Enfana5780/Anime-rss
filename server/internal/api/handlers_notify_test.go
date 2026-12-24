package api

import (
	"testing"

	"github.com/Enfana5780/anime-rss/internal/service"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func testNotifyServer(t *testing.T) *Server {
	t.Helper()
	cipher, err := util.LoadOrCreateCipher(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &Server{App: &service.App{Cipher: cipher}}
}

func TestNotificationUpdatePreservesMaskedSecrets(t *testing.T) {
	s := testNotifyServer(t)
	const token = "abk_1234567890abcdef"
	old, err := applyNotificationRequest(s, nil, notificationRequest{
		Name: "AstrBot", Channel: "astrbot", Enabled: true,
		Config: map[string]any{"url": "http://127.0.0.1:6185", "token": token, "umo": "webchat:FriendMessage:x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	old.ID = 1

	masked := maskNotificationConfig(s, old.ConfigJSON)
	if masked["token"] == token || masked["token"] != util.MaskSecret(token) {
		t.Fatalf("masked token = %v", masked["token"])
	}

	updated, err := applyNotificationRequest(s, old, notificationRequest{
		Name: "AstrBot", Channel: "astrbot", Enabled: true,
		Config: masked,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := decryptNotificationConfig(s, updated.ConfigJSON)
	if got["token"] != token {
		t.Fatalf("token after masked update = %v, want original", got["token"])
	}
	if got["umo"] != "webchat:FriendMessage:x" {
		t.Fatalf("umo = %v", got["umo"])
	}

	// Partial update without a config must keep the existing secret too.
	partial, err := applyNotificationRequest(s, old, notificationRequest{Name: "AstrBot", Channel: "astrbot", Enabled: false})
	if err != nil {
		t.Fatal(err)
	}
	if got := decryptNotificationConfig(s, partial.ConfigJSON); got["token"] != token {
		t.Fatalf("token after partial update = %v", got["token"])
	}

	// A genuinely new token must replace the old one.
	replaced, err := applyNotificationRequest(s, old, notificationRequest{
		Name: "AstrBot", Channel: "astrbot", Enabled: true,
		Config: map[string]any{"token": "abk_newtoken", "url": "http://127.0.0.1:6185", "umo": "webchat:FriendMessage:x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := decryptNotificationConfig(s, replaced.ConfigJSON); got["token"] != "abk_newtoken" {
		t.Fatalf("token after replacement = %v", got["token"])
	}
}

func TestNotificationUpdateMasksWebhookHeaders(t *testing.T) {
	s := testNotifyServer(t)
	old, err := applyNotificationRequest(s, nil, notificationRequest{
		Name: "Hook", Channel: "webhook", Enabled: true,
		Config: map[string]any{
			"url": "https://example.com/hook",
			"headers": map[string]any{
				"Authorization": "Bearer secret-token",
				"X-Plain":       "visible",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	old.ID = 1
	masked := maskNotificationConfig(s, old.ConfigJSON)
	headers, ok := masked["headers"].(map[string]any)
	if !ok {
		t.Fatalf("masked headers = %#v", masked["headers"])
	}
	if headers["Authorization"] == "Bearer secret-token" || headers["X-Plain"] != "visible" {
		t.Fatalf("masked headers = %#v", headers)
	}
	updated, err := applyNotificationRequest(s, old, notificationRequest{
		Name: "Hook", Channel: "webhook", Enabled: true, Config: masked,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := decryptNotificationConfig(s, updated.ConfigJSON)
	headers, ok = got["headers"].(map[string]any)
	if !ok {
		t.Fatalf("headers after update = %#v", got["headers"])
	}
	if headers["Authorization"] != "Bearer secret-token" || headers["X-Plain"] != "visible" {
		t.Fatalf("headers after update = %#v", headers)
	}
}
