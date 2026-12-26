package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/model"

	"github.com/Enfana5780/anime-rss/internal/service"
)

func (s *Server) listSubscriptions(w http.ResponseWriter, r *http.Request) {
	list, err := s.App.ListSubscriptions()
	if err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) createSubscription(w http.ResponseWriter, r *http.Request) {
	var req service.SubscriptionRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	sub, err := s.App.CreateSubscription(r.Context(), req)
	if err != nil {
		if id, ok := service.DuplicateID(err); ok {
			writeJSON(w, http.StatusConflict, map[string]any{"code": "duplicate", "message": "已存在相同的订阅", "existing_id": id})
			return
		}
		if errors.Is(err, service.ErrDuplicateSubscription) {
			writeError(w, http.StatusConflict, "duplicate", "已存在相同的订阅", nil)
			return
		}
		writeError(w, 400, "create_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, sub)
}

func (s *Server) getSubscription(w http.ResponseWriter, r *http.Request) {
	sub, err := s.App.DB.GetSubscription(pathID(r))
	if err != nil {
		writeError(w, 404, "not_found", "订阅不存在", nil)
		return
	}
	writeJSON(w, 200, sub)
}

func (s *Server) updateSubscription(w http.ResponseWriter, r *http.Request) {
	var req service.SubscriptionRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	sub, err := s.App.UpdateSubscription(r.Context(), pathID(r), req)
	if err != nil {
		writeError(w, 400, "update_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, sub)
}

func (s *Server) deleteSubscription(w http.ResponseWriter, r *http.Request) {
	if err := s.App.DeleteSubscription(pathID(r)); err != nil {
		writeError(w, 500, "delete_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) checkSubscription(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancel()
	res, err := s.App.CheckSubscription(ctx, pathID(r), "manual")
	if err != nil {
		writeJSON(w, 502, map[string]any{"code": "check_failed", "message": err.Error(), "detail": res})
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) fillSubscription(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode    string  `json:"mode"`
		Preview bool    `json:"preview"`
		ItemIDs []int64 `json:"item_ids"`
	}
	if err := readJSON(r, &req); err != nil || (req.ItemIDs != nil && len(req.ItemIDs) == 0) || (req.Mode == "selected" && len(req.ItemIDs) == 0) {
		writeError(w, 400, "invalid_fill", "补齐参数无效，请重新预览并选择资源", nil)
		return
	}
	if req.Mode == "" {
		req.Mode = "missing"
	}
	if req.Mode != "latest" && req.Mode != "missing" && req.Mode != "all" && req.Mode != "selected" {
		writeError(w, 400, "bad_mode", "未知补齐模式", nil)
		return
	}
	if req.Preview {
		preview, err := s.App.FillPreview(r.Context(), pathID(r), req.Mode)
		if err != nil {
			writeError(w, 502, "fill_preview_failed", err.Error(), nil)
			return
		}
		writeJSON(w, 200, preview)
		return
	}
	records, err := s.App.Fill(r.Context(), pathID(r), req.Mode, req.ItemIDs)
	if err != nil {
		writeJSON(w, 502, map[string]any{"code": "fill_failed", "message": err.Error(), "records": records})
		return
	}
	writeJSON(w, 200, map[string]any{"records": records})
}

func (s *Server) pauseWeek(w http.ResponseWriter, r *http.Request) {
	if err := s.App.PauseWeek(pathID(r)); err != nil {
		writeError(w, 500, "pause_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) archiveSubscription(w http.ResponseWriter, r *http.Request) {
	if err := s.App.ArchiveSubscription(pathID(r)); err != nil {
		writeError(w, 500, "archive_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) restoreSubscription(w http.ResponseWriter, r *http.Request) {
	if err := s.App.RestoreSubscription(pathID(r)); err != nil {
		writeError(w, 500, "restore_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) enableSubscription(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := readJSON(r, &req); err != nil || req.Enabled == nil {
		writeError(w, 400, "bad_request", "请指定是否启用", nil)
		return
	}
	if err := s.App.SetSubscriptionEnabled(pathID(r), *req.Enabled); err != nil {
		writeError(w, 500, "enable_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) push(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ItemIDs        []int64 `json:"item_ids"`
		SubscriptionID *int64  `json:"subscription_id"`
		DownloaderID   *int64  `json:"downloader_id"`
		SaveTitle      string  `json:"save_title"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	var records []model.DownloadRecord
	var err error
	if strings.TrimSpace(req.SaveTitle) != "" {
		records, err = s.App.PushSearchItems(r.Context(), req.ItemIDs, req.SaveTitle, req.DownloaderID)
	} else {
		records, err = s.App.PushItems(r.Context(), req.ItemIDs, req.SubscriptionID, req.DownloaderID)
	}
	if err != nil {
		writeJSON(w, 502, map[string]any{"code": "push_failed", "message": err.Error(), "records": records})
		return
	}
	writeJSON(w, 200, map[string]any{"records": records})
}

func (s *Server) downloads(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	list, err := s.App.DB.ListDownloadRecords(q.Get("status"), q.Get("downloader"), limit)
	if err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) retryDownload(w http.ResponseWriter, r *http.Request) {
	rec, err := s.App.RetryDownload(r.Context(), pathID(r))
	if err != nil {
		writeJSON(w, 502, map[string]any{"code": "retry_failed", "message": err.Error(), "record": rec})
		return
	}
	writeJSON(w, 200, rec)
}

func (s *Server) refreshSubscriptionTotal(w http.ResponseWriter, r *http.Request) {
	sub, err := s.App.RefreshSubscriptionTotal(pathID(r))
	if err != nil {
		writeError(w, 400, "season_total_failed", "无法读取订阅", err.Error())
		return
	}
	writeJSON(w, 200, sub)
}
