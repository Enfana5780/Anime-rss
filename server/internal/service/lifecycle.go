package service

import (
	"context"
	"fmt"
	"time"

	"github.com/Enfana5780/anime-rss/internal/util"
)

func (a *App) updateLifecycle() {
	list, err := a.DB.ListAllAnime()
	if err != nil {
		return
	}
	subs, _ := a.DB.ListSubscriptions()
	for _, an := range list {
		if an.Status == "archived" {
			continue
		}
		var maxMissed int
		var latestDownload time.Time
		var lastCheck time.Time
		for _, s := range subs {
			if s.AnimeID == nil || *s.AnimeID != an.ID {
				continue
			}
			if s.Enabled && an.TotalEpisodes > 0 && len(a.DB.DownloadedEpisodes(s.ID)) >= an.TotalEpisodes {
				a.checkAnimeCompletion(an.ID)
			}
			if s.Schedule != nil {
				if s.Schedule.MissedWeeks > maxMissed {
					maxMissed = s.Schedule.MissedWeeks
				}
				if t, err := util.ParseTime(s.Schedule.LastOKAt); err == nil && t.After(lastCheck) {
					lastCheck = t
				}
			}
			if t, err := util.ParseTime(s.LastDownloadAt); err == nil && t.After(latestDownload) {
				latestDownload = t
			}
		}
		now := time.Now().In(util.CST)
		if an.Status == "finished" {
			if t, err := util.ParseTime(an.UpdatedAt); err == nil && now.Sub(t) > 14*24*time.Hour {
				_ = a.DB.UpdateAnimeStatus(an.ID, "archived")
			}
			continue
		}
		end, _ := util.ParseTime(an.EndDate)
		ended := !end.IsZero() && end.Before(now)
		if ended {
			downloaded := map[int]bool{}
			for _, s := range subs {
				if s.AnimeID != nil && *s.AnimeID == an.ID {
					for ep := range a.DB.DownloadedEpisodes(s.ID) {
						downloaded[ep] = true
					}
				}
			}
			if an.TotalEpisodes == 0 || len(downloaded) >= an.TotalEpisodes || (!latestDownload.IsZero() && now.Sub(latestDownload) > 21*24*time.Hour) || (latestDownload.IsZero() && !lastCheck.IsZero() && now.Sub(lastCheck) > 21*24*time.Hour) {
				_ = a.DB.UpdateAnimeStatus(an.ID, "finished")
				for _, sub := range subs {
					if sub.AnimeID != nil && *sub.AnimeID == an.ID {
						go a.notifySubscription(&sub, &an, "finished", "番组已完结")
						if a.DB.Settings().AutoMigrateFinished {
							go a.migrateFinished(&sub, &an)
						}
					}
				}
				continue
			}
		}
		if maxMissed >= a.DB.Settings().HiatusWeeks {
			if an.Status != "hiatus" {
				_ = a.DB.UpdateAnimeStatus(an.ID, "hiatus")
			}
		} else if an.Status == "hiatus" && maxMissed == 0 {
			_ = a.DB.UpdateAnimeStatus(an.ID, "airing")
		}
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
		if !sub.Enabled || sub.AnimeID == nil {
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
		if sub.AnimeID == nil || seen[*sub.AnimeID] {
			continue
		}
		seen[*sub.AnimeID] = true
		anime, err := a.DB.GetAnime(*sub.AnimeID)
		if err != nil || anime.BGMSubjectID == 0 {
			continue
		}
		if anime.Status == "archived" {
			continue
		}
		if anime.MetadataFetchedAt != "" {
			if t, err := util.ParseTime(anime.MetadataFetchedAt); err == nil && time.Since(t) < 12*time.Hour {
				continue
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		subject, err := a.Bangumi.Subject(ctx, anime.BGMSubjectID, true)
		cancel()
		if err != nil {
			continue
		}
		oldTotal := anime.TotalEpisodes
		a.applySubject(anime, subject)
		_ = a.DB.UpdateAnime(anime)
		if oldTotal != anime.TotalEpisodes && a.Log != nil {
			a.Log.Infof("anime %d total episodes %d -> %d", anime.ID, oldTotal, anime.TotalEpisodes)
		}
	}
}
