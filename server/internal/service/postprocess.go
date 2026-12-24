package service

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Enfana5780/anime-rss/internal/downloader"
	"github.com/Enfana5780/anime-rss/internal/httpclient"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/pathrender"
	"github.com/Enfana5780/anime-rss/internal/titleparser"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func (a *App) completionLoop() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	time.Sleep(8 * time.Second)
	for {
		select {
		case <-a.stopCh:
			return
		case <-ticker.C:
			a.checkCompletions()
			a.dispatchPending()
		}
	}
}

func (a *App) checkCompletions() {
	if !a.completionMu.TryLock() {
		return
	}
	defer a.completionMu.Unlock()
	const batchSize = 200
	records, err := a.DB.ListSentRecordsBefore(batchSize, a.completionBefore)
	if err != nil {
		return
	}
	if len(records) == 0 && a.completionBefore != 0 {
		records, err = a.DB.ListSentRecordsBefore(batchSize, 0)
		if err != nil {
			return
		}
	}
	a.completionBefore = 0
	if len(records) == batchSize {
		a.completionBefore = records[len(records)-1].ID
	}
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, rec := range records {
		wg.Add(1)
		sem <- struct{}{}
		go func(rec model.DownloadRecord) {
			defer wg.Done()
			defer func() { <-sem }()
			a.checkCompletionRecord(rec)
		}(rec)
	}
	wg.Wait()
}

func (a *App) checkCompletionRecord(rec model.DownloadRecord) {
	if rec.DownloaderID == nil {
		return
	}
	dl, err := a.DB.GetDownloader(*rec.DownloaderID)
	if err != nil {
		return
	}
	password, _ := a.Cipher.Decrypt(dl.PasswordEnc)
	adapter := downloader.New(dl.Kind, dl.URL, dl.Username, password, 20*time.Second)
	sa, ok := adapter.(downloader.StatusAdapter)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	st, err := sa.Status(ctx, rec.RemoteID, rec.InfoHash)
	cancel()
	if err != nil {
		a.DB.UpdateDownloaderLastError(dl.ID, err.Error())
		a.notifyDownloaderError(dl, err)
		return
	}
	if !st.Completed {
		return
	}
	st.ContentPath = mapMount(st.ContentPath, dl.SaveRoot, a.DB.GetSetting("save_root"))
	if err := a.DB.MarkDownloadCompleted(rec.ID, st.ContentPath); err != nil {
		return
	}
	updated, err := a.DB.GetDownloadRecord(rec.ID)
	if err != nil {
		return
	}
	go func() {
		a.processCompleted(updated, st)
		if updated.AnimeID != nil {
			a.checkAnimeCompletion(*updated.AnimeID)
		}
	}()
}

func (a *App) dispatchPending() {
	records, err := a.DB.ListPendingForDispatch(time.Now().In(util.CST).Format(time.RFC3339), 20)
	if err != nil {
		return
	}
	for i := range records {
		rec := records[i]
		if rec.RSSItemID == nil {
			continue
		}
		item, err := a.DB.GetRSSItem(*rec.RSSItemID)
		if err != nil {
			continue
		}
		var sub *model.Subscription
		if rec.SubscriptionID != nil {
			sub, _ = a.DB.GetSubscription(*rec.SubscriptionID)
		}
		var anime *model.Anime
		if rec.AnimeID != nil {
			anime, _ = a.DB.GetAnime(*rec.AnimeID)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		if sub != nil {
			if !sub.Enabled || sub.AnimeStatus == "archived" {
				cancel()
				continue
			}
			adjusted := applyEpisodeOffset(*item, sub.Filters)
			item = &adjusted
		}
		_, err = a.pushOneWith(ctx, sub, anime, item, rec.DownloaderID, "")
		cancel()
		if err != nil {
			// Keep the pending record for the next cycle, but do not spin.
			_ = a.DB.SetRecordNotBefore(rec.ID, time.Now().In(util.CST).Add(2*time.Minute).Format(time.RFC3339), err.Error())
		}
	}
}

func (a *App) processCompleted(rec *model.DownloadRecord, st *downloader.TaskStatus) {
	if rec == nil {
		return
	}
	settings := a.DB.Settings()
	var sub *model.Subscription
	if rec.SubscriptionID != nil {
		sub, _ = a.DB.GetSubscription(*rec.SubscriptionID)
	}
	var anime *model.Anime
	if rec.AnimeID != nil {
		anime, _ = a.DB.GetAnime(*rec.AnimeID)
	}
	var item *model.RSSItem
	if rec.RSSItemID != nil {
		item, _ = a.DB.GetRSSItem(*rec.RSSItemID)
	}
	if sub != nil && !sub.NotifyEnabled {
		_ = a.DB.SetPostprocessStatus(rec.ID, "skipped", "订阅通知/后处理已关闭")
		return
	}
	errorText := ""
	statusText := "done"
	if settings.PostProcessEnabled && st.ContentPath != "" {
		if err := a.renameCompleted(rec, st, sub, anime, item); err != nil {
			statusText = "failed"
			errorText = err.Error()
			a.Log.Warnf("postprocess rename record %d: %v", rec.ID, err)
		}
		if settings.EmbyURL != "" {
			if err := a.refreshEmby(settings); err != nil {
				statusText = "failed"
				errorText = strings.TrimSpace(errorText + " emby: " + err.Error())
				a.Log.Warnf("emby refresh: %v", err)
			}
		}
	}
	_ = a.DB.SetPostprocessStatus(rec.ID, statusText, errorText)
	if rec.DownloaderID != nil {
		if dl, err := a.DB.GetDownloader(*rec.DownloaderID); err == nil && dl.AutoDeleteCompleted && statusText != "failed" {
			password, _ := a.Cipher.Decrypt(dl.PasswordEnc)
			adapter := downloader.New(dl.Kind, dl.URL, dl.Username, password, 20*time.Second)
			if sa, ok := adapter.(downloader.StatusAdapter); ok {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				if err := sa.RemoveTask(ctx, rec.RemoteID, rec.InfoHash, false); err != nil {
					_ = a.DB.SetPostprocessStatus(rec.ID, "failed", "清理下载器任务失败："+err.Error())
				}
				cancel()
			}
		}
	}
	title := ""
	subgroup := ""
	season := 1
	episode := 0.0
	set := false
	if anime != nil {
		title = anime.TitleCN
		if title == "" {
			title = anime.Title
		}
		if title == "" {
			title = anime.TitleJP
		}
	}
	if sub != nil && title == "" {
		title = sub.Title
	}
	if title == "" {
		title = st.Name
	}
	if title == "" && item != nil {
		title = item.RawTitle
	}
	if title == "" {
		title = filepath.Base(rec.SavePath)
	}
	if item != nil {
		p := titleparser.Parse(item.RawTitle)
		subgroup = p.Subgroup
		season = p.Season
	}
	if rec.Episode != nil {
		episode = *rec.Episode
		set = true
	}
	text := rec.SavePath
	if st.ContentPath != "" {
		text = st.ContentPath
	}
	dlName := ""
	if rec.DownloaderID != nil {
		if dl, err := a.DB.GetDownloader(*rec.DownloaderID); err == nil {
			dlName = dl.Name
		}
	}
	go a.Notify("download_completed", NotifyData{
		Title: title, Season: season, Episode: episode, EpisodeSet: set,
		Subgroup: subgroup, Text: text, Downloader: dlName,
		SubscriptionID: rec.SubscriptionID,
	})
}

func (a *App) renameCompleted(rec *model.DownloadRecord, st *downloader.TaskStatus, sub *model.Subscription, anime *model.Anime, item *model.RSSItem) error {
	if anime == nil && sub == nil {
		// Manual collection import without a linked anime: keep the original
		// torrent file names rather than guessing a show title.
		return nil
	}
	settings := a.DB.Settings()
	mode := settings.RenameMode
	if mode == "" || mode == "off" {
		return nil
	}
	tpl := settings.RenameTemplate
	switch mode {
	case "pn":
		tpl = "${title} - S${seasonFormat}E${episodeFormat}"
	case "advance":
		tpl = "${title} S${seasonFormat}E${episodeFormat} ${resolution} ${codec} [${subgroup}]"
	case "custom":
		if strings.TrimSpace(tpl) == "" {
			return fmt.Errorf("自定义重命名模板为空")
		}
	default:
		return nil
	}
	path := st.ContentPath
	if path == "" {
		return nil
	}
	if rec.SavePath != "" && !withinDownload(path, rec.SavePath) {
		return fmt.Errorf("未找到下载文件，或路径超出本次保存目录，已跳过重命名")
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("读取完成路径失败: %w", err)
	}
	dir := path
	videos := []string{}
	if info.IsDir() {
		dir = path
		_ = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if isVideoExt(filepath.Ext(p)) {
				videos = append(videos, p)
			}
			return nil
		})
	} else if isVideoExt(filepath.Ext(path)) {
		dir = filepath.Dir(path)
		videos = append(videos, path)
	}
	if len(videos) == 0 {
		return nil
	}
	sort.Strings(videos)
	parsedCache := map[string]titleparser.Parsed{}
	for _, video := range videos {
		p := titleparser.Parse(strings.TrimSuffix(filepath.Base(video), filepath.Ext(video)))
		parsedCache[video] = p
		if rec.Episode != nil && p.Episode != nil {
			fileEp := *p.Episode
			recEp := *rec.Episode
			if sub != nil && sub.Filters.EpisodeOffset > 0 {
				offset := float64(sub.Filters.EpisodeOffset)
				if fileEp > offset {
					fileEp -= offset
				}
				if recEp > offset {
					recEp -= offset
				}
			}
			if fileEp != recEp {
				continue
			}
		}
		ctx := pathrender.Context{Title: "", Season: p.Season, Episode: p.Episode, Subgroup: p.Subgroup, Resolution: p.Resolution, Codec: p.Codec, IsBatch: p.IsBatch}
		if anime != nil {
			ctx = pathrender.ContextForAnime(anime, p)
		} else if sub != nil {
			ctx.Title = sub.Title
		}
		if rec.Episode != nil {
			ep := *rec.Episode
			ctx.Episode = &ep
			ctx.IsBatch = false
		}
		rendered, err := pathrender.Render(tpl, ctx)
		if err != nil {
			return err
		}
		name := strings.ReplaceAll(rendered, "/", " ")
		name = pathrender.CleanSegment(name)
		if name == "" {
			continue
		}
		ext := filepath.Ext(video)
		if !strings.HasSuffix(strings.ToLower(name), strings.ToLower(ext)) {
			name += ext
		}
		target := filepath.Join(dir, name)
		if target == video {
			continue
		}
		if _, err := os.Stat(target); err == nil {
			if !settings.AutoReplace {
				return fmt.Errorf("目标文件已存在: %s", target)
			}
			if err := os.Remove(target); err != nil {
				return fmt.Errorf("删除旧版本失败: %w", err)
			}
		}
		oldStem := strings.TrimSuffix(filepath.Base(video), ext)
		newStem := strings.TrimSuffix(filepath.Base(target), ext)
		entries, _ := os.ReadDir(dir)
		if err := os.Rename(video, target); err != nil {
			return err
		}
		for _, e := range entries {
			n := e.Name()
			if e.IsDir() || n == filepath.Base(video) {
				continue
			}
			if strings.HasPrefix(n, oldStem) {
				suffix := strings.TrimPrefix(n, oldStem)
				newName := pathrender.CleanSegment(newStem + suffix)
				if newName == n {
					continue
				}
				if _, err := os.Stat(filepath.Join(dir, newName)); err == nil {
					continue
				}
				_ = os.Rename(filepath.Join(dir, n), filepath.Join(dir, newName))
			}
		}
	}
	return nil
}

func isVideoExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".mkv", ".mp4", ".ts", ".avi", ".wmv", ".flv", ".mov", ".m4v", ".webm", ".rmvb":
		return true
	}
	return false
}

func (a *App) refreshEmby(settings model.Settings) error {
	rawURL := strings.TrimRight(settings.EmbyURL, "/")
	if rawURL == "" {
		return nil
	}
	key := ""
	if enc := a.DB.GetSetting("emby_api_key_enc"); enc != "" {
		if p, err := a.Cipher.Decrypt(enc); err == nil {
			key = p
		}
	}
	if key == "" {
		return fmt.Errorf("Emby API Key 未配置")
	}
	if settings.EmbyDelaySec > 0 {
		time.Sleep(time.Duration(settings.EmbyDelaySec) * time.Second)
	}
	base := rawURL
	if strings.HasSuffix(base, "/emby") {
		base = strings.TrimSuffix(base, "/emby")
	}
	headers := map[string]string{"X-Emby-Token": key, "Content-Type": "application/json"}
	ids := strings.TrimSpace(settings.EmbyLibraryIDs)
	if ids != "" {
		for _, id := range strings.Split(ids, ",") {
			id = strings.TrimSpace(id)
			if id == "" {
				continue
			}
			endpoint := base + "/emby/Items/" + url.PathEscape(id) + "/Refresh?Recursive=true"
			if _, err := a.Client.Do(context.Background(), endpoint, httpclient.RequestOptions{
				SourceID: "emby", ProxyMode: "direct", Method: "POST", Headers: headers, Body: []byte("{}"), Timeout: 30 * time.Second,
			}); err != nil {
				return err
			}
		}
		return nil
	}
	endpoint := base + "/emby/Library/Refresh"
	_, err := a.Client.Do(context.Background(), endpoint, httpclient.RequestOptions{
		SourceID: "emby", ProxyMode: "direct", Method: "POST", Headers: headers, Body: []byte("{}"), Timeout: 30 * time.Second,
	})
	return err

}

func (a *App) migrateFinished(sub *model.Subscription, anime *model.Anime) {
	settings := a.DB.Settings()
	if sub == nil || anime == nil {
		return
	}
	root := settings.SaveRoot
	if root == "" {
		return
	}
	tpl := sub.SaveTemplate
	if tpl == "" {
		tpl = settings.DefaultTemplate
	}
	ctx := pathrender.ContextForAnime(anime, titleparser.Parse(anime.TitleCN))
	rel, err := pathrender.Render(tpl, ctx)
	if err != nil {
		return
	}
	src, err := pathrender.Resolve(root, rel)
	if err != nil {
		return
	}
	completedRoot := settings.CompletedRoot
	if completedRoot == "" {
		completedRoot = filepath.Join(root, "已完结")
	}
	if !filepath.IsAbs(completedRoot) {
		completedRoot, err = pathrender.Resolve(root, completedRoot)
		if err != nil {
			return
		}
	}
	ctpl := settings.CompletedTemplate
	if ctpl == "" {
		ctpl = "${title}"
	}
	crel, err := pathrender.Render(ctpl, ctx)
	if err != nil {
		return
	}
	dst, err := pathrender.Resolve(completedRoot, crel)
	if err != nil {
		return
	}
	if src == dst {
		return
	}
	if _, err := os.Stat(src); err != nil {
		return
	}
	if _, err := os.Stat(dst); err == nil {
		a.Log.Warnf("completed migration target exists: %s", dst)
		return
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return
	}
	if err := os.Rename(src, dst); err != nil {
		a.Log.Warnf("completed migration failed %s -> %s: %v", src, dst, err)
		return
	}
	a.Log.Infof("completed migration %s -> %s", src, dst)
}

func (a *App) notifyDownloaderError(dl *model.Downloader, err error) {
	a.downloaderErrMu.Lock()
	last := a.downloaderErrAt[dl.ID]
	if time.Since(last) < 10*time.Minute {
		a.downloaderErrMu.Unlock()
		return
	}
	a.downloaderErrAt[dl.ID] = time.Now()
	a.downloaderErrMu.Unlock()
	go a.Notify("downloader_error", NotifyData{
		Title: dl.Name, Downloader: dl.Name, Text: err.Error(), Error: err.Error(),
	})
}
