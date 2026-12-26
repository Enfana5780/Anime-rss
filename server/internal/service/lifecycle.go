package service

import (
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
		if sub.TotalEpisodes == 0 && sub.AnimeStatus != "archived" && sub.AnimeStatus != "finished" {
			a.reconcileSeason(*sub.AnimeID, nil, onMaintenance)
		}
	}
}

// Repair totals saved by versions that treated OP/ED as regular episodes.
// The update check is separate from normal daily/weekly metadata polling.
func (a *App) repairSeasonCounts() {
	list, err := a.DB.ListSubscriptions()
	if err != nil {
		return
	}
	seen := map[int64]bool{}
	for _, sub := range list {
		if sub.AnimeID == nil || !sub.Enabled || sub.AnimeStatus == "archived" || sub.TotalEpisodes <= 0 || sub.SourceID != "mikan" {
			continue
		}
		id := *sub.AnimeID
		if seen[id] {
			continue
		}
		seen[id] = true
		if _, _, _, _, ok := a.DB.CacheGet("regular_count", fmt.Sprint(id)); ok {
			continue
		}
		a.reconcileSeason(id, nil, onDemand)
	}
}
