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

func (a *App) PushCollection(ctx context.Context, data []byte, title string, animeID int64, downloaderID *int64, files []int) (*model.DownloadRecord, error) {
	settings := a.DB.Settings()
	if err := a.Paths.ValidateSaveRoot(settings.SaveRoot); err != nil {
		return nil, err
	}
	info, err := torrent.Inspect(data)
	if err != nil {
		return nil, fmt.Errorf("种子解析失败: %w", err)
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
	if err != nil || dl == nil {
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
	if err := a.rateLimiter().Wait(ctx); err != nil {
		return nil, err
	}
	remote, err := adapter.AddTorrent(ctx, data, downloader.AddOptions{
		InfoHash: info.InfoHash, SavePath: savePath, Category: "AnimeRSS",
		Tags: []string{"AnimeRSS", "合集"}, FirstPriority: dl.FirstPriority, FilesWanted: files,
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
	go a.Notify("download_started", NotifyData{Title: title, Text: fmt.Sprintf("合集导入：%d 个文件，%.1f GB", len(info.Files), float64(info.Total)/1024/1024/1024), Downloader: dl.Name})
	return rec, nil
}
