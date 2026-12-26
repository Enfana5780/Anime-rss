package api

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/Enfana5780/anime-rss/internal/service"
	"github.com/Enfana5780/anime-rss/internal/util"
)

const Prefix = "/app/animerss/api"
const UIPrefix = "/app/animerss/"

type Server struct {
	App          *service.App
	Log          *util.Logger
	WebDir       string
	Dev          bool
	StrictOrigin bool
	api          *http.ServeMux
}

func New(app *service.App, log *util.Logger, webDir string, dev bool) *Server {
	s := &Server{App: app, Log: log, WebDir: webDir, Dev: dev, StrictOrigin: os.Getenv("ANIMERSS_STRICT_ORIGIN") == "1"}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	root := http.NewServeMux()
	root.Handle(Prefix+"/", s.requireAdmin(s.api))
	root.Handle(Prefix, s.requireAdmin(s.api))
	root.Handle(UIPrefix, s.staticHandler())
	root.Handle("/", s.staticHandler())
	return securityHeaders(root)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.Dev {
			if strings.ToLower(r.Header.Get("X-Trim-Isadmin")) != "true" {
				writeError(w, http.StatusForbidden, "forbidden", "仅管理员可访问", nil)
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				if strings.ToLower(r.Header.Get("X-Requested-With")) != "xmlhttprequest" {
					writeError(w, http.StatusForbidden, "csrf", "缺少请求标识，请从应用界面操作", nil)
					return
				}
				if !s.validOrigin(r) {
					writeError(w, http.StatusForbidden, "origin", "请求来源校验失败", nil)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) validOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	want := normalizeHost(u.Host)
	for _, h := range hostCandidates(r) {
		if h != "" && normalizeHost(h) == want {
			return true
		}
	}
	// The fnOS gateway may rewrite Host to the backend socket while preserving
	// the browser Origin. In that case the gateway identity headers and the
	// browser's Fetch Metadata are the reliable signals. A cross-site request is
	// still rejected even when the gateway injects the admin header.
	viaGateway := r.Header.Get("X-Trim-Userid") != "" ||
		r.Header.Get("X-Trim-Username") != "" ||
		r.Header.Get("X-Trim-Isadmin") != ""
	if viaGateway && !s.StrictOrigin {
		switch strings.ToLower(r.Header.Get("Sec-Fetch-Site")) {
		case "cross-site":
			return false
		case "same-origin", "same-site", "none":
			return true
		default:
			// Old browser or non-browser client behind the gateway: the gateway
			// has already authenticated the request via X-Trim-Isadmin.
			if s.Log != nil {
				s.Log.Warnf("origin mismatch allowed via gateway: origin=%s host=%s", u.Host, r.Host)
			}
			return true
		}
	}
	return false
}

func hostCandidates(r *http.Request) []string {
	out := []string{r.Host}
	for _, key := range []string{"X-Forwarded-Host", "X-Original-Host", "X-Trim-Gateway-Host"} {
		for _, v := range strings.Split(r.Header.Get(key), ",") {
			if v = strings.TrimSpace(v); v != "" {
				out = append(out, v)
			}
		}
	}
	if fwd := r.Header.Get("Forwarded"); fwd != "" {
		for _, part := range strings.Split(fwd, ",") {
			for _, kv := range strings.Split(part, ";") {
				kv = strings.TrimSpace(kv)
				if strings.HasPrefix(strings.ToLower(kv), "host=") {
					out = append(out, strings.Trim(strings.TrimSpace(kv[5:]), "\""))
				}
			}
		}
	}
	return out
}

func normalizeHost(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	return strings.TrimSuffix(h, ".")
}

func (s *Server) staticHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/app/animerss" {
			http.Redirect(w, r, UIPrefix, http.StatusFound)
			return
		}
		rel := strings.TrimPrefix(r.URL.Path, UIPrefix)
		rel = strings.TrimPrefix(rel, "/")
		if s.WebDir == "" {
			http.NotFound(w, r)
			return
		}
		full := filepath.Join(s.WebDir, filepath.FromSlash(rel))
		if st, err := os.Stat(full); err == nil && !st.IsDir() {
			if strings.HasSuffix(full, ".html") {
				w.Header().Set("Cache-Control", "no-cache")
			} else {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeFile(w, r, full)
			return
		}
		index := filepath.Join(s.WebDir, "index.html")
		if _, err := os.Stat(index); err != nil {
			writeError(w, http.StatusNotFound, "not_found", "前端尚未构建，请运行 npm run build", nil)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, index)
	})
}

func (s *Server) routes() {
	mux := http.NewServeMux()
	s.api = mux
	mux.HandleFunc("GET "+Prefix+"/health", s.health)
	mux.HandleFunc("GET "+Prefix+"/status", s.status)
	mux.HandleFunc("GET "+Prefix+"/season", s.season)
	mux.HandleFunc("GET "+Prefix+"/sp", s.spItems)
	mux.HandleFunc("POST "+Prefix+"/search", s.search)
	mux.HandleFunc("POST "+Prefix+"/anime", s.createAnime)
	mux.HandleFunc("GET "+Prefix+"/anime/{id}", s.animeDetail)
	mux.HandleFunc("POST "+Prefix+"/anime/{id}/refresh", s.animeRefresh)
	mux.HandleFunc("GET "+Prefix+"/anime/{id}/items", s.animeItems)
	mux.HandleFunc("GET "+Prefix+"/covers/{id}", s.cover)
	mux.HandleFunc("GET "+Prefix+"/subscriptions", s.listSubscriptions)
	mux.HandleFunc("POST "+Prefix+"/subscriptions", s.createSubscription)
	mux.HandleFunc("GET "+Prefix+"/subscriptions/{id}", s.getSubscription)
	mux.HandleFunc("PUT "+Prefix+"/subscriptions/{id}", s.updateSubscription)
	mux.HandleFunc("DELETE "+Prefix+"/subscriptions/{id}", s.deleteSubscription)
	mux.HandleFunc("POST "+Prefix+"/subscriptions/{id}/check", s.checkSubscription)
	mux.HandleFunc("POST "+Prefix+"/subscriptions/{id}/season-total", s.refreshSubscriptionTotal)
	mux.HandleFunc("POST "+Prefix+"/subscriptions/{id}/fill", s.fillSubscription)
	mux.HandleFunc("POST "+Prefix+"/subscriptions/{id}/pause-week", s.pauseWeek)
	mux.HandleFunc("POST "+Prefix+"/subscriptions/{id}/archive", s.archiveSubscription)
	mux.HandleFunc("POST "+Prefix+"/subscriptions/{id}/restore", s.restoreSubscription)
	mux.HandleFunc("POST "+Prefix+"/subscriptions/{id}/enable", s.enableSubscription)
	mux.HandleFunc("POST "+Prefix+"/push", s.push)
	mux.HandleFunc("POST "+Prefix+"/torrents/inspect", s.inspectTorrent)
	mux.HandleFunc("POST "+Prefix+"/torrents/push", s.pushCollection)
	mux.HandleFunc("GET "+Prefix+"/downloads", s.downloads)
	mux.HandleFunc("POST "+Prefix+"/downloads/{id}/retry", s.retryDownload)
	mux.HandleFunc("GET "+Prefix+"/sources", s.sources)
	mux.HandleFunc("PUT "+Prefix+"/sources", s.updateSources)
	mux.HandleFunc("POST "+Prefix+"/sources/{id}/test", s.testSource)
	mux.HandleFunc("GET "+Prefix+"/metadata-sources", s.metadataSources)
	mux.HandleFunc("PUT "+Prefix+"/metadata-sources", s.updateMetadataSources)
	mux.HandleFunc("POST "+Prefix+"/metadata-sources/bangumi/test", s.testBangumi)
	mux.HandleFunc("GET "+Prefix+"/search-sources", s.searchSources)
	mux.HandleFunc("PUT "+Prefix+"/search-sources", s.updateSearchSources)
	mux.HandleFunc("GET "+Prefix+"/downloaders", s.listDownloaders)
	mux.HandleFunc("POST "+Prefix+"/downloaders", s.createDownloader)
	mux.HandleFunc("PUT "+Prefix+"/downloaders/{id}", s.updateDownloader)
	mux.HandleFunc("DELETE "+Prefix+"/downloaders/{id}", s.deleteDownloader)
	mux.HandleFunc("POST "+Prefix+"/downloaders/{id}/test", s.testDownloader)
	mux.HandleFunc("POST "+Prefix+"/downloaders/{id}/default", s.defaultDownloader)
	mux.HandleFunc("GET "+Prefix+"/settings", s.getSettings)
	mux.HandleFunc("PUT "+Prefix+"/settings", s.updateSettings)
	mux.HandleFunc("GET "+Prefix+"/paths/authorized", s.authorizedPaths)
	mux.HandleFunc("GET "+Prefix+"/templates", s.templates)
	mux.HandleFunc("POST "+Prefix+"/templates/preview", s.previewTemplate)
	mux.HandleFunc("GET "+Prefix+"/proxy/subscription", s.proxySubscription)
	mux.HandleFunc("PUT "+Prefix+"/proxy/subscription", s.updateProxySubscription)
	mux.HandleFunc("GET "+Prefix+"/proxy/status", s.proxyStatus)
	mux.HandleFunc("POST "+Prefix+"/proxy/start", s.proxyStart)
	mux.HandleFunc("POST "+Prefix+"/proxy/stop", s.proxyStop)
	mux.HandleFunc("POST "+Prefix+"/proxy/restart", s.proxyRestart)
	mux.HandleFunc("GET "+Prefix+"/proxy/nodes", s.proxyNodes)
	mux.HandleFunc("PUT "+Prefix+"/proxy/select", s.proxySelect)
	mux.HandleFunc("GET "+Prefix+"/proxy/delay", s.proxyDelay)
	mux.HandleFunc("GET "+Prefix+"/proxy/nodes/{name}/delay", s.proxyDelay)
	mux.HandleFunc("GET "+Prefix+"/proxy/logs", s.proxyLogs)
	mux.HandleFunc("GET "+Prefix+"/backup/export", s.backupExport)
	mux.HandleFunc("POST "+Prefix+"/backup/import", s.backupImport)
	mux.HandleFunc("GET "+Prefix+"/notifications", s.notifications)
	mux.HandleFunc("POST "+Prefix+"/notifications", s.createNotification)
	mux.HandleFunc("PUT "+Prefix+"/notifications/{id}", s.updateNotification)
	mux.HandleFunc("DELETE "+Prefix+"/notifications/{id}", s.deleteNotification)
	mux.HandleFunc("POST "+Prefix+"/notifications/{id}/test", s.testNotification)
	mux.HandleFunc("POST "+Prefix+"/notifications/astrbot/umos", s.astrbotUmos)
	mux.HandleFunc("POST "+Prefix+"/notifications/astrbot/check", s.astrbotCheck)
	mux.HandleFunc("PUT "+Prefix+"/notifications/template", s.notificationTemplate)
	mux.HandleFunc("POST "+Prefix+"/notifications/preview", s.notificationPreview)
	mux.HandleFunc("GET "+Prefix+"/notifications/logs", s.notificationLogs)
	mux.HandleFunc("GET "+Prefix+"/check-logs", s.checkLogs)
	mux.HandleFunc("DELETE "+Prefix+"/check-logs", s.clearCheckLogs)
	mux.HandleFunc("GET "+Prefix+"/storage", s.storageStats)
	mux.HandleFunc("POST "+Prefix+"/storage/clear-logs", s.clearLogs)
	mux.HandleFunc("POST "+Prefix+"/storage/clear-covers", s.clearCovers)
	mux.HandleFunc("GET "+Prefix+"/onboarding", s.onboarding)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string, detail any) {
	writeJSON(w, status, map[string]any{"code": code, "message": message, "detail": detail})
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

func pathID(r *http.Request) int64 {
	var id int64
	_, _ = fmtSscan(r.PathValue("id"), &id)
	return id
}

func fmtSscan(s string, v *int64) (int, error) {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int64(c-'0')
	}
	*v = n
	return 1, nil
}
