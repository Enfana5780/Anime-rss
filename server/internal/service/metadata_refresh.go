package service

import (
	"context"
	"time"

	"github.com/Enfana5780/anime-rss/internal/util"
)

func (a *App) scheduleBangumiMetadata(animeID int64, force bool) bool {
	an, err := a.DB.GetAnime(animeID)
	if err != nil || an.BGMSubjectID == 0 {
		return false
	}
	if !force && an.MetadataFetchedAt != "" {
		return false
	}
	a.metaMu.Lock()
	if a.metaPending == nil {
		a.metaPending = map[int64]bool{}
	}
	if a.metaPending[animeID] {
		a.metaMu.Unlock()
		return true
	}
	a.metaPending[animeID] = true
	a.metaMu.Unlock()
	go func() {
		defer func() {
			a.metaMu.Lock()
			delete(a.metaPending, animeID)
			a.metaMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		subject, err := a.Bangumi.Subject(ctx, an.BGMSubjectID, force)
		if err != nil {
			a.Log.Warnf("Bangumi metadata anime %d: %v", animeID, err)
			return
		}
		an, err := a.DB.GetAnime(animeID)
		if err != nil {
			return
		}
		if subject.Date != "" {
			an.AirStart = subject.Date
		}
		if subject.WeekdayJST >= 0 {
			an.WeekdayJST = subject.WeekdayJST
		}
		if subject.TotalEpisodes > 0 {
			an.TotalEpisodes = subject.TotalEpisodes
		}
		an.MetadataFetchedAt = util.NowString()
		_ = a.DB.UpdateAnime(an)
		a.checkAnimeCompletion(animeID)
	}()
	return true
}

func (a *App) checkAnimeCompletion(animeID int64) {
	an, err := a.DB.GetAnime(animeID)
	if err != nil || an.TotalEpisodes <= 0 {
		return
	}
	if an.Status == "finished" || an.Status == "archived" {
		return
	}
	subs, err := a.DB.ListSubscriptions()
	if err != nil {
		return
	}
	eps := map[int]bool{}
	var related []int64
	for _, s := range subs {
		if s.AnimeID == nil || *s.AnimeID != animeID {
			continue
		}
		related = append(related, s.ID)
		for ep := range a.DB.DownloadedEpisodes(s.ID) {
			eps[ep] = true
		}
	}
	if len(eps) < an.TotalEpisodes {
		return
	}
	_ = a.DB.UpdateAnimeStatus(animeID, "finished")
	for _, id := range related {
		_ = a.DB.SetSubscriptionEnabled(id, false)
	}
	settings := a.DB.Settings()
	for _, s := range subs {
		if s.AnimeID == nil || *s.AnimeID != animeID {
			continue
		}
		go a.notifySubscription(&s, an, "finished", "已达到总集数，番组自动完结")
		if settings.AutoMigrateFinished {
			go a.migrateFinished(&s, an)
		}
	}
}
