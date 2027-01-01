package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/httpclient"
	"github.com/Enfana5780/anime-rss/internal/metadata"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/pathrender"
	"github.com/Enfana5780/anime-rss/internal/proxy"
	"github.com/Enfana5780/anime-rss/internal/sources"
	"github.com/Enfana5780/anime-rss/internal/util"
)

type Config struct {
	DataDir  string
	CoverDir string
	LogDir   string
	BinDir   string
	WebDir   string
	Dev      bool
}

type App struct {
	DB      *db.DB
	Cfg     Config
	Log     *util.Logger
	Client  *httpclient.Client
	Cipher  *util.Cipher
	Proxy   *proxy.Manager
	Paths   *Paths
	Bangumi *metadata.Bangumi

	limiterMu    sync.RWMutex
	limiter      *rateLimiter
	proxyStartup chan struct{}
	coverMu      sync.Mutex
	coverLoads   map[int64]*coverLoad
	coverSem     chan struct{}

	feedMu       sync.Mutex
	feeds        map[string]*feedEntry
	noticePicker linePicker
	archiveMu    [32]sync.Mutex // Serialize checks for the same show without blocking unrelated downloads.
	cacheMu      sync.Mutex
	weekCache    map[string]weekCacheEntry

	checkMu  sync.Mutex
	checking map[int64]bool
	pending  map[int64]bool

	stopCh           chan struct{}
	stopOnce         sync.Once
	completionMu     sync.Mutex
	completionBefore int64
	downloaderErrMu  sync.Mutex
	downloaderErrAt  map[int64]time.Time
	metaMu           sync.Mutex
	metaPending      map[int64]bool
	searchMu         sync.Mutex
	searchCache      map[string]searchCacheEntry
	localMu          sync.Mutex
	localCache       map[int64]localCacheEntry
}

type weekCacheEntry struct {
	At   time.Time
	Rows []WeekRow
}

type searchCacheEntry struct {
	At    time.Time
	Items []model.RSSItem
}

type localCacheEntry struct {
	At       time.Time
	Episodes map[int]bool
}

type WeekRow struct {
	Day   int           `json:"day"` // 0=Sunday ... 6=Saturday, 7=movie, 8=ova
	Label string        `json:"label"`
	Anime []model.Anime `json:"anime"`
}

func New(cfg Config, log *util.Logger) (*App, error) {
	dbh, err := db.Open(filepath.Join(cfg.DataDir, "app.db"))
	if err != nil {
		return nil, err
	}
	cipher, err := util.LoadOrCreateCipher(cfg.DataDir)
	if err != nil {
		_ = dbh.Close()
		return nil, err
	}
	if err := os.MkdirAll(cfg.CoverDir, 0o700); err != nil {
		_ = dbh.Close()
		return nil, err
	}
	client := httpclient.New(log)
	client.SetInterval(2 * time.Second)
	settings := dbh.Settings()
	log.SetLevel(settings.LogLevel)
	app := &App{
		DB: dbh, Cfg: cfg, Log: log, Client: client, Cipher: cipher,
		Paths:           &Paths{DB: dbh},
		limiter:         newRateLimiter(settings.TorrentRatePerMin),
		coverLoads:      make(map[int64]*coverLoad),
		coverSem:        make(chan struct{}, 4),
		weekCache:       map[string]weekCacheEntry{},
		checking:        map[int64]bool{},
		pending:         map[int64]bool{},
		stopCh:          make(chan struct{}),
		downloaderErrAt: map[int64]time.Time{},
		metaPending:     map[int64]bool{},
		searchCache:     map[string]searchCacheEntry{},
		localCache:      map[int64]localCacheEntry{},
	}
	apiBase := dbh.GetSetting("bangumi_api_base")
	if apiBase == "" {
		apiBase = "https://api.bgm.tv"
	}
	app.Bangumi = metadata.NewBangumi(apiBase, client, dbh, log)
	app.Bangumi.SetConnectionMode(dbh.GetSetting("bangumi_proxy_mode"))
	if ua := dbh.GetSetting("bangumi_user_agent"); ua != "" {
		app.Bangumi.SetUserAgent(ua)
	}
	app.Proxy = proxy.New(dbh, filepath.Join(cfg.DataDir, "mihomo"), cfg.BinDir, log, cipher)
	return app, nil
}

func (a *App) StartBackground() {
	if a.DB.GetSetting("proxy_enabled") == "true" && a.Proxy.SubscriptionURL() != "" && a.Proxy.BinaryPath() != "" {
		a.proxyStartup = make(chan struct{})
		go a.startProxy()
	}
	a.repairLearnedWindows(time.Now().In(util.CST))
	go a.pollLoop()
	go a.completionLoop()
	go a.maintenanceLoop()
	go func() {
		time.Sleep(5 * time.Second)
		a.repairSeasonCounts()
		a.updateLifecycle()
		a.refreshSubscriptionsMetadata()
		a.checkFish()
	}()

}

// Starting the process does not mean its mixed port is ready. Only requests
// that use the proxy need to wait. Local settings and cached pages stay usable.
func (a *App) startProxy() {
	defer close(a.proxyStartup)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	if err := a.Proxy.Start(ctx); err != nil {
		a.Log.Warnf("mihomo autostart failed: %v", err)
		return
	}
	u, err := url.Parse(a.Proxy.RunningURL())
	if err != nil || u.Host == "" {
		return
	}
	defer a.SyncProxyClient()
	dialer := net.Dialer{Timeout: 250 * time.Millisecond}
	for {
		if conn, err := dialer.DialContext(ctx, "tcp", u.Host); err == nil {
			conn.Close()
			return
		}
		select {
		case <-a.stopCh:
			return
		case <-ctx.Done():
			a.Log.Warnf("Mihomo 启动后代理端口尚未就绪")
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (a *App) waitProxyStartup(ctx context.Context, mode string) error {
	if mode != "proxy" || a.proxyStartup == nil || a.Client.ProxyAvailable() {
		return nil
	}
	select {
	case <-a.proxyStartup:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-a.stopCh:
		return context.Canceled
	}
}

func (a *App) Close() {
	a.stopOnce.Do(func() { close(a.stopCh) })
	if a.proxyStartup != nil {
		<-a.proxyStartup
	}
	_ = a.Proxy.Stop()
	_ = a.DB.Close()
}

func (a *App) rateLimiter() *rateLimiter {
	a.limiterMu.Lock()
	if a.limiter == nil {
		a.limiter = newRateLimiter(6)
	}
	r := a.limiter
	a.limiterMu.Unlock()
	return r
}

func (a *App) SyncProxyClient() {
	if u := a.Proxy.RunningURL(); u != "" {
		_ = a.Client.SetProxyURL(u)
	} else {
		_ = a.Client.SetProxyURL("")
	}
}

func (a *App) pollLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	// Give the server a moment to start.
	time.Sleep(2 * time.Second)
	for {
		select {
		case <-a.stopCh:
			return
		case <-ticker.C:
			a.pollDue()
		}
	}
}

func (a *App) maintenanceLoop() {
	cleanup := time.NewTicker(24 * time.Hour)
	health := time.NewTicker(6 * time.Hour)

	defer cleanup.Stop()
	defer health.Stop()

	for {
		select {
		case <-a.stopCh:
			return
		case <-cleanup.C:
			a.DB.Cleanup()
			a.refreshSubscriptionsMetadata()
			a.checkFish()
		case <-health.C:
			a.updateLifecycle()
			a.healthCheckAll()
		}
	}
}

func (a *App) claimPending(id int64) bool {
	a.checkMu.Lock()
	defer a.checkMu.Unlock()
	if a.pending == nil {
		a.pending = map[int64]bool{}
	}
	if a.checking[id] || a.pending[id] {
		return false
	}
	a.pending[id] = true
	return true
}

func (a *App) releasePending(id int64) {
	a.checkMu.Lock()
	delete(a.pending, id)
	a.checkMu.Unlock()
}

func (a *App) pollDue() {
	now := util.NowString()
	list, err := a.DB.DueSubscriptions(now)
	if err != nil {
		a.Log.Errorf("load due subscriptions: %v", err)
		return
	}
	// Serialize per site naturally through HTTPClient's 2-second gate. Add a
	// small deterministic stagger so hundreds of subscriptions don't line up.
	for _, sub := range list {
		select {
		case <-a.stopCh:
			return
		default:
		}
		s := sub
		if !a.claimPending(s.ID) {
			continue
		}
		delay := time.Duration(0)
		if len(list) > 1 {
			// 0–5 minute deterministic stagger per subscription, on top of the
			// per-host 2-second request gate.
			delay = time.Duration((s.ID*97)%300) * time.Second
		}
		go func() {
			defer a.releasePending(s.ID)
			if delay > 0 {
				t := time.NewTimer(delay)
				select {
				case <-a.stopCh:
					t.Stop()
					return
				case <-t.C:
				}
			}
			// A manual check may have run while this task was waiting in the
			// stagger queue. Do not poll a subscription whose schedule was
			// already advanced.
			if latest, err := a.DB.GetSubscription(s.ID); err != nil || !latest.Enabled || latest.Schedule == nil || latest.Schedule.PauseUntil > util.NowString() || latest.Schedule.NextPollAt > util.NowString() {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			if _, err := a.CheckSubscription(ctx, s.ID, "scheduled"); err != nil {
				a.Log.Warnf("subscription %d check failed: %v", s.ID, err)
				return
			}
		}()
	}
}

func (a *App) healthCheckAll() {
	list, _ := a.DB.ListSources()
	for _, src := range list {
		if last, err := util.ParseTime(src.LastOKAt); err == nil && src.Health == "ok" && time.Since(last) < 6*time.Hour {
			continue
		}
		if !src.Enabled {
			continue
		}
		adapter, err := a.Adapter(src.ID)
		if err != nil {
			continue
		}
		hc, ok := adapter.(sources.HealthChecker)
		if !ok {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err = hc.Health(ctx)
		cancel()
		if err != nil {
			_ = a.DB.SetSourceHealth(src.ID, "degraded", err.Error())
			failures := a.DB.RecordSourceFailure(src.ID)
			if failures >= 3 && a.DB.Settings().AutoSwitchMirrors {
				if newURL, ok := a.DB.SwitchSourceMirror(src.ID); ok {
					_ = a.DB.SetSourceHealth(src.ID, "ok", "")
					a.Log.Warnf("source %s switched to mirror %s", src.ID, newURL)
					go a.Notify("source_switched", NotifyData{Title: src.Name, Text: "连续失败 3 次，已切换到 " + newURL})
				}
			}
		} else {
			_ = a.DB.SetSourceHealth(src.ID, "ok", "")
			a.DB.ResetSourceFailure(src.ID)
		}
		time.Sleep(2 * time.Second)
	}
	_ = a.DB.SetSetting("last_health_check", util.NowString())
}

func (a *App) Adapter(sourceID string) (sources.Adapter, error) {
	src, err := a.DB.GetSource(sourceID)
	if err != nil {
		if sourceID == "custom" {
			return &sources.GenericRSS{IDValue: "custom", Client: a.Client, ProxyMode: "direct"}, nil
		}
		return nil, fmt.Errorf("未知订阅源 %s", sourceID)
	}
	switch src.ID {
	case "mikan":
		return &sources.Mikan{LegacyOnly: a.DB.GetSetting("mikan_api_v1") == "false", BaseURL: src.BaseURL, Client: a.Client, ProxyMode: src.ProxyMode}, nil
	case "bangumi_moe":
		return &sources.BangumiMoe{BaseURL: src.BaseURL, Client: a.Client, ProxyMode: src.ProxyMode}, nil
	default:
		tpl := ""
		if list, err := a.DB.ListSearchSources(); err == nil {
			for _, s := range list {
				if s.ID == src.ID {
					tpl = s.URLTemplate
				}
			}
		}
		return &sources.GenericRSS{IDValue: src.ID, BaseURL: src.BaseURL, SearchTemplate: tpl, Client: a.Client, ProxyMode: src.ProxyMode}, nil
	}
}

func (a *App) SourceBase(sourceID string) string {
	if s, err := a.DB.GetSource(sourceID); err == nil {
		return s.BaseURL
	}
	return ""
}

func (a *App) MovieRootFor(sub *model.Subscription, isMovie bool) string {
	if isMovie {
		if sub != nil && sub.MovieRoot != "" {
			return sub.MovieRoot
		}
		if mr := a.DB.GetSetting("movie_root"); mr != "" {
			return mr
		}
		if root := a.DB.GetSetting("save_root"); root != "" {
			return filepath.Join(root, "剧场版")
		}
	}
	return a.DB.GetSetting("save_root")
}

func (a *App) Settings() model.Settings {
	s := a.DB.Settings()
	if a.DB.GetSetting("emby_api_key_enc") != "" {
		s.EmbyAPIKey = "********"
	}
	return s
}

func (a *App) SaveSettings(s model.Settings) error {
	if s.SaveRoot != "" {
		if err := a.Paths.ValidateSaveRoot(s.SaveRoot); err != nil {
			return err
		}
	}
	if s.MovieRoot != "" {
		if err := a.Paths.ValidateMovieRoot(s.MovieRoot); err != nil {
			return err
		}
	}
	if s.HighIntervalMin != 15 && s.HighIntervalMin != 30 {
		s.HighIntervalMin = 15
	}
	if s.TorrentRatePerMin < 1 || s.TorrentRatePerMin > 60 {
		s.TorrentRatePerMin = 6
	}
	if s.HiatusWeeks < 1 {
		s.HiatusWeeks = 3
	}
	if s.RequestTimeoutSec < 6 || s.RequestTimeoutSec > 60 {
		s.RequestTimeoutSec = 15
	}
	if s.DefaultTemplate == "" {
		s.DefaultTemplate = "${title}/Season ${seasonFormat}"
	}
	if _, err := pathrender.Render(s.DefaultTemplate, pathrender.Context{Title: "示例", Season: 1}); err != nil {
		return err
	}
	if s.LogLevel != "debug" && s.LogLevel != "info" && s.LogLevel != "warn" && s.LogLevel != "error" {
		s.LogLevel = "info"
	}
	if s.RenameMode != "pn" && s.RenameMode != "advance" && s.RenameMode != "custom" && s.RenameMode != "off" {
		s.RenameMode = "pn"
	}
	if s.RenameTemplate == "" {
		s.RenameTemplate = "${title} - S${seasonFormat}E${episodeFormat}"
	}
	if s.CompletedTemplate == "" {
		s.CompletedTemplate = "${title}"
	}
	if s.EmbyDelaySec < 0 {
		s.EmbyDelaySec = 0
	}
	if s.EmbyURL != "" && !strings.HasPrefix(s.EmbyURL, "http") {
		return fmt.Errorf("Emby 地址必须是 http/https")
	}
	if s.EmbyAPIKey != "" && s.EmbyAPIKey != "********" {
		enc, err := a.Cipher.Encrypt(s.EmbyAPIKey)
		if err != nil {
			return err
		}
		if err := a.DB.SetSetting("emby_api_key_enc", enc); err != nil {
			return err
		}
	}
	s.EmbyAPIKey = ""
	if err := a.DB.SaveSettings(s); err != nil {
		return err
	}
	a.limiterMu.Lock()
	a.limiter = newRateLimiter(s.TorrentRatePerMin)
	a.limiterMu.Unlock()
	a.Log.SetLevel(s.LogLevel)
	return nil
}

func (a *App) Templates() []pathrender.Preset {
	return pathrender.Presets
}

func (a *App) Status() map[string]any {
	settings := a.DB.Settings()
	return map[string]any{
		"app":           "番剧订阅",
		"appname":       "animerss",
		"version":       "0.5.1",
		"maintainer":    "Enfana5780",
		"license":       "MIT",
		"save_root_set": settings.SaveRoot != "",
		"save_root":     settings.SaveRoot,
		"subscriptions": a.DB.CountSubscriptions(),
		"downloads":     a.DB.CountDownloads(),
		"time":          util.NowString(),
		"tmdb_enabled":  false,
	}
}

func (a *App) SaveBackupExport() (map[string]any, error) {
	settings := a.DB.AllSettings()
	for _, k := range []string{"proxy_subscription", "proxy_secret", "admin_token", "bangumi_user_agent", "emby_api_key_enc"} {
		delete(settings, k)
	}
	delete(settings, "save_root")
	delete(settings, "movie_root")
	subs, _ := a.DB.ListSubscriptions()
	anime, _ := a.DB.ListAllAnime()
	dl, _ := a.DB.ListDownloaders()
	for i := range dl {
		dl[i].PasswordEnc = ""
		dl[i].HasPassword = false
	}
	src, _ := a.DB.ListSources()
	search, _ := a.DB.ListSearchSources()
	return map[string]any{
		"format":         "anime-rss-backup",
		"version":        1,
		"exported_at":    util.NowString(),
		"settings":       settings,
		"anime":          anime,
		"subscriptions":  subs,
		"downloaders":    dl,
		"sources":        src,
		"search_sources": search,
	}, nil
}

func (a *App) ImportBackup(data []byte) error {
	var payload struct {
		Format        string               `json:"format"`
		Version       int                  `json:"version"`
		Settings      map[string]string    `json:"settings"`
		Anime         []model.Anime        `json:"anime"`
		Subscriptions []model.Subscription `json:"subscriptions"`
		Downloaders   []model.Downloader   `json:"downloaders"`
		Sources       []model.Source       `json:"sources"`
		SearchSources []model.SearchSource `json:"search_sources"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return fmt.Errorf("备份文件格式无效")
	}
	if payload.Format != "anime-rss-backup" {
		return fmt.Errorf("不是番剧订阅的备份文件")
	}
	for k, v := range payload.Settings {
		if strings.Contains(k, "password") || strings.Contains(k, "secret") || strings.Contains(k, "subscription") {
			continue
		}
		if k == "save_root" || k == "movie_root" || k == "proxy_enabled" || k == "bangumi_user_agent" || k == "emby_api_key_enc" {
			continue
		}
		if k == "emby_url" && v != "" && !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") {
			continue
		}
		if k == "completed_root" && filepath.IsAbs(v) {
			if err := a.Paths.ValidateSaveRoot(v); err != nil {
				continue
			}
		}
		if err := a.DB.SetSetting(k, v); err != nil {
			return err
		}
	}
	idMap := map[int64]int64{}
	for i := range payload.Anime {
		in := payload.Anime[i]
		var existing *model.Anime
		if in.BGMSubjectID > 0 {
			if an, err := a.DB.GetAnimeByBGM(in.BGMSubjectID); err == nil {
				existing = an
			}
		}
		if existing == nil && in.MikanBangumiID > 0 {
			if an, err := a.DB.GetAnimeByMikan(in.MikanBangumiID); err == nil {
				existing = an
			}
		}
		if existing != nil {
			idMap[in.ID] = existing.ID
			continue
		}
		in.ID = 0
		in.CoverFile = ""
		if in.Status == "" {
			in.Status = "airing"
		}
		newID, err := a.DB.CreateAnime(&in)
		if err != nil {
			continue
		}
		idMap[payload.Anime[i].ID] = newID
	}
	downloaderIDs := map[int64]int64{}
	existingDL, err := a.DB.ListDownloaders()
	if err != nil {
		return err
	}
	for _, d := range payload.Downloaders {
		oldID := d.ID
		for _, prev := range existingDL {
			if prev.Kind == d.Kind && prev.URL == d.URL && prev.Username == d.Username && prev.Name == d.Name {
				downloaderIDs[oldID] = prev.ID
				break
			}
		}
		if downloaderIDs[oldID] != 0 {
			continue
		}
		d.ID = 0
		d.PasswordEnc = ""
		d.HasPassword = false
		d.IsDefault = false
		newID, err := a.DB.CreateDownloader(&d)
		if err != nil {
			return fmt.Errorf("导入下载器 %q 失败: %w", d.Name, err)
		}
		downloaderIDs[oldID] = newID
	}
	for _, src := range payload.Sources {
		if src.ID == "" {
			continue
		}
		if _, err := a.DB.GetSource(src.ID); err == nil {
			_ = a.DB.UpdateSource(src)
		}
	}
	if len(payload.SearchSources) > 0 {
		_ = a.DB.SaveSearchSources(payload.SearchSources)
	}
	now := util.NowString()
	for _, s := range payload.Subscriptions {
		n := s
		n.ID = 0
		if s.AnimeID != nil {
			if id, ok := idMap[*s.AnimeID]; ok {
				n.AnimeID = &id
			} else {
				n.AnimeID = nil
			}
		}
		n.CreatedAt = now
		if s.DownloaderID != nil {
			id, ok := downloaderIDs[*s.DownloaderID]
			if ok {
				n.DownloaderID = &id
			} else {
				n.DownloaderID = nil
				n.Enabled = false
			}
		}
		n.Filters.EpisodeOffsetAuto = valueOrStr(n.Filters.EpisodeOffsetAuto, "from_one")
		var anime *model.Anime
		if n.AnimeID != nil {
			anime, _ = a.DB.GetAnime(*n.AnimeID)
		}
		if existing, err := a.findDuplicate(anime, n.Mode, n.SourceID, n.Params, n.Subgroups); err == nil && existing != nil {
			a.Log.Infof("backup subscription %q already exists, skipped", s.Title)
			continue
		}
		newID, err := a.DB.CreateSubscription(&n)
		if err != nil {
			a.Log.Warnf("backup subscription %q: %v", s.Title, err)
			continue
		}
		if s.AnimeStatus == "archived" {
			n.ID = newID
			if err := a.DB.SetArchived(&n, true, now); err != nil {
				return err
			}
		}
		if s.Schedule != nil {
			sch := *s.Schedule
			sch.SubscriptionID = newID
			sch.NextPollAt = now
			sch.PauseUntil = ""
			sch.ConsecutiveFailures = 0
			sch.LastError = ""
			_ = a.DB.SaveSchedule(&sch)
		}
	}
	a.Log.Infof("backup imported: %d anime, %d subscriptions", len(idMap), len(payload.Subscriptions))
	return nil
}

func valueOrStr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
