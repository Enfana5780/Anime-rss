package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/filter"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/scheduler"
	"github.com/Enfana5780/anime-rss/internal/sources"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func initialBaseline(items []model.RSSItem, policy string) db.Baseline {
	b := db.Baseline{ExceptLatest: policy == "latest", Other: map[int64]bool{}}
	for _, it := range items {
		if it.IsBatch || it.Episode == nil {
			b.Other[it.ID] = true
			continue
		}
		if *it.Episode > b.Through {
			b.Through = *it.Episode
		}
	}
	return b
}

type feedEntry struct {
	ready   chan struct{}
	expires time.Time
	items   []model.RSSItem
	err     error
}

// Share only the raw feed. Each caller gets its own copy before attaching
// database IDs, applying offsets, checking disk or filtering.
func (a *App) readFeed(ctx context.Context, adapter sources.Adapter, p sources.FetchParams) ([]model.RSSItem, error) {
	id := adapter.ID()
	mikan, _ := adapter.(*sources.Mikan)
	raw, _ := json.Marshal([]any{id, a.SourceBase(id), mikan != nil && !mikan.LegacyOnly, p})
	key := string(raw)
	a.feedMu.Lock()
	if a.feeds == nil {
		a.feeds = make(map[string]*feedEntry)
	}
	now := time.Now()
	for k, e := range a.feeds {
		if !e.expires.IsZero() && !now.Before(e.expires) {
			delete(a.feeds, k)
		}
	}
	if e := a.feeds[key]; e != nil {
		a.feedMu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-e.ready:
			return append([]model.RSSItem(nil), e.items...), e.err
		}
	}
	if len(a.feeds) >= 256 {
		for k, e := range a.feeds {
			if !e.expires.IsZero() {
				delete(a.feeds, k)
				break
			}
		}
	}
	e := &feedEntry{ready: make(chan struct{})}
	a.feeds[key] = e
	a.feedMu.Unlock()
	e.items, e.err = adapter.FetchItems(ctx, p)
	if id != "custom" {
		if e.err == nil {
			_ = a.DB.SetSourceHealth(id, "ok", "")
			a.DB.ResetSourceFailure(id)
		} else if ctx.Err() == nil {
			_ = a.DB.SetSourceHealth(id, "degraded", e.err.Error())
		}
	}
	a.feedMu.Lock()
	if e.err != nil {
		delete(a.feeds, key)
	} else {
		e.expires = time.Now().Add(5 * time.Minute)
	}
	close(e.ready)
	a.feedMu.Unlock()
	return append([]model.RSSItem(nil), e.items...), e.err
}

func hasTarget(items []model.RSSItem, sub *model.Subscription, an *model.Anime, existing map[int]bool, b db.Baseline) bool {
	maxEp := float64(maxLocalEpisode(existing))
	for _, raw := range items {
		if raw.IsBatch || raw.Episode == nil || (an != nil && sub.Mode == "bangumi_subgroup" && !itemMatchesAnime(&raw, an)) {
			continue
		}
		it := applyEpisodeOffset(raw, sub.Filters)
		if *it.Episode <= maxEp || b.Ignores(it) {
			continue
		}
		if filter.Apply(sub.Filters, filter.Input{Item: &it, SubgroupNames: subgroupNames(it), AllowedSubgroups: subgroupKeys(sub)}).Pass {
			return true
		}
	}
	return false
}

// Full history and manual comparisons need all feeds. During automatic
// checks, stop after a qualifying new episode, and defer fallback until T.
func (a *App) fetchFeeds(ctx context.Context, sub *model.Subscription, an *model.Anime, all bool, existing map[int]bool, b db.Baseline) ([]model.RSSItem, error) {
	params := a.fetchParamsFor(sub, an)
	var out []model.RSSItem
	var firstErr error
	success := false
	now := time.Now().In(util.CST)
	beforeRelease := false
	if sch := sub.Schedule; sch != nil && sch.WeekdayCST >= 0 {
		w := scheduler.Compute(now, scheduleConfig(*sch, a.Settings()), *sch)
		beforeRelease = now.Before(w.WindowStart.Add(15 * time.Minute))
	}
	for i, id := range append([]string{sub.SourceID}, sub.BackupSourceIDs...) {
		if id == "" {
			continue
		}
		if id != "custom" {
			if src, err := a.DB.GetSource(id); err == nil && !src.Enabled {
				if i == 0 {
					firstErr = fmt.Errorf("订阅源 %s 已禁用", id)
				}
				continue
			}
		}
		if i > 0 && !all && beforeRelease && success && firstErr == nil {
			break
		}
		adapter, err := a.Adapter(id)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		requests := []sources.FetchParams{params}
		if m, ok := adapter.(*sources.Mikan); ok && m.LegacyOnly && params.Keyword == "" && len(params.Subgroups) > 0 {
			requests = nil
			for _, sg := range params.Subgroups {
				if sg.SubgroupID == "" {
					continue
				}
				p := params
				p.Subgroups = []sources.SubgroupRef{sg}
				requests = append(requests, p)
			}
		}
		for _, p := range requests {
			items, err := a.readFeed(ctx, adapter, p)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			success = true
			for j := range items {
				items[j].SourceID = id
			}
			out = append(out, items...)
			if !all && hasTarget(items, sub, an, existing, b) {
				return out, nil
			}
		}
	}
	if !success {
		if firstErr == nil {
			firstErr = fmt.Errorf("没有可用的订阅源或字幕组")
		}
		return nil, firstErr
	}
	return out, nil
}
