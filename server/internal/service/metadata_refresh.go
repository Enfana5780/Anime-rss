package service

import (
	"context"
	"fmt"
	"time"

	"github.com/Enfana5780/anime-rss/internal/model"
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
		a.applySubject(an, subject)
		if err := a.DB.UpdateAnime(an); err != nil {
			return
		}
		a.checkAnimeCompletion(animeID)
	}()
	return true
}

// The terminal episode is identified by its season number, never by
// counting queued tasks. Startup also retries confirmations that failed.
func (a *App) checkAnimeCompletion(animeID int64) {
	a.archiveMu.Lock()
	defer a.archiveMu.Unlock()
	an, err := a.DB.GetAnime(animeID)
	if err != nil || an.TotalEpisodes <= 0 || an.Status == "archived" {
		return
	}
	list, err := a.DB.ListSubscriptions()
	if err != nil {
		return
	}
	var related []model.Subscription
	have := map[int]bool{}
	for _, sub := range list {
		if sub.AnimeID == nil || *sub.AnimeID != animeID || (!sub.Enabled && an.Status != "finished") {
			continue
		}
		eps, ready, err := a.DB.CompletedSeason(sub.ID, an.TotalEpisodes)
		if err != nil || !ready {
			return
		}
		for ep := range eps {
			have[ep] = true
		}
		related = append(related, sub)
	}
	if len(related) == 0 {
		return
	}
	if an.BGMSubjectID > 0 {
		if a.Bangumi == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		subject, err := a.Bangumi.ConfirmSubject(ctx, an.BGMSubjectID)
		if err != nil || subject.ID != an.BGMSubjectID || subject.TotalEpisodes <= 0 {
			if a.Log != nil {
				a.Log.Warnf("末集总集数暂未确认，保留订阅 anime=%d: %v", animeID, err)
			}
			return
		}
		if subject.TotalEpisodes != an.TotalEpisodes {
			if err := a.DB.SetConfirmedTotal(animeID, subject.TotalEpisodes); err != nil {
				return
			}
			for _, sub := range related {
				go a.notifySubscription(&sub, an, "error", fmt.Sprintf("Bangumi 总集数由 %d 调整为 %d，暂不归档", an.TotalEpisodes, subject.TotalEpisodes))
			}
			return
		}
	}
	if ok, err := a.DB.ArchiveSeason(an); err != nil || !ok {
		return
	}
	for i := range related {
		sub := &related[i]
		a.localMu.Lock()
		delete(a.localCache, sub.ID)
		a.localMu.Unlock()
		for ep := range a.localEpisodeSet(sub, an) {
			have[normalizeEpisode(ep, sub.Filters.EpisodeOffset)] = true
		}
	}
	msg := fmt.Sprintf("第 %d 集下载完成，订阅已归档", an.TotalEpisodes)
	if missing := missingEpisodeNumbers(have, an.TotalEpisodes); len(missing) > 0 {
		msg += fmt.Sprintf("，缺集 %v", missing)
	}
	settings := a.DB.Settings()
	for i := range related {
		sub := &related[i]
		go a.notifySubscription(sub, an, "finished", msg)
		if settings.AutoMigrateFinished {
			a.migrateFinished(sub, an)
		}
	}
}
