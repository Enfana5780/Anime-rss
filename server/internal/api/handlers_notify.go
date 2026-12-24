package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/service"
	"github.com/Enfana5780/anime-rss/internal/util"
)

var notificationSecretKeys = []string{"bot_token", "password", "sendkey", "device_key", "token", "secret", "endpoint"}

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
	maskWebhookHeaders(cfg)
	return cfg
}

func headerMap(v any) (map[string]any, bool) {
	switch h := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(h))
		for k, x := range h {
			out[k] = x
		}
		return out, true
	case map[string]string:
		out := make(map[string]any, len(h))
		for k, x := range h {
			out[k] = x
		}
		return out, true
	case string:
		var out map[string]any
		if json.Unmarshal([]byte(h), &out) == nil {
			return out, true
		}
	}
	return nil, false
}

func sensitiveHeaderKey(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	for _, part := range []string{"authorization", "token", "secret", "password", "cookie", "api-key", "apikey"} {
		if strings.Contains(k, part) {
			return true
		}
	}
	return false
}

func maskWebhookHeaders(cfg map[string]any) {
	headers, ok := headerMap(cfg["headers"])
	if !ok {
		return
	}
	for k, v := range headers {
		if str, ok := v.(string); ok && str != "" && sensitiveHeaderKey(k) {
			headers[k] = util.MaskSecret(str)
		}
	}
	cfg["headers"] = headers
}

func restoreWebhookHeaders(cfg, prev map[string]any) {
	headers, ok := headerMap(cfg["headers"])
	if !ok {
		return
	}
	oldHeaders, ok := headerMap(prev["headers"])
	if !ok {
		return
	}
	for k, v := range headers {
		str, ok := v.(string)
		if !ok {
			continue
		}
		old, ok := oldHeaders[k].(string)
		if !ok {
			continue
		}
		if str == util.MaskSecret(old) {
			headers[k] = old
		}
	}
	cfg["headers"] = headers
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
	if req.Retry < 0 || req.Retry > 10 {
		return nil, fmt.Errorf("重试次数不能超过 10")
	}
	if req.Channel == "webhook" {
		delete(cfg, "headersText")
		if raw, exists := cfg["headers"]; exists {
			headers, ok := headerMap(raw)
			if !ok || headers == nil {
				return nil, fmt.Errorf("请求头必须是 JSON 对象")
			}
			for k, v := range headers {
				val, ok := v.(string)
				if !ok || strings.TrimSpace(k) == "" || strings.ContainsAny(k+val, "\r\n") {
					return nil, fmt.Errorf("请求头名称和内容必须是单行字符串")
				}
			}
			cfg["headers"] = headers
		}
	}
	if old != nil && old.Channel == req.Channel {
		prev := decryptNotificationConfig(s, old.ConfigJSON)
		// PUT semantics from the UI send the full form, but external clients
		// may send only changed fields. Start from the old config so omitted
		// keys are preserved.
		merged := make(map[string]any, len(prev)+len(cfg))
		for k, v := range prev {
			merged[k] = v
		}
		for k, v := range cfg {
			merged[k] = v
		}
		cfg = merged
		for _, k := range notificationSecretKeys {
			if v, ok := cfg[k].(string); ok {
				if pv, ok := prev[k].(string); ok {
					// MaskSecret keeps a prefix/suffix for long secrets, so a
					// simple HasPrefix("**") check misses values like
					// abk_****ef. Compare against the exact masked value.
					if (v == "" && k != "endpoint") || v == util.MaskSecret(pv) {
						cfg[k] = pv
					}
				}
			}
		}
		restoreWebhookHeaders(cfg, prev)
		if req.Channel == "astrbot" && notificationCfgString(cfg, "url") != notificationCfgString(prev, "url") && notificationCfgString(cfg, "token") == notificationCfgString(prev, "token") && notificationCfgString(prev, "token") != "" {
			return nil, fmt.Errorf("更换 AstrBot 地址时请重新填写 API Key")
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

func (s *Server) resolveAstrBotCredentials(id int64, rawURL, token string) (string, string) {
	if id <= 0 {
		return rawURL, token
	}
	n, err := s.App.DB.GetNotification(id)
	if err != nil {
		return rawURL, token
	}
	stored := decryptNotificationConfig(s, n.ConfigJSON)
	if strings.TrimSpace(rawURL) == "" {
		rawURL = notificationCfgString(stored, "url")
	}
	saved := notificationCfgString(stored, "token")
	if strings.TrimSpace(token) == "" || token == util.MaskSecret(saved) {
		if n.Channel != "astrbot" || strings.TrimRight(strings.TrimSpace(rawURL), "/") != strings.TrimRight(notificationCfgString(stored, "url"), "/") {
			return rawURL, ""
		}
		token = saved
	}
	return rawURL, token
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
	req.URL, req.Token = s.resolveAstrBotCredentials(req.ID, req.URL, req.Token)
	umos, err := s.App.AstrBotUMOs(req.URL, req.Token, req.Proxy)
	if err != nil {
		writeError(w, 502, "astrbot_umos_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "umos": umos})
}

func (s *Server) astrbotCheck(w http.ResponseWriter, r *http.Request) {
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
	req.URL, req.Token = s.resolveAstrBotCredentials(req.ID, req.URL, req.Token)
	bots, err := s.App.AstrBotCheck(req.URL, req.Token, req.Proxy)
	if err != nil {
		writeError(w, 502, "astrbot_check_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "bot_ids": bots})
}

func (s *Server) notificationTemplate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Template *string `json:"template"`
		Style    *string `json:"style"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	if req.Style == nil && req.Template == nil {
		writeError(w, 400, "invalid", "请指定风格或模板", nil)
		return
	}
	if req.Style != nil && !service.ValidNotificationStyle(*req.Style) {
		writeError(w, 400, "invalid", "未知通知风格", nil)
		return
	}
	var err error
	switch {
	case req.Style == nil:
		err = s.App.DB.SetSetting("notify_template", *req.Template)
	case req.Template == nil:
		err = s.App.DB.SetSetting("notify_style", *req.Style)
	default:
		err = s.App.DB.SaveNotificationPreferences(*req.Style, *req.Template)
	}
	if err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) notificationPreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Style    string `json:"style"`
		Template string `json:"template"`
		Event    string `json:"event"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", nil)
		return
	}
	messages, err := service.NotificationPreview(req.Style, req.Template, req.Event)
	if err != nil {
		writeError(w, 400, "invalid", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"messages": messages})
}
