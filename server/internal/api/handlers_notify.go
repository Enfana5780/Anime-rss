package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

var notificationSecretKeys = []string{"bot_token", "password", "sendkey", "device_key", "token", "secret"}

type notificationRequest struct {
	Name     string         `json:"name"`
	Channel  string         `json:"channel"`
	Config   map[string]any `json:"config"`
	Events   []string       `json:"events"`
	Enabled  bool           `json:"enabled"`
	Sort     int            `json:"sort"`
	Retry    int            `json:"retry"`
	Template string         `json:"template"`
}

func decryptNotificationConfig(s *Server, raw string) map[string]any {
	out := map[string]any{}
	if raw == "" {
		return out
	}
	plain, err := s.App.Cipher.Decrypt(raw)
	if err != nil {
		plain = raw
	}
	_ = json.Unmarshal([]byte(plain), &out)
	return out
}

func maskNotificationConfig(s *Server, raw string) map[string]any {
	cfg := decryptNotificationConfig(s, raw)
	for _, k := range notificationSecretKeys {
		if v, ok := cfg[k]; ok {
			if str, ok := v.(string); ok && str != "" {
				cfg[k] = util.MaskSecret(str)
			}
		}
	}
	return cfg
}

func applyNotificationRequest(s *Server, old *model.Notification, req notificationRequest) (*model.Notification, error) {
	if strings.TrimSpace(req.Name) == "" {
		req.Name = req.Channel
	}
	switch req.Channel {
	case "telegram", "email", "serverchan", "serverchan3", "bark", "webhook", "astrbot":
	default:
		return nil, fmt.Errorf("不支持的通知渠道：%s", req.Channel)
	}
	cfg := req.Config
	if cfg == nil {
		cfg = map[string]any{}
	}
	if old != nil {
		prev := decryptNotificationConfig(s, old.ConfigJSON)
		for _, k := range notificationSecretKeys {
			if v, ok := cfg[k].(string); ok && (v == "" || strings.HasPrefix(v, "**")) {
				if pv, ok := prev[k]; ok {
					cfg[k] = pv
				}
			}
		}
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	enc, err := s.App.Cipher.Encrypt(string(b))
	if err != nil {
		return nil, err
	}
	n := &model.Notification{
		Name: req.Name, Channel: req.Channel, ConfigJSON: enc, Config: cfg,
		Events: req.Events, Enabled: req.Enabled, Sort: req.Sort, Retry: req.Retry, Template: req.Template,
	}
	if old != nil {
		n.ID = old.ID
	}
	return n, nil
}

func (s *Server) createNotification(w http.ResponseWriter, r *http.Request) {
	var req notificationRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	n, err := applyNotificationRequest(s, nil, req)
	if err != nil {
		writeError(w, 400, "invalid", err.Error(), nil)
		return
	}
	id, err := s.App.DB.CreateNotification(n)
	if err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	n.ID = id
	n.Config = maskNotificationConfig(s, n.ConfigJSON)
	writeJSON(w, 200, n)
}

func (s *Server) updateNotification(w http.ResponseWriter, r *http.Request) {
	old, err := s.App.DB.GetNotification(pathID(r))
	if err != nil {
		writeError(w, 404, "not_found", "通知渠道不存在", nil)
		return
	}
	var req notificationRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	n, err := applyNotificationRequest(s, old, req)
	if err != nil {
		writeError(w, 400, "invalid", err.Error(), nil)
		return
	}
	if err := s.App.DB.UpdateNotification(n); err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	n.Config = maskNotificationConfig(s, n.ConfigJSON)
	writeJSON(w, 200, n)
}

func (s *Server) deleteNotification(w http.ResponseWriter, r *http.Request) {
	if err := s.App.DB.DeleteNotification(pathID(r)); err != nil {
		writeError(w, 500, "delete_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) testNotification(w http.ResponseWriter, r *http.Request) {
	n, err := s.App.DB.GetNotification(pathID(r))
	if err != nil {
		writeError(w, 404, "not_found", "通知渠道不存在", nil)
		return
	}
	if err := s.App.SendNotificationTest(n); err != nil {
		writeJSON(w, 502, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "message": "测试消息已发送"})
}

func (s *Server) notificationLogs(w http.ResponseWriter, r *http.Request) {
	logs, err := s.App.DB.ListNotificationLogs(200)
	if err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	writeJSON(w, 200, logs)
}

func notificationCfgString(cfg map[string]any, key string) string {
	if v, ok := cfg[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func (s *Server) astrbotUmos(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID    int64  `json:"id"`
		URL   string `json:"url"`
		Token string `json:"token"`
		Proxy bool   `json:"proxy"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	if req.ID > 0 {
		if n, err := s.App.DB.GetNotification(req.ID); err == nil {
			stored := decryptNotificationConfig(s, n.ConfigJSON)
			if strings.TrimSpace(req.URL) == "" {
				req.URL = notificationCfgString(stored, "url")
			}
			if strings.TrimSpace(req.Token) == "" || strings.HasPrefix(strings.TrimSpace(req.Token), "**") {
				req.Token = notificationCfgString(stored, "token")
			}
		}
	}
	umos, err := s.App.AstrBotUMOs(req.URL, req.Token, req.Proxy)
	if err != nil {
		writeError(w, 502, "astrbot_umos_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "umos": umos})
}

func (s *Server) notificationTemplate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Template string `json:"template"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	if err := s.App.DB.SetSetting("notify_template", req.Template); err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
