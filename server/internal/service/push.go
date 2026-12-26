package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/downloader"
	"github.com/Enfana5780/anime-rss/internal/filter"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/pathrender"
	"github.com/Enfana5780/anime-rss/internal/titleparser"
	"github.com/Enfana5780/anime-rss/internal/util"
)

type FillEntry struct {
	Item     model.RSSItem `json:"item"`
	Action   string        `json:"action"`
	Reason   string        `json:"reason,omitempty"`
	Selected bool          `json:"selected"`
}

type FillPreview struct {
	Mode     string      `json:"mode"`
	Existing int         `json:"existing"`
	Total    int         `json:"total"`
	Missing  []int       `json:"missing"`
	Entries  []FillEntry `json:"entries"`
}

func (a *App) pushOne(ctx context.Context, sub *model.Subscription, anime *model.Anime, it *model.RSSItem) (*model.DownloadRecord, error) {
	downloaderID := (*int64)(nil)
	if sub != nil && sub.DownloaderID != nil {
		downloaderID = sub.DownloaderID
	}
	return a.pushOneWith(ctx, sub, anime, it, downloaderID, "")
}

func (a *App) pushOneWith(ctx context.Context, sub *model.Subscription, anime *model.Anime, it *model.RSSItem, downloaderID *int64, saveRootOverride string) (*model.DownloadRecord, error) {
	if it == nil {
		return nil, fmt.Errorf("条目为空")
	}
	settings := a.DB.Settings()
	if anime == nil && it.BangumiID != nil {
		anime, _ = a.DB.GetAnime(*it.BangumiID)
	}
	root := saveRootOverride
	if root == "" {
		root = settings.SaveRoot
		if sub != nil {
			if it.Kind == "movie" || it.Kind == "ova" {
				mr := sub.MovieRoot
				if mr == "" {
					mr = settings.MovieRoot
				}
				if mr == "" {
					mr = "剧场版"
				}
				if filepath.IsAbs(mr) {
					root = mr
				} else if full, err := pathrender.Resolve(settings.SaveRoot, mr); err == nil {
					root = full
				}
			}
		}
	}
	if strings.TrimSpace(root) == "" {
		rec := a.recordFor(sub, anime, it, "failed", "未设置保存根目录", "", nil, "", "请先在设置中选择保存根目录")
		return rec, fmt.Errorf("未设置保存根目录，请先在设置中完成目录授权与选择")
	}
	if err := a.Paths.ValidateSaveRoot(root); err != nil {
		rec := a.recordFor(sub, anime, it, "failed", err.Error(), "", nil, "", err.Error())
		return rec, err
	}
	template := settings.DefaultTemplate
	if sub != nil && strings.TrimSpace(sub.SaveTemplate) != "" {
		template = sub.SaveTemplate
	}
	parsed := titleparser.Parse(it.RawTitle)
	if it.Episode != nil {
		ep := *it.Episode
		parsed.Episode = &ep
	}
	if it.Version > 0 {
		parsed.Version = it.Version
	}
	if it.Season > 0 {
		parsed.Season = it.Season
	}
	if it.Kind != "" {
		parsed.Kind = it.Kind
	}
	if it.IsBatch {
		parsed.IsBatch = true
	}
	ctx2 := pathrender.Context{Title: it.RawTitle, Season: parsed.Season, Episode: parsed.Episode, Subgroup: parsed.Subgroup, Resolution: it.Resolution, IsBatch: it.IsBatch}
	if anime != nil {
		ctx2 = pathrender.ContextForAnime(anime, parsed)
	} else if sub != nil && sub.Title != "" {
		ctx2.Title = sub.Title
	}
	rel, err := pathrender.Render(template, ctx2)
	if err != nil {
		rec := a.recordFor(sub, anime, it, "failed", err.Error(), "", nil, "", err.Error())
		return rec, err
	}
	savePath, err := pathrender.Resolve(root, rel)
	if err != nil {
		rec := a.recordFor(sub, anime, it, "failed", err.Error(), "", nil, "", err.Error())
		return rec, err
	}
	if err := os.MkdirAll(savePath, 0o755); err != nil {
		rec := a.recordFor(sub, anime, it, "failed", "无法创建保存目录", savePath, nil, "", err.Error())
		return rec, err
	}
	// Global infohash dedupe only applies to manual pushes that are not tied
	// to a subscription. For a subscription we rely on its own download
	// records below, so removing/re-adding a subscription can fetch the same
	// torrent again.
	if sub == nil && it.InfoHash != "" && a.DB.ItemPushed(it.InfoHash) {
		rec := a.recordFor(sub, anime, it, "duplicate", "该 infohash 已推送", savePath, nil, "", "")
		return rec, nil
	}
	if sub != nil && sub.ID > 0 && it.InfoHash != "" && a.DB.HasDownload(sub.ID, it.InfoHash) {
		rec := a.recordFor(sub, anime, it, "duplicate", "该订阅已记录", savePath, nil, "", "")
		return rec, nil
	}
	var dl *model.Downloader
	if downloaderID != nil {
		dl, err = a.DB.GetDownloader(*downloaderID)
	} else {
		dl, err = a.DB.DefaultDownloader()
	}
	if err != nil || dl == nil {
		rec := a.recordFor(sub, anime, it, "failed", "未配置下载器", savePath, nil, "", "请先在下载器页面添加实例")
		return rec, fmt.Errorf("未配置可用的下载器")
	}
	if !dl.Enabled {
		rec := a.recordFor(sub, anime, it, "failed", "下载器已禁用", savePath, dl, "", "")
		return rec, fmt.Errorf("下载器 %s 已禁用", dl.Name)
	}
	password, _ := a.Cipher.Decrypt(dl.PasswordEnc)
	adapter := downloader.New(dl.Kind, dl.URL, dl.Username, password, 30*time.Second)
	if adapter == nil {
		rec := a.recordFor(sub, anime, it, "failed", "未知下载器类型", savePath, dl, "", "")
		return rec, fmt.Errorf("未知下载器类型")
	}
	var existing *model.DownloadRecord
	if sub != nil && it.InfoHash != "" {
		existing = a.findDownloadRecord(sub.ID, it.InfoHash)
	}
	if existing != nil && (existing.Status == "sent" || existing.Status == "completed") {
		return existing, nil
	}
	dueNow := existing != nil && existing.NotBefore != "" && existing.NotBefore <= util.NowString()
	if existing != nil && existing.NotBefore != "" && !dueNow {
		return existing, nil
	}
	if sub != nil && dl.DelaySeconds > 0 && !dueNow {
		rec := a.recordFor(sub, anime, it, "pending", fmt.Sprintf("延迟 %d 秒下载", dl.DelaySeconds), savePath, dl, "", "")
		_ = a.DB.SetRecordNotBefore(rec.ID, time.Now().In(util.CST).Add(time.Duration(dl.DelaySeconds)*time.Second).Format(time.RFC3339), rec.Reason)
		return rec, nil
	}
	if sub != nil && dl.MaxConcurrent > 0 {
		if capAdapter, ok := adapter.(downloader.CapacityAdapter); ok {
			if active, e := capAdapter.ActiveTasks(ctx); e == nil && active >= dl.MaxConcurrent {
				rec := a.recordFor(sub, anime, it, "pending", fmt.Sprintf("等待下载槽位（%d/%d）", active, dl.MaxConcurrent), savePath, dl, "", "")
				_ = a.DB.SetRecordNotBefore(rec.ID, time.Now().In(util.CST).Add(2*time.Minute).Format(time.RFC3339), rec.Reason)
				return rec, nil
			}
		}
	}
	if _, err := adapter.Test(ctx); err != nil {
		r := a.recordFor(sub, anime, it, "failed", "下载器连接失败", savePath, dl, "", err.Error())
		a.noteDownloaderError(dl, anime, sub, it, err)
		return r, fmt.Errorf("下载器连接失败：%w", err)
	}
	if it.InfoHash != "" {
		if exists, e := adapter.Exists(ctx, it.InfoHash); e == nil && exists {
			r := a.recordFor(sub, anime, it, "duplicate", "下载器中已存在该任务", savePath, dl, it.InfoHash, "")
			return r, nil
		}
	}
	srcAdapter, err := a.Adapter(it.SourceID)
	if err != nil {
		r := a.recordFor(sub, anime, it, "failed", "订阅源不可用", savePath, dl, "", err.Error())
		return r, err
	}
	if err := a.rateLimiter().Wait(ctx); err != nil {
		return nil, err
	}
	torrentArg := it.TorrentURL
	if torrentArg == "" && it.SourceID == "mikan" {
		torrentArg = it.InfoHash
	}
	torrent, err := srcAdapter.ResolveTorrent(ctx, torrentArg)
	if err != nil {
		r := a.recordFor(sub, anime, it, "failed", "种子下载失败", savePath, dl, "", err.Error())
		return r, err
	}
	opts := downloader.AddOptions{
		InfoHash: it.InfoHash, SavePath: mapMount(savePath, settings.SaveRoot, dl.SaveRoot), Category: "AnimeRSS",
		Tags: append([]string{"AnimeRSS"}, it.SourceID), FirstPriority: dl.FirstPriority,
	}
	remote, err := adapter.AddTorrent(ctx, torrent, opts)
	if err != nil {
		r := a.recordFor(sub, anime, it, "failed", "推送失败", savePath, dl, "", err.Error())
		a.notePushError(dl, anime, sub, it, err)
		return r, err
	}
	recID := a.recordIDFor(sub, anime, it, "sent", "", savePath, dl, remote, "", false)
	r, _ := a.DB.GetDownloadRecord(recID)
	if r == nil {
		r = &model.DownloadRecord{ID: recID, Status: "sent", SavePath: savePath}
	}
	go a.notifyDownloadStarted(r, anime, sub, it, dl)
	return r, nil
}

func (a *App) findDownloadRecord(subID int64, infohash string) *model.DownloadRecord {
	var id int64
	if err := a.DB.SQL.QueryRow(`SELECT id FROM download_records WHERE subscription_id=? AND infohash=? ORDER BY id DESC LIMIT 1`, subID, infohash).Scan(&id); err != nil {
		return nil
	}
	rec, _ := a.DB.GetDownloadRecord(id)
	return rec
}

func notifyRecordData(anime *model.Anime, sub *model.Subscription, it *model.RSSItem) (string, int, float64, bool, string) {
	title := ""
	if anime != nil {
		title = anime.TitleCN
		if title == "" {
			title = anime.Title
		}
		if title == "" {
			title = anime.TitleJP
		}
	}
	if title == "" && sub != nil {
		title = sub.Title
	}
	season := 1
	ep := 0.0
	set := false
	subgroup := ""
	if it != nil {
		p := titleparser.Parse(it.RawTitle)
		season = p.Season
		subgroup = p.Subgroup
		if it.Episode != nil {
			ep = *it.Episode
			set = true
		} else if p.Episode != nil {
			ep = *p.Episode
			set = true
		}
	}
	return title, season, ep, set, subgroup
}

func (a *App) notifyDownloadStarted(rec *model.DownloadRecord, anime *model.Anime, sub *model.Subscription, it *model.RSSItem, dl *model.Downloader) {
	title, season, ep, set, subgroup := notifyRecordData(anime, sub, it)
	a.Notify("download_started", NotifyData{
		Title: title, Season: season, Episode: ep, EpisodeSet: set, Subgroup: subgroup,
		Text: it.RawTitle, Downloader: dl.Name, SubscriptionID: rec.SubscriptionID,
	})
}

func (a *App) noteDownloaderError(dl *model.Downloader, anime *model.Anime, sub *model.Subscription, it *model.RSSItem, err error) {
	title, season, ep, set, subgroup := notifyRecordData(anime, sub, it)
	go a.Notify("downloader_error", NotifyData{
		Title: title, Season: season, Episode: ep, EpisodeSet: set, Subgroup: subgroup,
		Text: err.Error(), Downloader: dl.Name, Error: err.Error(), SubscriptionID: subIDPtr(sub),
	})
}

func (a *App) notePushError(dl *model.Downloader, anime *model.Anime, sub *model.Subscription, it *model.RSSItem, err error) {
	title, season, ep, set, subgroup := notifyRecordData(anime, sub, it)
	go a.Notify("error", NotifyData{
		Title: title, Season: season, Episode: ep, EpisodeSet: set, Subgroup: subgroup,
		Text: err.Error(), Downloader: dl.Name, Error: err.Error(), SubscriptionID: subIDPtr(sub),
	})
}

func subIDPtr(sub *model.Subscription) *int64 {
	if sub == nil {
		return nil
	}
	id := sub.ID
	return &id
}

// recordFor creates or updates a download record and returns its current state.
func (a *App) recordFor(sub *model.Subscription, anime *model.Anime, it *model.RSSItem, status, reason, savePath string, dl *model.Downloader, remoteID, errMsg string) *model.DownloadRecord {
	rec := &model.DownloadRecord{
		Status: status, Reason: reason, SavePath: savePath, InfoHash: it.InfoHash,
		SourceID: it.SourceID, Episode: it.Episode, Error: errMsg, RemoteID: remoteID,
	}
	if sub != nil {
		id := sub.ID
		rec.SubscriptionID = &id
	}
	if anime != nil && anime.ID > 0 {
		id := anime.ID
		rec.AnimeID = &id
	}
	if it.ID > 0 {
		id := it.ID
		rec.RSSItemID = &id
	}
	if dl != nil {
		id := dl.ID
		rec.DownloaderID = &id
	}
	if it.InfoHash != "" && sub != nil {
		var existing int64
		if err := a.DB.SQL.QueryRow(`SELECT id FROM download_records WHERE subscription_id=? AND infohash=?`, sub.ID, it.InfoHash).Scan(&existing); err == nil {
			rec.ID = existing
			_ = a.DB.UpdateDownloadRecord(rec)
			_ = a.DB.SQL.QueryRow(`SELECT created_at FROM download_records WHERE id=?`, existing).Scan(&rec.CreatedAt)
			rec.UpdatedAt = util.NowString()
			return rec
		}
	}
	id, err := a.DB.CreateDownloadRecord(rec)
	if err == nil {
		rec.ID = id
	}
	rec.CreatedAt = util.NowString()
	rec.UpdatedAt = rec.CreatedAt
	return rec
}

func (a *App) recordIDFor(sub *model.Subscription, anime *model.Anime, it *model.RSSItem, status, reason, savePath string, dl *model.Downloader, remoteID, errMsg string, createOnly bool) int64 {
	r := a.recordFor(sub, anime, it, status, reason, savePath, dl, remoteID, errMsg)
	return r.ID
}

func (a *App) existingEpisodes(sub *model.Subscription, anime *model.Anime) map[int]bool {
	return a.existingEpisodesFromLocal(sub, anime, a.localEpisodeSet(sub, anime))
}

func (a *App) existingEpisodesFromLocal(sub *model.Subscription, anime *model.Anime, local map[int]bool) map[int]bool {
	existing := map[int]bool{}
	offset := 0
	if sub != nil {
		offset = sub.Filters.EpisodeOffset
		for ep := range a.DB.DownloadedEpisodes(sub.ID) {
			existing[normalizeEpisode(ep, offset)] = true
		}
	}
	for ep := range local {
		existing[normalizeEpisode(ep, offset)] = true
	}
	// Deleted subscriptions may have used absolute numbering (e.g. 25..31).
	// Never union their records with the current library. A verified prior
	// finale can restore an empty archive, never suppress an active download.
	if len(existing) == 0 && sub != nil && anime != nil && anime.Status == "archived" && anime.TotalEpisodes > 0 {
		if completed, ready, err := a.DB.CompletedSeason(sub.ID, anime.TotalEpisodes); err == nil && ready {
			for ep := range completed {
				if ep <= anime.TotalEpisodes {
					existing[ep] = true
				}
			}
		}
	}
	return existing
}

func normalizeEpisode(ep, offset int) int {
	if ep > 0 && offset > 0 && ep > offset {
		return ep - offset
	}
	return ep
}

func (a *App) localEpisodeSet(sub *model.Subscription, anime *model.Anime) map[int]bool {
	if sub != nil && sub.ID > 0 {
		a.localMu.Lock()
		if entry, ok := a.localCache[sub.ID]; ok && time.Since(entry.At) < 15*time.Second {
			out := make(map[int]bool, len(entry.Episodes))
			for ep := range entry.Episodes {
				out[ep] = true
			}
			a.localMu.Unlock()
			return out
		}
		a.localMu.Unlock()
	}
	existing := map[int]bool{}
	full, ok := a.subscriptionFolder(sub, anime)
	if !ok {
		return existing
	}
	baseDepth := strings.Count(full, string(filepath.Separator))
	_ = filepath.WalkDir(full, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if strings.Count(path, string(filepath.Separator))-baseDepth >= 3 {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if strings.HasSuffix(name, ".part") || strings.HasSuffix(name, ".!qB") || strings.HasSuffix(name, ".aria2") {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		switch ext {
		case ".mkv", ".mp4", ".ts", ".avi", ".wmv", ".flv", ".mov", ".m4v", ".webm", ".rmvb":
		default:
			return nil
		}
		p := titleparser.Parse(strings.TrimSuffix(name, ext))
		if p.Episode != nil {
			ep := int(*p.Episode)
			if ep > 0 {
				existing[ep] = true
			}
		}
		return nil
	})
	if sub != nil && sub.ID > 0 {
		copySet := make(map[int]bool, len(existing))
		for ep := range existing {
			copySet[ep] = true
		}
		a.localMu.Lock()
		if a.localCache == nil {
			a.localCache = map[int64]localCacheEntry{}
		}
		a.localCache[sub.ID] = localCacheEntry{At: time.Now(), Episodes: copySet}
		a.localMu.Unlock()
	}
	return existing
}

func (a *App) subscriptionFolder(sub *model.Subscription, anime *model.Anime) (string, bool) {
	root := a.DB.GetSetting("save_root")
	template := a.DB.GetSetting("default_template")
	title := ""
	isMovie := anime != nil && (anime.Kind == "movie" || anime.Kind == "ova")
	if isMovie {
		mr := a.DB.GetSetting("movie_root")
		if mr == "" {
			mr = "剧场版"
		}
		if filepath.IsAbs(mr) {
			root = mr
		} else if full, err := pathrender.Resolve(root, mr); err == nil {
			root = full
		}
	}
	if sub != nil {
		if sub.SaveTemplate != "" {
			template = sub.SaveTemplate
		}
		title = sub.Title
	}
	if anime != nil && anime.Title != "" {
		title = anime.Title
		if anime.TitleCN != "" {
			title = anime.TitleCN
		}
	}
	if root == "" || template == "" {
		return "", false
	}
	ctx := pathrender.Context{Title: title, Season: 1}
	if anime != nil {
		ctx = pathrender.ContextForAnime(anime, titleparser.Parse(title))
	}
	rel, err := pathrender.Render(template, ctx)
	if err != nil {
		return "", false
	}
	full, err := pathrender.Resolve(root, rel)
	if err != nil {
		return "", false
	}
	return full, true
}

func (a *App) PushItems(ctx context.Context, ids []int64, subID *int64, downloaderID *int64) ([]model.DownloadRecord, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("请选择要推送的条目")
	}
	var sub *model.Subscription
	if subID != nil && *subID > 0 {
		sub, _ = a.DB.GetSubscription(*subID)
	}
	var out []model.DownloadRecord
	var lastErr error
	for _, id := range ids {
		it, err := a.DB.GetRSSItem(id)
		if err != nil {
			lastErr = err
			continue
		}
		var anime *model.Anime
		if it.BangumiID != nil {
			anime, _ = a.DB.GetAnime(*it.BangumiID)
		}
		if sub == nil && anime == nil {
			lastErr = fmt.Errorf("条目缺少番组信息")
			continue
		}
		if sub != nil {
			adjusted := applyEpisodeOffset(*it, sub.Filters)
			it = &adjusted
		}
		rec, err := a.pushOneWith(ctx, sub, anime, it, downloaderID, "")
		if rec != nil {
			out = append(out, *rec)
		}
		if err != nil {
			lastErr = err
		}
	}
	return out, lastErr
}

func (a *App) FillPreview(ctx context.Context, subID int64, mode string) (*FillPreview, error) {
	sub, err := a.DB.GetSubscription(subID)
	if err != nil {
		return nil, err
	}
	anime, _ := func() (*model.Anime, error) {
		if sub.AnimeID != nil {
			return a.DB.GetAnime(*sub.AnimeID)
		}
		return nil, nil
	}()
	items, err := a.fetchFeeds(ctx, sub, anime, true, nil, db.Baseline{})
	if err != nil {
		return nil, err
	}
	if anime != nil {
		if off, changed := a.ensureEpisodeOffset(sub, anime, items); changed {
			sub.Filters.EpisodeOffset = off
			_ = a.DB.UpdateSubscriptionFilters(sub.ID, sub.Filters)
		}
	}
	for i := range items {
		it := &items[i]
		sid := sub.ID
		it.SubscriptionID = &sid
		if sub.AnimeID != nil {
			it.BangumiID = sub.AnimeID
		}
		if id, _, err := a.DB.UpsertRSSItem(it); err == nil {
			it.ID = id
		}
	}
	for i := range items {
		items[i] = applyEpisodeOffset(items[i], sub.Filters)
	}
	return a.buildFillPreview(sub, anime, items, mode), nil
}

func (a *App) buildFillPreview(sub *model.Subscription, anime *model.Anime, items []model.RSSItem, mode string) *FillPreview {
	if mode == "" {
		mode = "missing"
	}
	existing := a.existingEpisodes(sub, anime)
	var passed []model.RSSItem
	for i := range items {
		it := &items[i]
		if anime != nil && sub.Mode == "bangumi_subgroup" && !itemMatchesAnime(it, anime) {
			continue
		}
		res := filter.Apply(sub.Filters, filter.Input{Item: it, SubgroupNames: subgroupNames(*it), AllowedSubgroups: subgroupKeys(sub)})
		if res.Pass {
			passed = append(passed, *it)
		} else {
			_ = res
		}
	}
	ranks := map[string]int{}
	for i, sg := range sub.Subgroups {
		ranks[sg.SubgroupKey] = i
		if sg.Name != "" {
			ranks[sg.Name] = i
		}
	}
	priority := map[int64]int{}
	for _, it := range passed {
		priority[it.ID] = filter.SortByPriority(subgroupNames(it), ranks)
	}
	chosen := chooseBest(passed, priority)
	sort.SliceStable(chosen, func(i, j int) bool { return episodeOf(chosen[i]) < episodeOf(chosen[j]) })
	latest := 0.0
	for _, it := range chosen {
		if e := episodeOf(it); e > latest {
			latest = e
		}
	}
	total := a.knownMaxEpisode(sub, anime, existing)
	if total == 0 {
		total = int(latest)
	}
	preview := &FillPreview{Mode: mode, Existing: availableEpisodeCount(existing, total), Total: total, Entries: []FillEntry{}}
	for i := 1; i <= total; i++ {
		if !existing[i] {
			preview.Missing = append(preview.Missing, i)
		}
	}
	for _, it := range chosen {
		action := "download"
		reason := ""
		selected := false
		if it.Episode != nil {
			ep := int(*it.Episode)
			switch mode {
			case "latest":
				if *it.Episode < latest {
					action = "skip"
					reason = "不是最新集"
				} else if existing[ep] {
					action = "skip"
					reason = "已有该集"
				} else {
					selected = true
				}
			case "missing":
				if existing[ep] {
					action = "skip"
					reason = "已有该集"
				} else {
					selected = true
				}
			case "all":
				if existing[ep] {
					action = "skip"
					reason = "已有该集"
				} else {
					selected = true
				}
			default:
				selected = true
			}
		} else if it.Episode == nil && !it.IsBatch {
			selected = !a.DB.ItemPushed(it.InfoHash)
			if !selected {
				action, reason = "skip", "已推送"
			}
		}
		if it.IsBatch {
			selected = mode == "all" && sub.Filters.AllowBatch && !a.DB.HasDownload(sub.ID, it.InfoHash)
			if !selected {
				action = "skip"
				reason = "合集仅在允许合集并选择全部时补齐"
			}
		}
		preview.Entries = append(preview.Entries, FillEntry{Item: it, Action: action, Reason: reason, Selected: selected && action == "download"})
	}
	return preview
}

func subgroupKeys(sub *model.Subscription) []string {
	var out []string
	for _, sg := range sub.Subgroups {
		out = append(out, sg.SubgroupKey)
	}
	return out
}

func (a *App) Fill(ctx context.Context, subID int64, mode string, itemIDs []int64) ([]model.DownloadRecord, error) {
	return a.FillWithTrigger(ctx, subID, mode, itemIDs, "manual_fill")
}

func (a *App) FillWithTrigger(ctx context.Context, subID int64, mode string, itemIDs []int64, trigger string) (out []model.DownloadRecord, err error) {
	started := time.Now()
	sub, _ := a.DB.GetSubscription(subID)
	a.localMu.Lock()
	delete(a.localCache, subID)
	a.localMu.Unlock()
	defer func() { a.recordFillLog(sub, trigger, started, out, err) }()
	preview, err := a.FillPreview(ctx, subID, mode)
	if err != nil {
		return nil, err
	}
	if sub == nil {
		return nil, fmt.Errorf("订阅不存在")
	}
	anime, _ := func() (*model.Anime, error) {
		if sub.AnimeID != nil {
			return a.DB.GetAnime(*sub.AnimeID)
		}
		return nil, nil
	}()
	want := map[int64]bool{}
	for _, id := range itemIDs {
		want[id] = true
	}
	var lastErr error
	for _, entry := range preview.Entries {
		if entry.Action != "download" {
			continue
		}
		if len(want) > 0 && !want[entry.Item.ID] {
			continue
		}
		if len(want) == 0 && !entry.Selected {
			continue
		}
		it := entry.Item
		rec, pushErr := a.pushOne(ctx, sub, anime, &it)
		if rec != nil {
			out = append(out, *rec)
		}
		if pushErr != nil {
			lastErr = pushErr
		}
	}
	return out, lastErr
}

func (a *App) RetryDownload(ctx context.Context, recordID int64) (*model.DownloadRecord, error) {
	rec, err := a.DB.GetDownloadRecord(recordID)
	if err != nil {
		return nil, err
	}
	if rec.Status == "sent" || rec.Status == "completed" {
		return rec, fmt.Errorf("该记录已成功")
	}
	if rec.RSSItemID == nil {
		return rec, fmt.Errorf("记录缺少 RSS 条目")
	}
	it, err := a.DB.GetRSSItem(*rec.RSSItemID)
	if err != nil {
		return rec, fmt.Errorf("RSS 条目已清理，无法重试")
	}
	var sub *model.Subscription
	if rec.SubscriptionID != nil {
		sub, _ = a.DB.GetSubscription(*rec.SubscriptionID)
	}
	var anime *model.Anime
	if rec.AnimeID != nil {
		anime, _ = a.DB.GetAnime(*rec.AnimeID)
	}
	var dl *int64
	if rec.DownloaderID != nil {
		dl = rec.DownloaderID
	}
	if sub != nil {
		adjusted := applyEpisodeOffset(*it, sub.Filters)
		it = &adjusted
	}
	return a.pushOneWith(ctx, sub, anime, it, dl, "")
}
