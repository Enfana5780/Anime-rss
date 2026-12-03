package service

import (
	"time"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func (a *App) recordCheckLog(sub *model.Subscription, trigger string, started time.Time, result *CheckResult, err error) {
	if sub == nil {
		return
	}
	entry := &model.CheckLog{
		SubscriptionID: sub.ID,
		Title:          sub.Title,
		Trigger:        trigger,
		Status:         "success",
		Success:        true,
		CreatedAt:      util.NowString(),
		DurationMS:     time.Since(started).Milliseconds(),
	}
	if result != nil {
		entry.Fetched = result.Fetched
		entry.Filtered = result.Filtered
		entry.Pushed = result.Pushed
		entry.Failed = result.Failed
		entry.NewEpisode = result.NewEpisode
		entry.State = result.State
		entry.NextPollAt = result.NextPollAt
		entry.Message = result.Message
	}
	switch {
	case err != nil:
		entry.Status = "failed"
		entry.Success = false
		entry.Error = err.Error()
	case result != nil && result.LogSkipped:
		entry.Status = "skipped"
		entry.Success = false
	case result != nil && result.Failed > 0:
		entry.Status = "partial"
		entry.Success = false
	}
	if entry.Message == "" && entry.Error != "" {
		entry.Message = entry.Error
	}
	a.DB.AddCheckLog(entry)
	if a.Log != nil {
		a.Log.Infof("check subscription=%d trigger=%s status=%s fetched=%d pushed=%d failed=%d duration=%dms",
			entry.SubscriptionID, entry.Trigger, entry.Status, entry.Fetched, entry.Pushed, entry.Failed, entry.DurationMS)
	}
}
