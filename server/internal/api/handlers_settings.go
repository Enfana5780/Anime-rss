package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/downloader"
	"github.com/Enfana5780/anime-rss/internal/model"
)

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	st := s.App.Settings()
	writeJSON(w, 200, map[string]any{
		"settings":         st,
		"authorized_paths": s.App.Paths.Authorized(),
		"app": map[string]any{
			"display_name": "番剧订阅", "english_name": "Anime RSS", "appname": "animerss",
			"version": "0.5.1", "maintainer": "Enfana5780", "license": "MIT",
			"tmdb_enabled": false,
		},
		"disclaimer": "本工具为中立的技术辅助工具，不存储或分发任何内容。订阅源、下载器与代理均需用户自行配置，用户对内容的合法使用负责。",
	})
}

func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var st model.Settings
	if err := readJSON(r, &st); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	if err := s.App.SaveSettings(st); err != nil {
		writeError(w, 400, "settings_invalid", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "settings": s.App.Settings()})
}

func (s *Server) authorizedPaths(w http.ResponseWriter, r *http.Request) {
	paths := s.App.Paths.Authorized()
	type entry struct {
		Path     string `json:"path"`
		Name     string `json:"name"`
		Writable bool   `json:"writable"`
	}
	out := make([]entry, 0, len(paths))
	for _, p := range paths {
		e := entry{Path: p, Name: filepath.Base(p)}
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			probe := filepath.Join(p, ".animerss_probe")
			if err := os.WriteFile(probe, []byte("ok"), 0o600); err == nil {
				e.Writable = true
				_ = os.Remove(probe)
			}
		}
		out = append(out, e)
	}
	writeJSON(w, 200, map[string]any{"paths": out, "save_root": s.App.DB.GetSetting("save_root"), "movie_root": s.App.DB.GetSetting("movie_root")})
}

// ---------- Sources ----------

func (s *Server) sources(w http.ResponseWriter, r *http.Request) {
	list, err := s.App.DB.ListSources()
	if err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	search, _ := s.App.DB.ListSearchSources()
	writeJSON(w, 200, map[string]any{"sources": list, "search_sources": search, "last_health_check": s.App.DB.GetSetting("last_health_check")})
}

func (s *Server) updateSources(w http.ResponseWriter, r *http.Request) {
	var body json.RawMessage
	if err := readJSON(r, &body); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	var arr []model.Source
	var wrapped struct {
		Sources []model.Source `json:"sources"`
	}
	if err := json.Unmarshal(body, &arr); err != nil || len(arr) == 0 {
		if err := json.Unmarshal(body, &wrapped); err != nil {
			writeError(w, 400, "bad_request", "请求格式无效", nil)
			return
		}
		arr = wrapped.Sources
	}
	for _, src := range arr {
		if src.ID == "" {
			continue
		}
		if !strings.HasPrefix(src.BaseURL, "http://") && !strings.HasPrefix(src.BaseURL, "https://") {
			writeError(w, 400, "invalid_url", fmt.Sprintf("%s 的基础网址必须是 http/https", src.Name), nil)
			return
		}
		src.BaseURL = strings.TrimRight(strings.TrimSpace(src.BaseURL), "/")
		minInterval := map[string]int{"mikan": 10, "bangumi_moe": 15, "nyaa": 30, "dmhy": 60}[src.ID]
		if minInterval == 0 {
			minInterval = 10
		}
		if src.IntervalMin < minInterval {
			src.IntervalMin = minInterval
		}
		if src.TimeoutSec < 6 || src.TimeoutSec > 60 {
			src.TimeoutSec = 15
		}
		if src.ProxyMode != "proxy" {
			src.ProxyMode = "direct"
		}
		if err := s.App.DB.UpdateSource(src); err != nil {
			writeError(w, 500, "db_error", err.Error(), nil)
			return
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) testSource(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	adapter, err := s.App.Adapter(id)
	if err != nil {
		writeError(w, 400, "not_found", err.Error(), nil)
		return
	}
	start := time.Now()
	var testErr error
	if hc, ok := adapter.(interface{ Health(context.Context) error }); ok {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		testErr = hc.Health(ctx)
		cancel()
	} else {
		_, testErr = adapter.Search(r.Context(), "test")
	}
	latency := time.Since(start).Milliseconds()
	if testErr != nil {
		_ = s.App.DB.SetSourceHealth(id, "degraded", testErr.Error())
		writeJSON(w, 502, map[string]any{"ok": false, "message": testErr.Error(), "latency_ms": latency})
		return
	}
	_ = s.App.DB.SetSourceHealth(id, "ok", "")
	writeJSON(w, 200, map[string]any{"ok": true, "message": "连接成功", "latency_ms": latency})
}

func (s *Server) searchSources(w http.ResponseWriter, r *http.Request) {
	list, err := s.App.DB.ListSearchSources()
	if err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) updateSearchSources(w http.ResponseWriter, r *http.Request) {
	var list []model.SearchSource
	if err := readJSON(r, &list); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	for _, it := range list {
		if it.ID != "bangumi_moe" && !strings.Contains(it.URLTemplate, "%s") {
			writeError(w, 400, "invalid_template", fmt.Sprintf("%s 的模板必须包含 %%s", it.Name), nil)
			return
		}
	}
	if err := s.App.DB.SaveSearchSources(list); err != nil {
		writeError(w, 400, "save_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) metadataSources(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"bangumi": map[string]any{
			"proxy_mode":      s.App.Bangumi.ConnectionMode(),
			"proxy_available": s.App.Client.ProxyAvailable(),
			"base_url":        s.App.DB.GetSetting("bangumi_api_base"),
			"user_agent":      valueOr(s.App.DB.GetSetting("bangumi_user_agent"), "AnimeRSS/0.5.1 (+https://github.com/Enfana5780/anime-rss)"),
			"enabled":         true,
		},
		"mikan":    map[string]any{"enabled": true, "use_page": true, "api_v1": s.App.DB.GetSetting("mikan_api_v1") != "false", "archive_fallback": s.App.DB.GetSetting("mikan_archive_fallback") != "false"},
		"tmdb":     map[string]any{"enabled": false, "notice": "TMDB 支持暂未启用（按需求暂不做）。"},
		"priority": s.App.DB.GetSetting("metadata_priority"),
	})
}

func (s *Server) updateMetadataSources(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := readJSON(r, &body); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	if bg, ok := body["bangumi"].(map[string]any); ok {
		if v, ok := bg["proxy_mode"].(string); ok {
			if v != "direct" && v != "auto" && v != "proxy" {
				writeError(w, 400, "invalid", "请选择有效的连接方式", nil)
				return
			}
			if err := s.App.DB.SetSetting("bangumi_proxy_mode", v); err != nil {
				writeError(w, 500, "save_failed", "保存连接方式失败", nil)
				return
			}
			s.App.Bangumi.SetConnectionMode(v)
		}
		if v, ok := bg["base_url"].(string); ok && strings.HasPrefix(v, "http") {
			v = strings.TrimRight(v, "/")
			_ = s.App.DB.SetSetting("bangumi_api_base", v)
			s.App.Bangumi.SetAPIBase(v)
		}
		if v, ok := bg["user_agent"].(string); ok && strings.TrimSpace(v) != "" {
			_ = s.App.DB.SetSetting("bangumi_user_agent", v)
			s.App.Bangumi.SetUserAgent(v)
		}
	}
	if mk, ok := body["mikan"].(map[string]any); ok {
		if enabled, ok := mk["api_v1"].(bool); ok {
			if err := s.App.DB.SetSetting("mikan_api_v1", fmt.Sprint(enabled)); err != nil {
				writeError(w, 500, "save_failed", "保存蜜柑接口选项失败", nil)
				return
			}
		}
		if enabled, ok := mk["archive_fallback"].(bool); ok {
			if err := s.App.DB.SetSetting("mikan_archive_fallback", fmt.Sprint(enabled)); err != nil {
				writeError(w, 500, "save_failed", "保存蜜柑复核选项失败", nil)
				return
			}
		}
	}
	if v, ok := body["priority"].(string); ok {
		_ = s.App.DB.SetSetting("metadata_priority", v)
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) testBangumi(w http.ResponseWriter, r *http.Request) {
	message, ok := s.App.TestBangumi(r.Context())
	writeJSON(w, 200, map[string]any{"ok": ok, "message": message})
}

// ---------- Downloaders ----------

func (s *Server) listDownloaders(w http.ResponseWriter, r *http.Request) {
	list, err := s.App.DB.ListDownloaders()
	if err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	writeJSON(w, 200, list)
}

type downloaderRequest struct {
	Kind                string `json:"kind"`
	Name                string `json:"name"`
	URL                 string `json:"url"`
	Username            string `json:"username"`
	Password            string `json:"password"`
	SaveRoot            string `json:"save_root"`
	MaxConcurrent       int    `json:"max_concurrent"`
	DelaySeconds        int    `json:"delay_seconds"`
	AutoDeleteCompleted bool   `json:"auto_delete_completed"`
	FirstPriority       bool   `json:"first_priority"`
	Enabled             *bool  `json:"enabled"`
	IsDefault           bool   `json:"is_default"`
}

func (s *Server) createDownloader(w http.ResponseWriter, r *http.Request) {
	var req downloaderRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	if err := validateDownloaderReq(req); err != nil {
		writeError(w, 400, "invalid", err.Error(), nil)
		return
	}
	enc, _ := s.App.Cipher.Encrypt(req.Password)
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	list, _ := s.App.DB.ListDownloaders()
	d := &model.Downloader{
		Kind: req.Kind, Name: req.Name, URL: strings.TrimRight(req.URL, "/"), Username: req.Username,
		PasswordEnc: enc, SaveRoot: req.SaveRoot, MaxConcurrent: req.MaxConcurrent,
		DelaySeconds: req.DelaySeconds, AutoDeleteCompleted: req.AutoDeleteCompleted, FirstPriority: req.FirstPriority,
		Enabled: enabled, IsDefault: enabled && (req.IsDefault || len(list) == 0),
	}
	id, err := s.App.DB.CreateDownloader(d)
	if err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	d, _ = s.App.DB.GetDownloader(id)
	writeJSON(w, 200, d)
}

func (s *Server) updateDownloader(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	old, err := s.App.DB.GetDownloader(id)
	if err != nil {
		writeError(w, 404, "not_found", "下载器不存在", nil)
		return
	}
	var req downloaderRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	if err := validateDownloaderReq(req); err != nil {
		writeError(w, 400, "invalid", err.Error(), nil)
		return
	}
	old.Kind, old.Name, old.URL, old.Username = req.Kind, req.Name, strings.TrimRight(req.URL, "/"), req.Username
	old.SaveRoot, old.MaxConcurrent, old.IsDefault = req.SaveRoot, req.MaxConcurrent, req.IsDefault
	old.DelaySeconds, old.AutoDeleteCompleted, old.FirstPriority = req.DelaySeconds, req.AutoDeleteCompleted, req.FirstPriority
	if req.Enabled != nil {
		old.Enabled = *req.Enabled
	}
	if !old.Enabled {
		old.IsDefault = false
	}
	if req.Password != "" {
		old.PasswordEnc, _ = s.App.Cipher.Encrypt(req.Password)
	}
	if err := s.App.DB.UpdateDownloader(old); err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	old, _ = s.App.DB.GetDownloader(id)
	writeJSON(w, 200, old)
}

func (s *Server) deleteDownloader(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	d, _ := s.App.DB.GetDownloader(id)
	if err := s.App.DB.DeleteDownloader(id); err != nil {
		writeError(w, 500, "delete_failed", err.Error(), nil)
		return
	}
	if d != nil && d.IsDefault {
		list, _ := s.App.DB.ListDownloaders()
		for _, candidate := range list {
			if candidate.Enabled {
				_ = s.App.DB.SetDefaultDownloader(candidate.ID)
				break
			}
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) testDownloader(w http.ResponseWriter, r *http.Request) {
	d, err := s.App.DB.GetDownloader(pathID(r))
	if err != nil {
		writeError(w, 404, "not_found", "下载器不存在", nil)
		return
	}
	password, _ := s.App.Cipher.Decrypt(d.PasswordEnc)
	adapter := downloader.New(d.Kind, d.URL, d.Username, password, 20*time.Second)
	if adapter == nil {
		writeError(w, 400, "bad_kind", "未知下载器类型", nil)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	version, err := adapter.Test(ctx)
	if err != nil {
		writeJSON(w, 502, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "version": version, "message": "连接成功"})
}

func (s *Server) defaultDownloader(w http.ResponseWriter, r *http.Request) {
	if err := s.App.DB.SetDefaultDownloader(pathID(r)); err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func validateDownloaderReq(req downloaderRequest) error {
	if req.Kind != "qbittorrent" && req.Kind != "qbittorrent_enhanced" && req.Kind != "transmission" && req.Kind != "aria2" {
		return fmt.Errorf("下载器类型必须是 qbittorrent、qbittorrent_enhanced、transmission 或 aria2")
	}
	if req.SaveRoot != "" && !filepath.IsAbs(req.SaveRoot) {
		return fmt.Errorf("下载器保存根目录需要填写绝对路径")
	}
	if strings.TrimSpace(req.Name) == "" {
		return fmt.Errorf("请填写下载器名称")
	}
	if !strings.HasPrefix(req.URL, "http://") && !strings.HasPrefix(req.URL, "https://") {
		return fmt.Errorf("下载器地址必须是 http/https")
	}
	return nil
}

func valueOr(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}
