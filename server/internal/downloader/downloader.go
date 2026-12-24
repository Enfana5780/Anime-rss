package downloader

import (
	"context"
	"time"
)

type AddOptions struct {
	InfoHash      string
	SavePath      string
	Category      string
	Tags          []string
	Paused        bool
	FilesWanted   []int
	FilesUnwanted []int
	FirstPriority bool
}

type Adapter interface {
	Kind() string
	Test(ctx context.Context) (string, error)
	Exists(ctx context.Context, infoHash string) (bool, error)
	AddTorrent(ctx context.Context, data []byte, opt AddOptions) (remoteID string, err error)
}

func New(kind, baseURL, username, password string, timeout time.Duration) Adapter {
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	switch kind {
	case "qbittorrent", "qbittorrent_enhanced":
		return NewQBittorrent(baseURL, username, password, timeout)
	case "transmission":
		return NewTransmission(baseURL, username, password, timeout)
	case "aria2":
		return NewAria2(baseURL, password, timeout)
	default:
		return nil
	}
}
