package api

import (
	"context"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/pathrender"
	"github.com/Enfana5780/anime-rss/internal/service"
	"github.com/Enfana5780/anime-rss/internal/titleparser"
)

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"ok": true, "time": time.Now().In(time.FixedZone("CST", 8*3600)).Format(time.RFC3339)})
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.App.Status())
}

func (s *Server) onboarding(w http.ResponseWriter, r *http.Request) {
	settings := s.App.Settings()
	writeJSON(w, 200, map[string]any{
		"save_root_set":    settings.SaveRoot != "",
		"save_root":        settings.SaveRoot,
		"authorized_paths": s.App.Paths.Authorized(),
		"downloaders":      len(mustDownloaders(s)),
		"proxy_configured": s.App.Proxy.SubscriptionURL() != "",
		"onboarding_done":  settings.OnboardingDone,
		"steps":            []string{"设置保存根目录", "添加下载器（可跳过）", "配置代理（可跳过）", "浏览新番周表并订阅"},
	})
}

func mustDownloaders(s *Server) []model.Downloader {
	list, _ := s.App.DB.ListDownloaders()
	return list
}

func (s *Server) season(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	year, _ := strconv.Atoi(q.Get("year"))
	season := q.Get("season")
	if year == 0 || season == "" {
		y, se := service.CurrentSeason(time.Now())
		if year == 0 {
			year = y
		}
		if season == "" {
			season = se
		}
	}
	rows, err := s.App.Season(r.Context(), year, season, q.Get("refresh") == "1")
	if err != nil {
		writeError(w, 502, "season_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{
		"year": year, "season": season, "label": service.SeasonLabel(year, season),
		"rows": rows,
	})
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Type             string   `json:"type"`
		Keyword          string   `json:"keyword"`
		AnimeID          int64    `json:"anime_id"`
		Names            []string `json:"names"`
		IncludeUnmatched bool     `json:"include_unmatched"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	if req.Type == "mikan" || req.Type == "" {
		res, err := s.App.SearchMikan(r.Context(), req.Keyword)
		if err != nil {
			writeError(w, 502, "search_failed", err.Error(), nil)
			return
		}
		writeJSON(w, 200, res)
		return
	}
	if req.Type == "anime" {
		cands, err := s.App.SearchAnime(r.Context(), req.Keyword)
		if err != nil {
			writeError(w, 502, "search_failed", err.Error(), nil)
			return
		}
		writeJSON(w, 200, map[string]any{"type": "anime", "candidates": cands})
		return
	}
	if req.Type != "resource" {
		writeError(w, 400, "bad_request", "未知检索类型", nil)
		return
	}
	if req.AnimeID > 0 {
		if an, err := s.App.DB.GetAnime(req.AnimeID); err == nil {
			if len(req.Names) == 0 {
				req.Names = animeNameList(an)
			}
			if req.Keyword == "" {
				req.Keyword = an.TitleCN
				if req.Keyword == "" {
					req.Keyword = an.Title
				}
			}
		}
	}
	res, err := s.App.SearchResources(r.Context(), service.ResourceSearchRequest{
		Keyword: req.Keyword, AnimeID: req.AnimeID, Names: req.Names, IncludeUnmatched: req.IncludeUnmatched,
	})
	if err != nil {
		writeError(w, 502, "search_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, res)
}

func animeNameList(an *model.Anime) []string {
	var out []string
	for _, n := range []string{an.TitleCN, an.Title, an.TitleJP} {
		if strings.TrimSpace(n) != "" {
			out = append(out, n)
		}
	}
	out = append(out, an.Aliases...)
	return out
}

func (s *Server) createAnime(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BGMSubjectID int64 `json:"bgm_subject_id"`
		MikanID      int64 `json:"mikan_id"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	var an *model.Anime
	var err error
	if req.BGMSubjectID > 0 {
		an, err = s.App.CreateAnimeFromBGM(r.Context(), req.BGMSubjectID)
	} else if req.MikanID > 0 {
		an, err = s.App.CreateAnimeFromMikan(r.Context(), req.MikanID)
	} else {
		writeError(w, 400, "bad_request", "缺少番组 ID", nil)
		return
	}
	if err != nil {
		writeError(w, 502, "metadata_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, an)
}

func (s *Server) animeDetail(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	force := r.URL.Query().Get("refresh") == "1"
	an, err := s.App.GetAnimeDetail(r.Context(), id, force)
	if err != nil {
		writeError(w, 404, "not_found", err.Error(), nil)
		return
	}
	writeJSON(w, 200, an)
}

func (s *Server) animeRefresh(w http.ResponseWriter, r *http.Request) {
	an, err := s.App.RefreshAnime(r.Context(), pathID(r))
	if err != nil {
		writeError(w, 502, "refresh_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, an)
}

func (s *Server) animeItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := s.App.AnimeItems(r.Context(), pathID(r), q.Get("source"), q.Get("subgroup"))
	if err != nil {
		writeError(w, 502, "items_failed", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) cover(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	p, err := s.App.CoverFile(id)
	if err != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		p, err = s.App.EnsureCover(ctx, id)
	}
	if err != nil {
		writeError(w, 404, "cover_not_found", "封面获取失败", err.Error())
		return
	}
	st, err := os.Stat(p)
	if err != nil {
		writeError(w, 404, "cover_not_found", "封面文件不存在", nil)
		return
	}
	f, err := os.Open(p)
	if err != nil {
		writeError(w, 404, "cover_not_found", "封面文件无法读取", nil)
		return
	}
	defer f.Close()
	w.Header().Set("Cache-Control", "public, max-age=604800")
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}

func (s *Server) templates(w http.ResponseWriter, r *http.Request) {
	type out struct {
		Name     string `json:"name"`
		Template string `json:"template"`
		Example  string `json:"example"`
	}
	var list []out
	ctx := pathrender.Context{Title: "示例番名", Season: 1, Year: 2026, Month: 7, Episode: func() *float64 { v := 10.0; return &v }(), Subgroup: "字幕组", Resolution: "1080p", BGMID: 530725, JPTitle: "サンプル"}
	for _, p := range s.App.Templates() {
		ex, _ := pathrender.Preview(p.Template, ctx)
		list = append(list, out{Name: p.Name, Template: p.Template, Example: ex})
	}
	writeJSON(w, 200, list)
}

func (s *Server) previewTemplate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Template string   `json:"template"`
		AnimeID  int64    `json:"anime_id"`
		Title    string   `json:"title"`
		Episode  *float64 `json:"episode"`
		Subgroup string   `json:"subgroup"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "bad_request", "请求格式无效", err.Error())
		return
	}
	ctx := pathrender.Context{Title: req.Title, Season: 1, Episode: req.Episode, Subgroup: req.Subgroup, Resolution: "1080p"}
	if req.AnimeID > 0 {
		if an, err := s.App.DB.GetAnime(req.AnimeID); err == nil {
			ctx = pathrender.ContextForAnime(an, titleparser.Parse(req.Title))
			if req.Episode != nil {
				ctx.Episode = req.Episode
			}
			if req.Subgroup != "" {
				ctx.Subgroup = req.Subgroup
			}
		}
	}
	if ctx.Title == "" {
		ctx.Title = "示例番名"
	}
	rel, err := pathrender.Render(req.Template, ctx)
	if err != nil {
		writeError(w, 400, "template_invalid", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"path": rel + "/", "template": req.Template})
}

func (s *Server) spItems(w http.ResponseWriter, r *http.Request) {
	items, err := s.App.DB.ListSPItems(200)
	if err != nil {
		writeError(w, 500, "db_error", err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}
