package api

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

func (s *Server) checkLogs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	var subID *int64
	if raw := r.URL.Query().Get("subscription_id"); raw != "" {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			subID = &id
		}
	}
	logs, err := s.App.DB.ListCheckLogs(subID, limit)
	if err != nil {
		writeError(w, 500, "check_logs_failed", "读取检查日志失败", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": logs, "count": len(logs)})
}

func (s *Server) clearCheckLogs(w http.ResponseWriter, r *http.Request) {
	if err := s.App.DB.ClearCheckLogs(); err != nil {
		writeError(w, 500, "clear_check_logs_failed", "清空检查日志失败", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) storageStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.App.StorageStats())
}

func (s *Server) clearLogs(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	result, err := s.App.ClearLogs(ctx)
	if err != nil {
		writeError(w, 500, "clear_logs_failed", "清理日志失败", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"result": result, "storage": s.App.StorageStats()})
}

func (s *Server) clearCovers(w http.ResponseWriter, r *http.Request) {
	result, err := s.App.ClearCovers()
	if err != nil {
		writeError(w, 500, "clear_covers_failed", "清理图像缓存失败", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"result": result, "storage": s.App.StorageStats()})
}
