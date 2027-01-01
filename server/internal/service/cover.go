package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/httpclient"
)

type coverLoad struct {
	done chan struct{}
	path string
	err  error
}

// A card and a detail dialog may ask for the same poster concurrently.
// Only the owner writes the file. A cancelled owner releases its waiters.
func (a *App) EnsureCover(ctx context.Context, id int64) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	for {
		a.coverMu.Lock()
		if job := a.coverLoads[id]; job != nil {
			a.coverMu.Unlock()
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-job.done:
				if errors.Is(job.err, context.Canceled) && ctx.Err() == nil {
					continue
				}
				return job.path, job.err
			}
		}
		job := &coverLoad{done: make(chan struct{})}
		a.coverLoads[id] = job
		a.coverMu.Unlock()
		job.path, job.err = a.loadCover(ctx, id)
		a.coverMu.Lock()
		delete(a.coverLoads, id)
		close(job.done)
		a.coverMu.Unlock()
		return job.path, job.err
	}
}

// Use the same thumbnail as Mikan's website, including for original URLs
// cached before v0.5.1. Leave signed URLs and other providers untouched.
func coverRequestURL(u *url.URL) string {
	if (u.Hostname() == "mikanani.kas.pub" || u.Hostname() == "mikanani.me") && strings.HasPrefix(u.Path, "/images/Bangumi/") && u.RawQuery == "" {
		copyURL := *u
		copyURL.RawQuery = "width=400&height=560&format=webp"
		return copyURL.String()
	}
	return u.String()
}

func (a *App) loadCover(ctx context.Context, id int64) (string, error) {
	var file, raw string
	if err := a.DB.SQL.QueryRowContext(ctx, "SELECT cover_file,cover_url FROM anime WHERE id=?", id).Scan(&file, &raw); err != nil {
		return "", err
	}
	if file != "" && filepath.Base(file) == file {
		p := filepath.Join(a.Cfg.CoverDir, file)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p, nil
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", fmt.Errorf("没有有效的封面地址")
	}
	select {
	case a.coverSem <- struct{}{}:
		defer func() { <-a.coverSem }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	mode := "direct"
	src, err := a.DB.GetSource("mikan")
	if err != nil {
		return "", err
	}
	base, err := url.Parse(src.BaseURL)
	if (err == nil && strings.EqualFold(u.Host, base.Host)) || u.Hostname() == "mikanani.kas.pub" || u.Hostname() == "mikanani.me" {
		mode = src.ProxyMode
	}
	if err := a.waitProxyStartup(ctx, mode); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, coverRequestURL(u), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", httpclient.DefaultUserAgent)
	resp, err := a.Client.Cover(req, mode)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("封面返回 %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
	if err != nil {
		return "", err
	}
	if len(body) > 8<<20 || len(body) < 16 || !(body[0] == 0x89 || body[0] == 0xFF || string(body[:4]) == "RIFF") {
		return "", fmt.Errorf("封面响应不是图片")
	}
	ext := ".jpg"
	ct := strings.ToLower(string(resp.Header.Get("Content-Type")))
	switch {
	case strings.Contains(ct, "webp"):
		ext = ".webp"
	case strings.Contains(ct, "png"):
		ext = ".png"
	}
	name := fmt.Sprintf("%d%s", id, ext)
	p := filepath.Join(a.Cfg.CoverDir, name)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, body, 0o600); err != nil {
		return "", err
	}
	defer os.Remove(tmp)
	if err := os.Rename(tmp, p); err != nil {
		return "", err
	}
	if err := a.DB.SetAnimeCover(id, name, raw); err != nil {
		return "", err
	}
	for _, oldExt := range []string{".jpg", ".png", ".webp"} {
		if oldExt != ext {
			_ = os.Remove(filepath.Join(a.Cfg.CoverDir, fmt.Sprintf("%d%s", id, oldExt)))
		}
	}
	return p, nil
}
