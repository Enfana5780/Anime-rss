package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func TestCoverRequestURL(t *testing.T) {
	for _, raw := range []string{"https://mikanani.kas.pub/images/Bangumi/202701/poster.jpg", "https://mikanani.me/images/Bangumi/202701/poster.jpg", "https://mikanani.me/images/Bangumi/202701/poster.jpg?existing=1", "https://example.invalid/images/Bangumi/file.png"} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		want := raw
		if strings.HasSuffix(raw, "poster.jpg") {
			want += "?width=400&height=560&format=webp"
		}
		if got := coverRequestURL(u); got != want || u.String() != raw {
			t.Fatal(raw, got)
		}
	}
}

func TestCoverDoesNotBlockSettings(t *testing.T) {
	dir := t.TempDir()
	a, err := New(Config{DataDir: dir, CoverDir: filepath.Join(dir, "covers"), BinDir: dir}, util.DiscardLogger())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.DB.SetSetting("save_root", dir); err != nil {
		t.Fatal(err)
	}
	src, err := a.DB.GetSource("mikan")
	if err != nil {
		t.Fatal(err)
	}
	src.ProxyMode = "proxy"
	src.BaseURL = "http://mikan.invalid"
	if err := a.DB.UpdateSource(*src); err != nil {
		t.Fatal(err)
	}
	id, err := a.DB.CreateAnime(&model.Anime{Title: "Cover", CoverURL: src.BaseURL + "/images/Bangumi/poster.jpg"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.EnsureCover(context.Background(), id); err == nil || !strings.Contains(err.Error(), "代理") {
		t.Fatal(err)
	}

	var requests atomic.Int32
	release := make(chan struct{})
	started := make(chan struct{}, 16)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host != "mikan.invalid" {
			t.Errorf("unexpected host %s", r.URL.Host)
		}
		requests.Add(1)
		started <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "image/webp")
		fmt.Fprint(w, "RIFF0000WEBPVP8 00000000")
	}))
	defer proxy.Close()
	releaseAll := sync.OnceFunc(func() { close(release) })
	defer releaseAll()
	a.proxyStartup = make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 10)
	for i := 0; i < 10; i++ {
		go func() { _, err := a.EnsureCover(ctx, id); done <- err }()
	}
	err = a.Client.SetProxyURL(proxy.URL)
	close(a.proxyStartup)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("cover never started")
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, err = a.EnsureCover(cancelled, id); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if got := a.Status()["save_root"]; got != dir {
		t.Fatalf("settings inaccessible: %v", got)
	}
	releaseAll()
	for i := 0; i < 10; i++ {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if err := a.Client.SetProxyURL(""); err != nil {
		t.Fatal(err)
	}
	path, err := a.EnsureCover(ctx, id)
	if err != nil || filepath.Ext(path) != ".webp" || requests.Load() != 1 {
		t.Fatal(path, err, requests.Load())
	}
}

func TestCancelledCoverQueue(t *testing.T) {
	a := automationApp(t, nil)
	a.coverSem = make(chan struct{}, 1)
	a.coverLoads = map[int64]*coverLoad{}
	a.coverSem <- struct{}{}
	id, err := a.DB.CreateAnime(&model.Anime{Title: "Test", CoverURL: "https://mikanani.me/images/Bangumi/file.png"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := a.EnsureCover(ctx, id); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if len(a.coverLoads) != 0 || len(a.coverSem) != 1 {
		t.Fatal("leaked an active job or semaphore slot")
	}
}

func TestSeasonWaitsForProxyOnly(t *testing.T) {
	a := automationApp(t, nil)
	a.proxyStartup = make(chan struct{})
	defer close(a.proxyStartup)
	src, err := a.DB.GetSource("mikan")
	if err != nil {
		t.Fatal(err)
	}
	src.ProxyMode = "proxy"
	if err = a.DB.UpdateSource(*src); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	if err = a.waitProxyStartup(ctx, "direct"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Season(ctx, 2027, "冬", false); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if a.Status()["save_root_set"] != true {
		t.Fatal("unexpected change to settings")
	}
}
