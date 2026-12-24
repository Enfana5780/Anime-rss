package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/httpclient"
	"github.com/Enfana5780/anime-rss/internal/util"
	"gopkg.in/yaml.v3"
)

func (s *Server) proxySubscription(w http.ResponseWriter, r *http.Request) {
	raw := s.App.Proxy.SubscriptionURL()
	writeJSON(w, 200, map[string]any{
		"configured": raw != "",
		"url_masked": util.MaskSecret(raw),
	})
}

func (s *Server) updateProxySubscription(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	if !strings.HasPrefix(strings.TrimSpace(req.URL), "https://") {
		writeError(w, 400, "invalid_url", "订阅链接必须以 https:// 开头", nil)
		return
	}
	if err := s.validateProxySubscription(r.Context(), req.URL); err != nil {
		writeError(w, 400, "invalid_subscription", err.Error(), nil)
		return
	}
	if err := s.App.Proxy.SetSubscriptionURL(req.URL); err != nil {
		writeError(w, 400, "save_failed", err.Error(), nil)
		return
	}
	status := s.App.Proxy.Status(r.Context())
	if status.Running {
		if err := s.App.Proxy.Restart(r.Context()); err != nil {
			writeJSON(w, 200, map[string]any{"ok": true, "warning": "订阅已保存，但代理重启失败：" + err.Error()})
			return
		}
		s.App.SyncProxyClient()
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) validateProxySubscription(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return fmt.Errorf("订阅链接无效")
	}
	s.App.Client.ResetBackoff("proxy")
	resp, err := s.App.Client.Do(ctx, raw, httpclient.RequestOptions{SourceID: "proxy", ProxyMode: "direct", Timeout: 45 * time.Second})
	if err != nil {
		return fmt.Errorf("拉取订阅失败：%w", err)
	}
	body := resp.Body
	if decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(body))); err == nil && len(decoded) > 0 {
		body = decoded
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(body, &cfg); err != nil {
		if strings.Contains(string(body), "proxies") || strings.Contains(string(body), "proxy-providers") {
			return nil
		}
		return fmt.Errorf("订阅内容不是有效的 YAML")
	}
	if _, ok := cfg["proxies"]; ok {
		return nil
	}
	if _, ok := cfg["proxy-providers"]; ok {
		return nil
	}
	return fmt.Errorf("订阅 YAML 中未找到 proxies 或 proxy-providers")
}

func (s *Server) proxyStatus(w http.ResponseWriter, r *http.Request) {
	st := s.App.Proxy.Status(r.Context())
	writeJSON(w, 200, map[string]any{
		"running": st.Running, "starting": st.Starting, "version": st.Version, "port": st.Port,
		"controller_port": st.ControllerPort, "binary_found": st.BinaryFound,
		"error": st.Error, "started_at": st.StartedAt,
		"subscription_configured": s.App.Proxy.SubscriptionURL() != "",
	})
}

func (s *Server) proxyStart(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	if err := s.App.Proxy.Start(ctx); err != nil {
		writeError(w, 502, "proxy_start_failed", err.Error(), nil)
		return
	}
	s.App.SyncProxyClient()
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) proxyStop(w http.ResponseWriter, r *http.Request) {
	if err := s.App.Proxy.Stop(); err != nil {
		writeError(w, 500, "proxy_stop_failed", err.Error(), nil)
		return
	}
	_ = s.App.DB.SetSetting("proxy_enabled", "false")
	s.App.SyncProxyClient()
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) proxyRestart(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	if err := s.App.Proxy.Restart(ctx); err != nil {
		writeError(w, 502, "proxy_restart_failed", err.Error(), nil)
		return
	}
	s.App.SyncProxyClient()
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) proxyNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.App.Proxy.Nodes(r.Context())
	if err != nil {
		writeError(w, 502, "proxy_unavailable", err.Error(), nil)
		return
	}
	writeJSON(w, 200, nodes)
}

func (s *Server) proxySelect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Group string `json:"group"`
		Node  string `json:"node"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	if err := s.App.Proxy.Select(r.Context(), req.Group, req.Node); err != nil {
		writeError(w, 502, "select_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) proxyDelay(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		name = r.PathValue("name")
	}
	if name == "" {
		writeError(w, 400, "bad_request", "缺少节点或分组名称", nil)
		return
	}
	delay, err := s.App.Proxy.Delay(r.Context(), name)
	if err != nil {
		writeError(w, 502, "delay_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"name": name, "delay": delay})
}

func (s *Server) proxyLogs(w http.ResponseWriter, r *http.Request) {
	n := 200
	fmt.Sscanf(r.URL.Query().Get("tail"), "%d", &n)
	writeJSON(w, 200, map[string]any{"lines": s.App.Proxy.Logs(n)})
}

func (s *Server) backupExport(w http.ResponseWriter, r *http.Request) {
	data, err := s.App.SaveBackupExport()
	if err != nil {
		writeError(w, 500, "export_failed", err.Error(), nil)
		return
	}
	b, _ := json.MarshalIndent(data, "", "  ")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="anime-rss-backup.json"`)
	_, _ = w.Write(b)
}

func (s *Server) backupImport(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	body := make([]byte, 0, 1024)
	buf := make([]byte, 64*1024)
	for {
		n, err := r.Body.Read(buf)
		if n > 0 {
			body = append(body, buf[:n]...)
			if len(body) > 20<<20 {
				writeError(w, 400, "too_large", "备份文件过大", nil)
				return
			}
		}
		if err != nil {
			break
		}
	}
	if err := s.App.ImportBackup(body); err != nil {
		writeError(w, 400, "import_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) notifications(w http.ResponseWriter, r *http.Request) {
	list, err := s.App.DB.ListNotifications()
	if err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	for i := range list {
		list[i].Config = maskNotificationConfig(s, list[i].ConfigJSON)
	}
	style, template := s.App.DB.NotificationPreferences()
	writeJSON(w, 200, map[string]any{"items": list, "template": template, "style": style})
}
