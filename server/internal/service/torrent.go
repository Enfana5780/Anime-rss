package service

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/downloader"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/pathrender"
	"github.com/Enfana5780/anime-rss/internal/titleparser"
	"github.com/Enfana5780/anime-rss/internal/torrent"
)

func (a *App) InspectTorrent(data []byte) (*torrent.Info, error) {
	return torrent.Inspect(data)
}

func collectionSelection(info *torrent.Info, files []int) ([]int, int64, error) {
	if len(files) == 0 {
		return nil, 0, fmt.Errorf("请至少选择一个文件")
	}
	selected := make(map[int]bool, len(files))
	var size int64
	for _, idx := range files {
		if idx < 0 || idx >= len(info.Files) || selected[idx] {
			return nil, 0, fmt.Errorf("无效或重复的文件序号 %d", idx)
		}
		selected[idx] = true
		size += info.Files[idx].Length
	}
	var excluded []int
	for i := range info.Files {
		if !selected[i] {
			excluded = append(excluded, i)
		}
	}
	return excluded, size, nil
}

func (a *App) PushCollection(ctx context.Context, data []byte, title string, animeID int64, downloaderID *int64, files []int) (*model.DownloadRecord, error) {
	settings := a.DB.Settings()
	if err := a.Paths.ValidateSaveRoot(settings.SaveRoot); err != nil {
		return nil, err
	}
	info, err := torrent.Inspect(data)
	if err != nil {
		return nil, fmt.Errorf("种子解析失败: %w", err)
	}
	excluded, size, err := collectionSelection(info, files)
	if err != nil {
		return nil, err
	}
	count := len(files)
	if len(excluded) == 0 {
		files = nil
	}
	if title == "" {
		title = info.Name
	}
	if strings.TrimSpace(title) == "" {
		title = "合集导入"
	}
	var anime *model.Anime
	if animeID > 0 {
		anime, _ = a.DB.GetAnime(animeID)
	}
	tpl := settings.DefaultTemplate
	if tpl == "" {
		tpl = "${title}/Season ${seasonFormat}"
	}
	ctxData := pathrender.Context{Title: title, Season: 1, IsBatch: true}
	if anime != nil {
		ctxData = pathrender.ContextForAnime(anime, titleparser.Parse(title))
		ctxData.IsBatch = true
	}
	rel, err := pathrender.Render(tpl, ctxData)
	if err != nil {
		return nil, err
	}
	savePath, err := pathrender.Resolve(settings.SaveRoot, rel)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(savePath, 0o755); err != nil {
		return nil, err
	}
	var dl *model.Downloader
	if downloaderID != nil {
		dl, err = a.DB.GetDownloader(*downloaderID)
	} else {
		dl, err = a.DB.DefaultDownloader()
	}
	if err != nil || dl == nil || !dl.Enabled {
		return nil, fmt.Errorf("未配置可用的下载器")
	}
	password, _ := a.Cipher.Decrypt(dl.PasswordEnc)
	adapter := downloader.New(dl.Kind, dl.URL, dl.Username, password, 30*time.Second)
	if adapter == nil {
		return nil, fmt.Errorf("未知下载器类型")
	}
	if _, err := adapter.Test(ctx); err != nil {
		return nil, fmt.Errorf("下载器连接失败：%w", err)
	}
	if exists, err := adapter.Exists(ctx, info.InfoHash); err != nil {
		return nil, fmt.Errorf("查询已有任务失败：%w", err)
	} else if exists {
		return nil, fmt.Errorf("下载器中已存在此合集，请在下载器中调整文件选择")
	}
	if err := a.rateLimiter().Wait(ctx); err != nil {
		return nil, err
	}
	remote, err := adapter.AddTorrent(ctx, data, downloader.AddOptions{
		InfoHash: info.InfoHash, SavePath: mapMount(savePath, settings.SaveRoot, dl.SaveRoot), Category: "AnimeRSS",
		Tags: []string{"AnimeRSS", "合集"}, FirstPriority: dl.FirstPriority, FilesWanted: files, FilesUnwanted: excluded,
	})
	if err != nil {
		return nil, err
	}
	var animeRef *int64
	if anime != nil {
		id := anime.ID
		animeRef = &id
	}
	rec := &model.DownloadRecord{
		AnimeID: animeRef, InfoHash: info.InfoHash, Status: "sent", Reason: "合集导入",
		SavePath: savePath, DownloaderID: &dl.ID, RemoteID: remote,
	}
	id, err := a.DB.CreateDownloadRecord(rec)
	if err != nil {
		return nil, err
	}
	rec.ID = id
	rec.AnimeTitle = title
	go a.Notify("download_started", NotifyData{Title: title, Text: fmt.Sprintf("合集导入：%d 个文件，%.1f GB", count, float64(size)/1024/1024/1024), Downloader: dl.Name})
	return rec, nil
}
