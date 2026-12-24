package service

import (
	"context"
	"fmt"
	"time"

	"github.com/Enfana5780/anime-rss/internal/util"
)

func (a *App) updateLifecycle() {
	ids, err := a.DB.FinalCandidates()
	if err != nil {
		return
	}
	for _, id := range ids {
		a.checkAnimeCompletion(id)
	}
}

func (a *App) checkFish() {
	list, err := a.DB.ListSubscriptions()
	if err != nil {
		return
	}
	now := time.Now().In(util.CST)
	for i := range list {
		sub := list[i]
		if !sub.Enabled || sub.AnimeID == nil || sub.AnimeStatus == "archived" || sub.AnimeStatus == "finished" {
			continue
		}
		anime, err := a.DB.GetAnime(*sub.AnimeID)
		if err != nil {
			continue
		}
		if anime.TotalEpisodes > 0 && len(a.DB.DownloadedEpisodes(sub.ID)) >= anime.TotalEpisodes {
			continue
		}
		days := sub.Filters.FishDays
		if days < 7 || days > 365 {
			days = 30
		}
		var latest string
		_ = a.DB.SQL.QueryRow(`SELECT COALESCE(MAX(published_at_cst),'') FROM rss_items WHERE subscription_id=?`, sub.ID).Scan(&latest)
		if latest == "" {
			latest = sub.CreatedAt
		}
		t, err := util.ParseTime(latest)
		if err != nil || t.IsZero() {
			continue
		}
		if now.Sub(t) < time.Duration(days)*24*time.Hour {
			continue
		}
		since := now.Add(-7 * 24 * time.Hour).Format(time.RFC3339)
		id := sub.ID
		if a.DB.NotifiedSince(&id, "fish", since) {
			continue
		}
		go a.notifySubscription(&sub, anime, "fish", fmt.Sprintf("距离最近一次发布已超过 %d 天", days))
	}
}

func (a *App) refreshSubscriptionsMetadata() {
	list, err := a.DB.ListSubscriptions()
	if err != nil {
		return
	}
	seen := map[int64]bool{}
	for _, sub := range list {
		if !sub.Enabled || sub.AnimeID == nil || seen[*sub.AnimeID] {
			continue
		}
		seen[*sub.AnimeID] = true
		anime, err := a.DB.GetAnime(*sub.AnimeID)
		if err != nil || anime.BGMSubjectID == 0 {
			continue
		}
		if anime.Status == "archived" || anime.Status == "finished" || anime.TotalEpisodes > 0 {
			continue
		}
		if anime.MetadataFetchedAt != "" {
			if t, err := util.ParseTime(anime.MetadataFetchedAt); err == nil && time.Since(t) < 7*24*time.Hour {
				continue
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		subject, err := a.Bangumi.ConfirmSubject(ctx, anime.BGMSubjectID)
		cancel()
		if err != nil {
			continue
		}
		anime, err = a.DB.GetAnime(anime.ID)
		if err != nil || anime.TotalEpisodes > 0 || anime.Status == "archived" {
			continue
		}
		oldTotal := anime.TotalEpisodes
		a.applySubject(anime, subject)
		if a.DB.UpdateAnime(anime) == nil && anime.TotalEpisodes > 0 {
			a.checkAnimeCompletion(anime.ID)
		}
		if oldTotal != anime.TotalEpisodes && a.Log != nil {
			a.Log.Infof("anime %d total episodes %d -> %d", anime.ID, oldTotal, anime.TotalEpisodes)
		}
	}
}
