package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/metadata"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/sources"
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
		if err != nil || subject == nil || an.BGMSubjectID != subject.ID || an.Status == "archived" {
			return
		}
		// Background enrichment must not silently replace a known season count.
		previous := an.TotalEpisodes
		a.applySubject(an, subject)
		if an.MikanBangumiID > 0 && previous > 0 && previous != an.TotalEpisodes {
			an.TotalEpisodes = previous
			a.setSeasonNote(an.ID, "蜜柑与 Bangumi 集数不一致，等待复核")
		}
		if err := a.DB.UpdateAnime(an); err != nil {
			return
		}
		a.checkAnimeCompletion(animeID)
	}()
	return true
}

type seasonCheck int

const (
	onCompletion seasonCheck = iota
	onMaintenance
	onDemand
)

// Use a separate cache generation so an old failed lookup cannot block an upgrade.
func (a *App) seasonNote(id int64) string {
	note, _, _, _, _ := a.DB.CacheGet("season_note", fmt.Sprint(id))
	return note
}

func (a *App) setSeasonNote(id int64, note string) {
	if note == "" {
		a.DB.CacheDelete("season_note", fmt.Sprint(id))
		return
	}
	_ = a.DB.CachePut("season_note", fmt.Sprint(id), note, 86400, "")
}

func lookupFailure(err error) string {
	if err == nil {
		return "未提供正片集数"
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "no such host"), strings.Contains(msg, "lookup "):
		return "域名解析失败"
	case strings.Contains(msg, "timeout"), strings.Contains(msg, "deadline"):
		return "连接超时"
	case strings.Contains(msg, "certificate"):
		return "证书校验失败"
	case strings.Contains(msg, "代理"):
		return "代理不可用"
	case strings.Contains(msg, "退避"), strings.Contains(msg, "429"):
		return "请求受限，请稍后重试"
	case strings.Contains(msg, "403"):
		return "访问被拒绝"
	case metadata.IsNetworkFailure(err):
		return "连接失败"
	case strings.Contains(msg, "格式"):
		return "返回格式异常"
	default:
		return "请求失败"
	}
}

// Test from the NAS, without touching user subscriptions or using stale data.
func (a *App) TestBangumi(ctx context.Context) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	const id = 530725
	subject, err := a.Bangumi.ConfirmSubject(ctx, id)
	if err != nil {
		return "Bangumi " + lookupFailure(err), false
	}
	if subject == nil || subject.ID != id {
		return "Bangumi 返回的条目不匹配", false
	}
	if subject.CountOnly {
		return "Bangumi API 未连接，官方网页可用", true
	}
	return "Bangumi API 连接成功", true
}

// Share a single live fetch between confirmation and the display-only fallback.
type seasonPage struct {
	page      *sources.AnimePage
	fresh     bool
	err       error
	attempted bool
	conflict  string
}

func (a *App) loadSeasonPage(ctx context.Context, id int64, result *seasonPage) {
	if result.attempted || result.fresh {
		return
	}
	result.attempted = true
	result.page, result.fresh, result.err = a.fetchMikanPage(ctx, id, true)
}

// A custom mirror may supply display data, but cannot independently
// authorize archiving. Honor the existing opt-out for Mikan confirmation.
func (a *App) trustedMikan(an *model.Anime) bool {
	if an.MikanBangumiID <= 0 || a.DB.GetSetting("mikan_archive_fallback") == "false" {
		return false
	}
	src, e := a.DB.GetSource("mikan")
	if e != nil || !src.Enabled {
		return false
	}
	switch strings.TrimRight(src.BaseURL, "/") {
	case "https://mikanani.kas.pub", "https://mikanani.me":
		return true
	}
	return false
}

func (a *App) confirmSeason(ctx context.Context, an *model.Anime, result *seasonPage) (*metadata.Subject, error) {
	trusted := a.trustedMikan(an)
	var apiTotal int
	if trusted && a.DB.GetSetting("mikan_api_v1") != "false" {
		a.loadSeasonPage(ctx, an.MikanBangumiID, result)
		p := result.page
		if result.fresh && p != nil && p.APIID == an.MikanBangumiID {
			if p.BGMSubjectID > 0 && an.BGMSubjectID > 0 && p.BGMSubjectID != an.BGMSubjectID {
				result.conflict = "蜜柑与 Bangumi 条目不一致，暂不归档"
				return nil, fmt.Errorf("%s", result.conflict)
			}
			apiTotal = p.TotalEpisodes
			cached := a.Bangumi.CachedEpisodeCount(an.BGMSubjectID)
			consistent := (an.TotalEpisodes == 0 || apiTotal == an.TotalEpisodes) && (cached <= 0 || cached == apiTotal)
			if apiTotal > 0 && consistent && p.BGMSubjectID == an.BGMSubjectID {
				return &metadata.Subject{ID: an.BGMSubjectID, TotalEpisodes: apiTotal, WeekdayJST: -1, CountOnly: true}, nil
			}
		}
	}
	if an.BGMSubjectID <= 0 {
		return nil, fmt.Errorf("缺少 Bangumi 条目关联")
	}
	bgmCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	subject, err := a.Bangumi.ConfirmSubject(bgmCtx, an.BGMSubjectID)
	if apiTotal > 0 && (err != nil || subject == nil || subject.TotalEpisodes != apiTotal) {
		result.conflict = "蜜柑集数与已知数据不一致，暂不归档"
		return nil, fmt.Errorf("%s", result.conflict)
	}
	if !trusted || !metadata.IsNetworkFailure(err) || a.Bangumi.APIBaseURL() != "https://api.bgm.tv" {
		return subject, err
	}
	a.loadSeasonPage(ctx, an.MikanBangumiID, result)
	page := result.page
	if !result.fresh || result.err != nil || page == nil || page.BGMSubjectID != an.BGMSubjectID || page.TotalEpisodes <= 0 || (an.TotalEpisodes > 0 && an.TotalEpisodes != page.TotalEpisodes) {
		return subject, err
	}
	return &metadata.Subject{ID: an.BGMSubjectID, TotalEpisodes: page.TotalEpisodes, WeekdayJST: -1, CountOnly: true}, nil
}

// A new highest completion gets an immediate lookup. Manual refresh must also
// work before any downloads exist, including after a delete and resubscribe.
func (a *App) resolveSeasonTotal(an *model.Anime, mode seasonCheck) bool {
	if a.Bangumi == nil || (an.BGMSubjectID == 0 && an.MikanBangumiID == 0) {
		return false
	}
	ep, err := a.DB.LatestCompletedEpisode(an.ID)
	if err != nil || (ep == 0 && mode == onCompletion) {
		return false
	}
	if mode != onDemand && ep == 0 && an.BGMSubjectID > 0 && an.MikanBangumiID == 0 {
		if t, e := util.ParseTime(an.MetadataFetchedAt); e == nil && time.Since(t) < 7*24*time.Hour {
			return false
		}
	}
	key := fmt.Sprintf("%d:%d:%d", an.ID, an.MikanBangumiID, ep)
	if an.MikanBangumiID > 0 && a.DB.GetSetting("mikan_api_v1") != "false" {
		key = "api:" + key
	}
	if mode != onDemand {
		if _, at, _, ttl, ok := a.DB.CacheGet("season_lookup_v3", key); ok {
			if t, e := util.ParseTime(at); e == nil && time.Since(t) < time.Duration(ttl)*time.Second {
				return false
			}
		}
	}
	fail := func(note string, e error, ttl int) bool {
		_ = a.DB.CachePut("season_lookup_v3", key, "{}", ttl, "")
		a.setSeasonNote(an.ID, note)
		if a.Log != nil {
			a.Log.Warnf("集数核对 anime=%d mikan=%d bgm=%d %s: %v", an.ID, an.MikanBangumiID, an.BGMSubjectID, note, e)
		}
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	defer cancel()
	var page *sources.AnimePage
	var fresh bool
	var pageErr error
	if an.BGMSubjectID == 0 {
		page, fresh, pageErr = a.fetchMikanPage(ctx, an.MikanBangumiID, a.DB.GetSetting("mikan_api_v1") != "false")
		if pageErr == nil && !fresh && page != nil && page.BGMSubjectID == 0 && a.DB.GetSetting("mikan_api_v1") == "false" {
			page, fresh, pageErr = a.fetchMikanPage(ctx, an.MikanBangumiID, true)
		}
		if pageErr != nil || page == nil {
			return fail("蜜柑"+lookupFailure(pageErr), pageErr, 1800)
		}
		if page.BGMSubjectID <= 0 && !(fresh && page.APIID == an.MikanBangumiID && page.TotalEpisodes > 0 && a.trustedMikan(an)) {
			if page.TotalEpisodes > 0 {
				_ = a.DB.SetMissingTotal(an.ID, page.TotalEpisodes)
			}
			return fail("蜜柑详情缺少 Bangumi 链接", nil, 6*3600)
		}
		if page.BGMSubjectID > 0 {
			if e := a.DB.SetAnimeBGMID(an.ID, page.BGMSubjectID); e != nil {
				return fail("Bangumi 条目关联失败", e, 1800)
			}
			an.BGMSubjectID = page.BGMSubjectID
		}
	}
	result := &seasonPage{page: page, fresh: fresh, attempted: page != nil && a.DB.GetSetting("mikan_api_v1") != "false"}
	subject, err := a.confirmSeason(ctx, an, result)
	if result.conflict != "" {
		return fail(result.conflict, err, 1800)
	}
	page, fresh = result.page, result.fresh
	if err != nil || subject == nil || subject.ID != an.BGMSubjectID || subject.TotalEpisodes <= 0 {
		// A stale or unverifiable number is display-only.
		note := "Bangumi " + lookupFailure(err)
		if fresh && page != nil && page.BGMSubjectID > 0 && page.BGMSubjectID != an.BGMSubjectID {
			return fail("蜜柑条目与 Bangumi 不一致，暂不归档", err, 1800)
		}
		if fresh && page != nil && page.TotalEpisodes > 0 && an.TotalEpisodes > 0 && page.TotalEpisodes != an.TotalEpisodes {
			return fail("蜜柑总集数与已保存数据不一致，暂不归档", err, 1800)
		}
		if an.MikanBangumiID > 0 && an.TotalEpisodes == 0 {
			if !fresh && (page == nil || page.TotalEpisodes == 0) {
				a.loadSeasonPage(ctx, an.MikanBangumiID, result)
			}
			page, pageErr = result.page, result.err
			switch {
			case pageErr != nil:
				note += "，蜜柑" + lookupFailure(pageErr)
			case page != nil && page.BGMSubjectID > 0 && page.BGMSubjectID != an.BGMSubjectID:
				note += "，蜜柑条目不一致"
			case page != nil && page.TotalEpisodes > 0:
				if e := a.DB.SetMissingTotal(an.ID, page.TotalEpisodes); e != nil {
					return fail("集数保存失败", e, 1800)
				}
				note += "，暂用蜜柑集数"
			default:
				note += "，蜜柑未提供总集数"
			}
		}
		if err == nil && ep == 0 && an.MikanBangumiID == 0 && an.TotalEpisodes == 0 && subject != nil && subject.ID == an.BGMSubjectID {
			a.setSeasonNote(an.ID, note)
			_, _ = a.DB.SQL.Exec("UPDATE anime SET metadata_fetched_at=? WHERE id=? AND total_episodes=0", util.NowString(), an.ID)
			return false
		}
		if err == nil {
			return fail(note, nil, 86400)
		}
		return fail(note, err, 1800)
	}
	current, err := a.DB.GetAnime(an.ID)
	if err != nil || current.Status == "archived" || current.BGMSubjectID != an.BGMSubjectID || current.MikanBangumiID != an.MikanBangumiID || current.TotalEpisodes != an.TotalEpisodes {
		return false
	}
	if subject.CountOnly {
		current.TotalEpisodes = subject.TotalEpisodes
	} else {
		a.applySubject(current, subject)
	}
	if err = a.DB.UpdateAnime(current); err != nil {
		return fail("集数保存失败", err, 1800)
	}
	*an = *current
	_ = a.DB.CachePut("regular_count", fmt.Sprint(an.ID), "true", 31536000, "")
	a.DB.CacheDelete("season_lookup_v3", key)
	a.setSeasonNote(an.ID, "")
	return true
}

func (a *App) checkAnimeCompletion(animeID int64) {
	a.reconcileSeason(animeID, nil, onCompletion)
}

// Return true only if the current download is covered by the finale notice.
func (a *App) reconcileSeason(animeID int64, current *model.DownloadRecord, mode seasonCheck) bool {
	lock := &a.archiveMu[uint64(animeID)%uint64(len(a.archiveMu))]
	lock.Lock()
	defer lock.Unlock()
	an, err := a.DB.GetAnime(animeID)
	if err != nil {
		return false
	}
	if an.Status == "archived" {
		// A scheduled check can finish archiving after postprocessing but
		// before this download callback acquires the season lock.
		return current != nil && current.SubscriptionID != nil && current.Episode != nil && *current.Episode == float64(an.TotalEpisodes)
	}
	confirmed := false
	if (mode == onDemand && (an.BGMSubjectID > 0 || an.MikanBangumiID > 0)) || an.TotalEpisodes <= 0 || (an.MikanBangumiID > 0 && an.BGMSubjectID == 0) {
		confirmed = a.resolveSeasonTotal(an, mode)
		if !confirmed {
			return false
		}
	} else if mode == onMaintenance {
		return false
	}
	list, err := a.DB.ListSubscriptions()
	if err != nil {
		return false
	}
	var related []model.Subscription
	have := map[int]bool{}
	for _, sub := range list {
		if sub.AnimeID == nil || *sub.AnimeID != animeID || (!sub.Enabled && an.Status != "finished") {
			continue
		}
		eps, ready, err := a.DB.CompletedSeason(sub.ID, an.TotalEpisodes)
		if err != nil || !ready {
			return false
		}
		for ep := range eps {
			if ep > an.TotalEpisodes {
				a.setSeasonNote(an.ID, "存在超出本季的集号，请检查集数偏移")
				return false
			}
			have[ep] = true
		}
		related = append(related, sub)
	}
	if len(related) == 0 {
		return false
	}
	if busy, e := a.DB.SeasonBusy(an.ID); e != nil || busy {
		return false
	}
	if !confirmed && an.BGMSubjectID > 0 {
		if a.Bangumi == nil {
			return false
		}
		ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
		defer cancel()
		result := &seasonPage{}
		subject, err := a.confirmSeason(ctx, an, result)
		if result.conflict != "" {
			a.setSeasonNote(an.ID, result.conflict)
			return false
		}
		if err != nil || subject == nil || subject.ID != an.BGMSubjectID || subject.TotalEpisodes <= 0 {
			a.setSeasonNote(an.ID, "Bangumi "+lookupFailure(err)+"，待复核")
			if a.Log != nil {
				a.Log.Warnf("末集总集数暂未确认，保留订阅 anime=%d: %v", animeID, err)
			}
			return false
		}
		a.setSeasonNote(an.ID, "")
		if subject.TotalEpisodes != an.TotalEpisodes {
			if err := a.DB.SetConfirmedTotal(animeID, subject.TotalEpisodes); err != nil {
				return false
			}
			for _, sub := range related {
				go a.notifySubscription(&sub, an, "error", fmt.Sprintf("Bangumi 总集数由 %d 调整为 %d，暂不归档", an.TotalEpisodes, subject.TotalEpisodes))
			}
			return false
		}
	}
	if ok, err := a.DB.ArchiveSeason(an); err != nil || !ok {
		return false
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
	msg := fmt.Sprintf("第 %d 集下载完成，本季完结，已归档", an.TotalEpisodes)
	if missing := missingEpisodeNumbers(have, an.TotalEpisodes); len(missing) > 0 {
		msg += fmt.Sprintf("，缺集 %v", missing)
	}
	settings := a.DB.Settings()
	merged := false
	for i := range related {
		sub := &related[i]
		live := current != nil && current.SubscriptionID != nil && *current.SubscriptionID == sub.ID && current.Episode != nil && *current.Episode == float64(an.TotalEpisodes)
		merged = merged || live
		data := subscriptionNotice(sub, an, msg)
		data.Episode, data.EpisodeSet = float64(an.TotalEpisodes), true
		data.includesDownload = live
		go a.Notify("finished", data)
		if settings.AutoMigrateFinished {
			a.migrateFinished(sub, an)
		}
	}
	return merged
}
