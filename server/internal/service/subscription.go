package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Enfana5780/anime-rss/internal/filter"
	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/pathrender"
	"github.com/Enfana5780/anime-rss/internal/scheduler"
	"github.com/Enfana5780/anime-rss/internal/sources"
	"github.com/Enfana5780/anime-rss/internal/titleparser"
	"github.com/Enfana5780/anime-rss/internal/util"
)

type SubscriptionRequest struct {
	AnimeID           *int64         `json:"anime_id"`
	BGMSubjectID      int64          `json:"bgm_subject_id"`
	MikanID           int64          `json:"mikan_id"`
	MoeTagID          string         `json:"moe_tag_id"`
	Title             string         `json:"title"`
	Mode              string         `json:"mode"`
	SourceID          string         `json:"source_id"`
	BackupSourceIDs   []string       `json:"backup_source_ids"`
	SubgroupKeys      []string       `json:"subgroup_keys"`
	Params            map[string]any `json:"params"`
	Filters           model.Filters  `json:"filters"`
	SaveTemplate      string         `json:"save_template"`
	MovieRoot         string         `json:"movie_root"`
	DownloaderID      *int64         `json:"downloader_id"`
	Tags              []string       `json:"tags"`
	BackfillPolicy    string         `json:"backfill_policy"`
	Enabled           *bool          `json:"enabled"`
	NotifyEnabled     *bool          `json:"notify_enabled"`
	BackfillConfirmed bool           `json:"backfill_confirmed"`
}

type CheckResult struct {
	CheckedAt  string                 `json:"checked_at"`
	Fetched    int                    `json:"fetched"`
	Filtered   int                    `json:"filtered"`
	Pushed     int                    `json:"pushed"`
	Failed     int                    `json:"failed"`
	NewEpisode bool                   `json:"new_episode"`
	Skipped    []SkippedItem          `json:"skipped,omitempty"`
	Records    []model.DownloadRecord `json:"records,omitempty"`
	Message    string                 `json:"message,omitempty"`
	State      string                 `json:"state,omitempty"`
	NextPollAt string                 `json:"next_poll_at,omitempty"`
	LogSkipped bool                   `json:"-"`
}

type SkippedItem struct {
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

var ErrDuplicateSubscription = errors.New("duplicate subscription")

func defaultFilters() model.Filters {
	return model.Filters{
		ExcludeBatch:      true,
		Resolutions:       []string{"1080p"},
		Language:          "any",
		SkipHalfEpisode:   true,
		EpisodeOffsetAuto: "from_one",
	}
}

func (a *App) CreateSubscription(ctx context.Context, req SubscriptionRequest) (*model.Subscription, error) {
	settings := a.DB.Settings()
	if err := a.Paths.ValidateSaveRoot(settings.SaveRoot); err != nil {
		return nil, err
	}
	anime, err := a.resolveRequestAnime(ctx, req)
	if err != nil {
		return nil, err
	}
	mode := strings.TrimSpace(req.Mode)
	if mode == "" {
		if anime != nil && len(req.SubgroupKeys) > 0 {
			mode = "bangumi_subgroup"
		} else if req.Params["keyword"] != nil {
			mode = "keyword"
		} else if req.Params["url"] != nil {
			mode = "custom_url"
		} else {
			return nil, fmt.Errorf("请选择订阅模式")
		}
	}
	if mode != "bangumi_subgroup" && mode != "keyword" && mode != "custom_url" {
		return nil, fmt.Errorf("未知订阅模式")
	}
	if mode == "bangumi_subgroup" && anime == nil {
		return nil, fmt.Errorf("番组订阅必须选择番组")
	}
	if mode == "keyword" && strings.TrimSpace(fmt.Sprint(req.Params["keyword"])) == "" {
		return nil, fmt.Errorf("关键词订阅需要填写关键词")
	}
	if mode == "custom_url" {
		rawURL := strings.TrimSpace(fmt.Sprint(req.Params["url"]))
		if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
			return nil, fmt.Errorf("自定义 RSS 必须是 http/https 地址")
		}
	}
	sourceID := req.SourceID
	if sourceID == "" {
		if mode == "custom_url" {
			sourceID = "custom"
		} else if anime != nil && anime.MikanBangumiID > 0 {
			sourceID = "mikan"
		} else {
			sourceID = "bangumi_moe"
		}
	}
	if _, err := a.DB.GetSource(sourceID); err != nil {
		if sourceID != "custom" {
			return nil, fmt.Errorf("订阅源不存在: %s", sourceID)
		}
	}
	title := strings.TrimSpace(req.Title)
	if title == "" && anime != nil {
		title = anime.TitleCN
		if title == "" {
			title = anime.Title
		}
	}
	if title == "" {
		title = fmt.Sprint(req.Params["keyword"])
	}
	if title == "" {
		title = "自定义订阅"
	}
	template := strings.TrimSpace(req.SaveTemplate)
	if template == "" {
		template = settings.DefaultTemplate
	}
	if template == "" {
		template = "${title}/Season ${seasonFormat}"
	}
	// Validate the template early with a concrete title.
	if _, err := pathrender.Render(template, pathrender.Context{Title: title, Season: 1}); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.MovieRoot) != "" {
		if err := a.Paths.ValidateMovieRoot(req.MovieRoot); err != nil {
			return nil, err
		}
	}
	params := req.Params
	if params == nil {
		params = map[string]any{}
	}
	if anime != nil {
		if _, ok := params["moe_tag_id"]; !ok && anime.MoeTagID != "" {
			params["moe_tag_id"] = anime.MoeTagID
		}
		if req.MoeTagID != "" {
			params["moe_tag_id"] = req.MoeTagID
			_ = a.DB.SetAnimeMoeTag(anime.ID, req.MoeTagID)
		}
	}
	// bangumi.moe mapping is opt-in: the user may supply moe_tag_id, otherwise
	// the adapter falls back to keyword RSS and the subscription name filter. This
	// avoids silently binding a tag that the user has not confirmed.
	if _, ok := params["t_cst"]; !ok {
		params["t_cst"] = settings.DefaultT
	}
	subgroups := []model.Subgroup{}
	if anime != nil {
		all, _ := a.DB.ListSubgroups(anime.ID)
		for _, key := range req.SubgroupKeys {
			found := false
			for _, sg := range all {
				if sg.SubgroupKey == key || titleparser.NormalizeName(sg.Name) == titleparser.NormalizeName(key) || sg.Name == key {
					subgroups = append(subgroups, sg)
					found = true
					break
				}
			}
			if !found && strings.TrimSpace(key) != "" {
				subgroups = append(subgroups, model.Subgroup{SubgroupKey: titleparser.NormalizeName(key), Name: key})
			}
		}
	} else {
		for _, key := range req.SubgroupKeys {
			if strings.TrimSpace(key) != "" {
				subgroups = append(subgroups, model.Subgroup{SubgroupKey: titleparser.NormalizeName(key), Name: key})
			}
		}
	}
	if mode == "bangumi_subgroup" && sourceID == "mikan" && len(subgroups) == 0 {
		return nil, fmt.Errorf("Mikan 番组订阅请至少选择一个字幕组")
	}
	if req.BackfillPolicy == "all" && !req.BackfillConfirmed {
		return nil, fmt.Errorf("下载全部已播集需要确认")
	}
	policy := req.BackfillPolicy
	if policy != "none" && policy != "latest" && policy != "all" {
		policy = "latest"
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	notify := true
	if req.NotifyEnabled != nil {
		notify = *req.NotifyEnabled
	}
	backup := req.BackupSourceIDs
	if backup == nil {
		backup = []string{}
	}
	// Duplicate check.
	if existing, err := a.findDuplicate(anime, mode, sourceID, params, subgroups); err == nil && existing != nil {
		return existing, fmt.Errorf("%w:%d", ErrDuplicateSubscription, existing.ID)
	}
	filters := req.Filters
	if filters.Resolutions == nil {
		filters = defaultFilters()
	}
	if filters.Language == "" {
		filters.Language = "any"
	}
	if filters.EpisodeOffsetAuto == "" {
		filters.EpisodeOffsetAuto = "from_one"
	}
	bJSON, _ := json.Marshal(backup)
	pJSON, _ := json.Marshal(params)
	tJSON, _ := json.Marshal(req.Tags)
	fJSON, _ := json.Marshal(filters)
	sub := &model.Subscription{
		AnimeID: func() *int64 {
			if anime == nil {
				return nil
			}
			id := anime.ID
			return &id
		}(),
		Title: title, Mode: mode, SourceID: sourceID,
		BackupSourceIDsJSON: string(bJSON), ParamsJSON: string(pJSON),
		DownloaderID: req.DownloaderID, TagsJSON: string(tJSON), FiltersJSON: string(fJSON),
		SaveTemplate: template, MovieRoot: req.MovieRoot, BackfillPolicy: policy,
		Enabled: enabled, NotifyEnabled: notify, Subgroups: subgroups,
	}
	id, err := a.DB.CreateSubscription(sub)
	if err != nil {
		return nil, err
	}
	sch, _ := a.DB.GetSchedule(id)
	if sch != nil {
		if t, ok := params["t_cst"].(string); ok && t != "" {
			sch.TCST = t
		}
		if v, ok := params["weekday_cst"].(float64); ok {
			sch.WeekdayCST = int(v)
		} else if anime != nil {
			if wd := animeWeekdayCST(anime, sch.TCST); wd >= 0 {
				sch.WeekdayCST = wd
			} else {
				sch.WeekdayCST = -1
			}
		}
		sch.NextPollAt = util.NowString()
		if locked, ok := params["t_locked"].(bool); ok {
			sch.TLocked = locked
		}
		_ = a.DB.SaveSchedule(sch)
	}
	if enabled {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			if _, err := a.CheckSubscription(ctx, id, "created"); err != nil {
				a.Log.Warnf("initial check for subscription %d: %v", id, err)
			}
		}()
	}
	return a.DB.GetSubscription(id)
}

func (a *App) UpdateSubscription(ctx context.Context, id int64, req SubscriptionRequest) (*model.Subscription, error) {
	sub, err := a.DB.GetSubscription(id)
	if err != nil {
		return nil, err
	}
	anime, err := a.resolveRequestAnime(ctx, req)
	if anime == nil && sub.AnimeID != nil {
		anime, _ = a.DB.GetAnime(*sub.AnimeID)
	}
	if anime != nil {
		sub.AnimeID = &anime.ID
	}
	if req.Title != "" {
		sub.Title = req.Title
	}
	if req.Mode != "" {
		sub.Mode = req.Mode
	}
	if req.SourceID != "" {
		sub.SourceID = req.SourceID
	}
	if req.BackupSourceIDs != nil {
		sub.BackupSourceIDs = req.BackupSourceIDs
	}
	if req.Params != nil {
		sub.Params = req.Params
	}
	if req.Filters.Resolutions != nil {
		sub.Filters = req.Filters
		if sub.Filters.Language == "" {
			sub.Filters.Language = "any"
		}
	}
	if req.SaveTemplate != "" {
		if _, err := pathrender.Render(req.SaveTemplate, pathrender.Context{Title: sub.Title, Season: 1}); err != nil {
			return nil, err
		}
		sub.SaveTemplate = req.SaveTemplate
	}
	if req.MovieRoot != "" {
		if err := a.Paths.ValidateMovieRoot(req.MovieRoot); err != nil {
			return nil, err
		}
		sub.MovieRoot = req.MovieRoot
	}
	if req.DownloaderID != nil {
		sub.DownloaderID = req.DownloaderID
		if *req.DownloaderID == 0 {
			sub.DownloaderID = nil
		}
	}
	if req.Tags != nil {
		sub.Tags = req.Tags
	}
	if req.BackfillPolicy != "" {
		sub.BackfillPolicy = req.BackfillPolicy
	}
	if req.Enabled != nil {
		if *req.Enabled && sub.AnimeStatus == "archived" {
			return nil, fmt.Errorf("请先恢复已归档的订阅")
		}
		sub.Enabled = *req.Enabled
	}
	if req.NotifyEnabled != nil {
		sub.NotifyEnabled = *req.NotifyEnabled
	}
	if req.SubgroupKeys != nil && anime != nil {
		all, _ := a.DB.ListSubgroups(anime.ID)
		var sgs []model.Subgroup
		for _, key := range req.SubgroupKeys {
			for _, sg := range all {
				if sg.SubgroupKey == key || titleparser.NormalizeName(sg.Name) == titleparser.NormalizeName(key) {
					sgs = append(sgs, sg)
					break
				}
			}
		}
		sub.Subgroups = sgs
	}
	// DB reads also populate serialized columns. Persist the edited values.
	sub.ParamsJSON, sub.FiltersJSON, sub.BackupSourceIDsJSON, sub.TagsJSON = "", "", "", ""
	if err := a.DB.UpdateSubscription(sub); err != nil {
		return nil, err
	}
	sch, _ := a.DB.GetSchedule(id)
	if sch != nil {
		oldWeekday, oldT := sch.WeekdayCST, sch.TCST
		if t, ok := req.Params["t_cst"].(string); ok && t != "" && t != sch.TCST {
			sch.TCST = t
			sch.TLocked = true
		}
		if locked, ok := req.Params["t_locked"].(bool); ok {
			sch.TLocked = locked
		}
		if v, ok := req.Params["weekday_cst"].(float64); ok {
			sch.WeekdayCST = int(v)
		} else if sch.WeekdayCST < 0 && anime != nil {
			if wd := animeWeekdayCST(anime, sch.TCST); wd >= 0 {
				sch.WeekdayCST = wd
			}
		}
		if req.Params != nil {
			applyLearnedWindow(sub, sch, parseSamples(sch.LearnedSamples))
		}
		if sch.WeekdayCST != oldWeekday || sch.TCST != oldT {
			// Only a real schedule change should move the next check. Saving
			// a title or downloader selection must not trigger an immediate
			// poll or lock the learned T.
			settings := a.DB.Settings()
			cfg := scheduleConfig(*sch, settings)
			res := scheduler.Compute(time.Now().In(util.CST), cfg, *sch)
			sch.NextPollAt = util.FormatTime(res.NextPollAt)
		}
		_ = a.DB.SaveSchedule(sch)
	}
	return a.DB.GetSubscription(id)
}

func DuplicateID(err error) (int64, bool) {
	if err == nil || !errors.Is(err, ErrDuplicateSubscription) {
		return 0, false
	}
	s := err.Error()
	idx := strings.LastIndex(s, ":")
	if idx > 0 {
		var id int64
		if _, e := fmt.Sscanf(s[idx+1:], "%d", &id); e == nil {
			return id, true
		}
	}
	return 0, false
}

func (a *App) resolveRequestAnime(ctx context.Context, req SubscriptionRequest) (*model.Anime, error) {
	if req.AnimeID != nil && *req.AnimeID > 0 {
		return a.DB.GetAnime(*req.AnimeID)
	}
	if req.BGMSubjectID > 0 {
		return a.CreateAnimeFromBGM(ctx, req.BGMSubjectID)
	}
	if req.MikanID > 0 {
		return a.CreateAnimeFromMikan(ctx, req.MikanID)
	}
	return nil, nil
}

func (a *App) findDuplicate(anime *model.Anime, mode, sourceID string, params map[string]any, subgroups []model.Subgroup) (*model.Subscription, error) {
	list, err := a.DB.ListSubscriptions()
	if err != nil {
		return nil, err
	}
	for i := range list {
		s := &list[i]
		if s.AnimeID != nil && anime != nil && *s.AnimeID == anime.ID && s.Mode == mode {
			if mode == "bangumi_subgroup" {
				if sameSubgroupSet(s.Subgroups, subgroups) {
					return s, nil
				}
			} else if s.SourceID == sourceID {
				return s, nil
			}
		}
		if anime == nil && s.Mode == mode && s.SourceID == sourceID {
			if mode == "keyword" && fmt.Sprint(s.Params["keyword"]) == fmt.Sprint(params["keyword"]) {
				return s, nil
			}
			if mode == "custom_url" && fmt.Sprint(s.Params["url"]) == fmt.Sprint(params["url"]) {
				return s, nil
			}
		}
	}
	return nil, nil
}

func sameSubgroupSet(a, b []model.Subgroup) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]bool{}
	for _, x := range a {
		m[x.SubgroupKey] = true
	}
	for _, x := range b {
		if !m[x.SubgroupKey] {
			return false
		}
	}
	return true
}

func (a *App) DeleteSubscription(id int64) error {
	a.localMu.Lock()
	delete(a.localCache, id)
	a.localMu.Unlock()
	return a.DB.DeleteSubscription(id)
}

func (a *App) PauseWeek(id int64) error {
	sch, err := a.DB.GetSchedule(id)
	if err != nil {
		return err
	}
	now := time.Now().In(util.CST)
	sch.PauseUntil = util.FormatTime(now.AddDate(0, 0, 7))
	sch.NextPollAt = sch.PauseUntil
	return a.DB.SaveSchedule(sch)
}

func (a *App) SetSubscriptionEnabled(id int64, enabled bool) error {
	if enabled {
		sub, err := a.DB.GetSubscription(id)
		if err != nil {
			return err
		}
		if sub.AnimeStatus == "archived" {
			return fmt.Errorf("请先恢复已归档的订阅")
		}
	}
	if err := a.DB.SetSubscriptionEnabled(id, enabled); err != nil {
		return err
	}
	if enabled {
		if sch, err := a.DB.GetSchedule(id); err == nil {
			sch.NextPollAt = util.NowString()
			_ = a.DB.SaveSchedule(sch)
		}
	}
	return nil
}

func (a *App) ArchiveSubscription(id int64) error {
	sub, err := a.DB.GetSubscription(id)
	if err != nil {
		return err
	}
	return a.DB.SetArchived(sub, true, util.NowString())
}

func (a *App) RestoreSubscription(id int64) error {
	sub, err := a.DB.GetSubscription(id)
	if err != nil {
		return err
	}
	if sub.AnimeStatus != "archived" && sub.AnimeStatus != "finished" {
		return fmt.Errorf("订阅尚未归档")
	}
	return a.DB.SetArchived(sub, false, time.Now().In(util.CST).Format(time.RFC3339Nano))
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// ---------- Check ----------

func (a *App) CheckSubscription(ctx context.Context, subID int64, trigger string) (result *CheckResult, err error) {
	started := time.Now()
	a.checkMu.Lock()
	if a.checking[subID] {
		a.checkMu.Unlock()
		return nil, fmt.Errorf("该订阅正在检查中")
	}
	a.checking[subID] = true
	a.checkMu.Unlock()
	defer func() {
		a.checkMu.Lock()
		delete(a.checking, subID)
		a.checkMu.Unlock()
	}()

	sub, err := a.DB.GetSubscription(subID)
	if err != nil {
		return nil, err
	}
	defer func() { a.recordCheckLog(sub, trigger, started, result, err) }()
	if sub.Schedule == nil {
		return nil, fmt.Errorf("订阅缺少调度记录")
	}
	anime, _ := func() (*model.Anime, error) {
		if sub.AnimeID != nil {
			return a.DB.GetAnime(*sub.AnimeID)
		}
		return nil, nil
	}()
	if sub.AnimeStatus == "archived" || (anime != nil && anime.Status == "archived") {
		return &CheckResult{Message: "番组已归档，停止检查", State: sub.Schedule.State, LogSkipped: true}, nil
	}
	sch := *sub.Schedule
	if trigger == "scheduled" && (!sub.Enabled || sch.PauseUntil > util.NowString()) {
		return &CheckResult{Message: "订阅已停用或暂停", LogSkipped: true}, nil
	}
	if anime != nil && sub.Enabled {
		manual := trigger == "manual"
		_, ready, _ := a.DB.CompletedSeason(sub.ID, anime.TotalEpisodes)
		if manual || ready || anime.TotalEpisodes == 0 || trigger == "created" {
			mode := onCompletion
			if manual || (trigger == "created" && anime.TotalEpisodes == 0) {
				mode = onDemand
			}
			a.reconcileSeason(anime.ID, nil, mode)
			if latest, e := a.DB.GetAnime(anime.ID); e == nil {
				anime = latest
				if anime.Status == "archived" {
					return &CheckResult{Message: fmt.Sprintf("全 %d 集，本季完结，已归档", anime.TotalEpisodes), State: "DAILY", LogSkipped: true}, nil
				}
				_, ready, _ = a.DB.CompletedSeason(sub.ID, anime.TotalEpisodes)
				if ready {
					sch.State, sch.MissedWeeks, sch.MissedWeekKey = "DAILY", 0, ""
					sch.NextPollAt = util.FormatTime(time.Now().In(util.CST).Add(30 * time.Minute))
					note := a.seasonNote(anime.ID)
					if note == "" {
						note = "等待其他订阅或下载任务完成"
					}
					return &CheckResult{Message: "末集已下载，" + note, State: sch.State, NextPollAt: sch.NextPollAt, LogSkipped: true}, a.DB.SaveSchedule(&sch)
				}
				if manual {
					note := a.seasonNote(anime.ID)
					if note == "" && anime.TotalEpisodes > 0 {
						note = fmt.Sprintf("本季共 %d 集", anime.TotalEpisodes)
					}
					if note != "" {
						defer func() {
							if result != nil {
								result.Message = strings.TrimSuffix(note+"，"+result.Message, "，")
							}
						}()
					}
				}
			}
		}
	}
	prevState := sch.State
	prevMissed := sch.MissedWeeks
	now := time.Now().In(util.CST)
	settings := a.DB.Settings()
	first := sch.LastOKAt == ""
	if (trigger == "scheduled" || trigger == "created") && anime != nil {
		if start, e := util.ParseTime(anime.AirStart); e == nil && now.Before(start.AddDate(0, 0, -1)) {
			sch.NextPollAt = util.FormatTime(start.AddDate(0, 0, -1))
			return &CheckResult{Message: "尚未开播", LogSkipped: true, NextPollAt: sch.NextPollAt}, a.DB.SaveSchedule(&sch)
		}
	}
	applyLearnedWindow(sub, &sch, parseSamples(sch.LearnedSamples))
	sub.Schedule = &sch
	cfg := scheduleConfig(sch, settings)
	baseline, err := a.DB.ReadBaseline(sub.ID)
	if err != nil {
		return nil, err
	}
	existing := a.existingEpisodes(sub, anime)
	items, fetchErr := a.fetchFeeds(ctx, sub, anime, first || trigger == "manual", existing, baseline)
	if fetchErr != nil {
		a.scheduleFailure(&sch, now, fetchErr)
		go a.notifySubscription(sub, anime, "error", "检查失败："+fetchErr.Error())
		return &CheckResult{CheckedAt: util.NowString(), Failed: 1, Message: fetchErr.Error(), State: sch.State, NextPollAt: sch.NextPollAt}, fetchErr
	}
	result = &CheckResult{CheckedAt: util.NowString(), Fetched: len(items)}
	// Persist every fetched item so the UI can inspect the source.
	for i := range items {
		it := &items[i]
		if it.SubscriptionID == nil {
			id := sub.ID
			it.SubscriptionID = &id
		}
		if sub.AnimeID != nil {
			it.BangumiID = sub.AnimeID
		}
		if anime != nil && sub.Mode == "bangumi_subgroup" && !itemMatchesAnime(it, anime) {
			// bangumi.moe keyword/tag searches can include unrelated shows.
			continue
		}
		if it.MoeTeamID != "" && it.SubgroupKey != "" {
			a.DB.SaveTeamName("bangumi_moe", it.MoeTeamID, it.SubgroupKey, titleparser.NormalizeName(it.SubgroupKey))
		}
		id, _, err := a.DB.UpsertRSSItem(it)
		if err == nil {
			it.ID = id
		}
	}
	if anime != nil {
		if off, changed := a.ensureEpisodeOffset(sub, anime, items); changed {
			sub.Filters.EpisodeOffset = off
			_ = a.DB.UpdateSubscriptionFilters(sub.ID, sub.Filters)
		}
	}

	priorities := map[string]int{}
	var allowedList []string
	if len(sub.Subgroups) > 0 {
		for i, sg := range sub.Subgroups {
			key := sg.SubgroupKey
			allowedList = append(allowedList, key)
			priorities[key] = i
			if sg.Name != "" {
				priorities[sg.Name] = i
			}
		}
	}
	var passed []model.RSSItem
	prioByID := map[int64]int{}
	existing = a.existingEpisodes(sub, anime)
	maxExisting := float64(maxLocalEpisode(existing))
	versions := normalizeEpisodeVersions(a.DB.EpisodeRecordVersions(sub.ID), sub.Filters.EpisodeOffset)
	for _, raw := range items {
		if anime != nil && sub.Mode == "bangumi_subgroup" && !itemMatchesAnime(&raw, anime) {
			continue
		}
		it := applyEpisodeOffset(raw, sub.Filters)
		res := filter.Apply(sub.Filters, filter.Input{
			Item: &it, SubgroupNames: subgroupNames(it), AllowedSubgroups: allowedList,
			MaxEpisode: maxExisting,
		})
		if !res.Pass {
			result.Filtered++
			if len(result.Skipped) < 30 {
				result.Skipped = append(result.Skipped, SkippedItem{Title: it.RawTitle, Reason: res.Reason})
			}
			continue
		}
		if len(allowedList) > 0 && it.SubgroupKey == "" {
			result.Filtered++
			continue
		}
		prioByID[it.ID] = filter.SortByPriority(subgroupNames(it), priorities)
		passed = append(passed, it)
	}
	if anime == nil || anime.Kind == "" || anime.Kind == "tv" {
		if _, _, samples, ok := learnScheduleFromItems(passed); ok {
			applyLearnedWindow(sub, &sch, samples)
			cfg = scheduleConfig(sch, settings)
			sch.LearnedSamples = nil
			for _, sample := range samples {
				sch.LearnedSamples = append(sch.LearnedSamples, util.FormatTime(sample))
			}
		}
	}
	chosen := chooseBest(passed, prioByID)
	if first && (sub.BackfillPolicy == "none" || sub.BackfillPolicy == "latest") {
		baseline = initialBaseline(chosen, sub.BackfillPolicy)
		if sub.BackfillPolicy == "none" {
			if err := a.DB.SaveBaseline(sub.ID, baseline); err != nil {
				return nil, err
			}
		}
	}
	if sub.Filters.LatestOnly && !(first && sub.BackfillPolicy == "all") {
		chosen = latestOnly(chosen)
	}
	sort.SliceStable(chosen, func(i, j int) bool {
		ae, be := episodeOf(chosen[i]), episodeOf(chosen[j])
		if ae != be {
			return ae < be
		}
		return chosen[i].ID < chosen[j].ID
	})
	var selected []model.RSSItem
	switch {
	case first && sub.BackfillPolicy == "none":
		selected = nil
	case first && sub.BackfillPolicy == "latest":
		var best *model.RSSItem
		for i := range chosen {
			it := chosen[i]
			if it.IsBatch && !sub.Filters.AllowBatch {
				continue
			}
			if best == nil {
				cp := it
				best = &cp
				continue
			}
			if episodeOf(it) > episodeOf(*best) || (episodeOf(it) == episodeOf(*best) && it.PublishedAtCST > best.PublishedAtCST) {
				cp := it
				best = &cp
			}
		}
		if best != nil && (best.IsBatch || best.Episode == nil) {
			delete(baseline.Other, best.ID)
		}
		if err := a.DB.SaveBaseline(sub.ID, baseline); err != nil {
			return nil, err
		}
		if best != nil && !a.DB.HasDownload(sub.ID, best.InfoHash) && !episodeExists(existing, *best) {
			selected = append(selected, *best)
		}
	case first && sub.BackfillPolicy == "all":
		for _, it := range chosen {
			if a.DB.HasDownload(sub.ID, it.InfoHash) || episodeExists(existing, it) {
				continue
			}
			selected = append(selected, it)
		}
	default:
		for _, it := range chosen {
			if baseline.Ignores(it) {
				continue
			}
			if it.Episode == nil {
				// Movies/OVA/SP have no episode number; push a new hash once.
				if !a.DB.HasDownload(sub.ID, it.InfoHash) {
					selected = append(selected, it)
				}
				continue
			}
			ep := int(*it.Episode)
			if *it.Episode > maxExisting && !a.DB.HasDownload(sub.ID, it.InfoHash) {
				selected = append(selected, it)
			} else if versions[ep] > 0 && it.Version > versions[ep] {
				if settings.AutoReplace && !a.DB.HasDownload(sub.ID, it.InfoHash) {
					selected = append(selected, it)
				} else if len(result.Skipped) < 30 {
					result.Skipped = append(result.Skipped, SkippedItem{Title: it.RawTitle, Reason: fmt.Sprintf("同集新版本 v%d，待确认洗版", it.Version)})
				}
			}
		}
	}
	// Avoid pushing two resolutions/subgroups of the same episode.
	selected = uniqueEpisodes(selected, priorities)
	for i := range selected {
		isNew := selected[i].Kind != "tv" || (selected[i].Episode != nil && *selected[i].Episode > maxExisting)
		rec, err := a.pushOne(ctx, sub, anime, &selected[i])
		if rec != nil {
			result.Records = append(result.Records, *rec)
		}
		if err != nil {
			result.Failed++
			a.Log.Warnf("push subscription %d item %d: %v", sub.ID, selected[i].ID, err)
		} else if rec != nil && (rec.Status == "pending" || rec.Status == "duplicate") {
			result.Skipped = append(result.Skipped, SkippedItem{Title: selected[i].RawTitle, Reason: rec.Reason})
		} else {
			result.Pushed++
			if isNew {
				result.NewEpisode = true
			}
			if !selected[i].IsBatch && selected[i].Episode != nil && selected[i].Version <= 1 && selected[i].PublishedAtCST != "" {
				sch.LearnedSamples = appendSample(sch.LearnedSamples, selected[i].PublishedAtCST)
			}
			if anime != nil && anime.Status == "hiatus" {
				_ = a.DB.UpdateAnimeStatus(anime.ID, "airing")
			}
		}
	}
	if result.Failed > 0 {
		// Keep short retries independent of the "found this week" flag.
		if !first || sub.BackfillPolicy != "all" {
			sch.LastOKAt = util.NowString()
		}
		sch.LearnedSamplesJSON = ""
		a.scheduleFailure(&sch, now, fmt.Errorf("%d 个推送任务失败", result.Failed))
		result.NextPollAt, result.State = sch.NextPollAt, sch.State
		return result, nil
	}
	sch.LastOKAt = util.NowString()
	sch.ConsecutiveFailures = 0
	sch.LastError = ""
	if cfg.Weekday >= 0 {
		preview := scheduler.Compute(now, cfg, sch)
		if first && result.Pushed > 0 {
			existing = a.existingEpisodes(sub, anime)
		}
		foundExisting := !preview.WindowStart.IsZero() && latestExistingEpisodePublishedSince(chosen, existing, preview.WindowStart)
		// The initial backfill can be weeks old. Only this window's releases
		// can suppress checks for the coming week.
		if (result.NewEpisode && !first) || foundExisting {
			// A new episode this week counts even when it was downloaded
			// manually before the subscription check ran. Otherwise the
			// subscription would stay stuck on "missed this week".
			sch.FoundThisWeek = true
			sch.MissedWeeks = 0
			sch.WeekKey = preview.WeekKey
		}
	} else if result.NewEpisode {
		sch.FoundThisWeek = true
		sch.MissedWeeks = 0
	}
	if sch.WeekdayCST < 0 {
		sch.State = "DAILY"
		if anime != nil && (anime.WeekdayJST > 6 || (anime.Kind != "" && anime.Kind != "tv")) {
			// Movies/OVA use a daily check rather than the keyword interval.
			h, m := util.ParseHHMM(settings.DailyCheck, "12:00")
			next := util.StartOfDay(now).Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
			if !next.After(now) {
				next = next.AddDate(0, 0, 1)
			}
			sch.NextPollAt = util.FormatTime(next)
		} else {
			interval := 30
			if sub.SourceID == "custom" {
				interval = 60
			} else if src, err := a.DB.GetSource(sub.SourceID); err == nil && src.IntervalMin > 0 {
				interval = src.IntervalMin
			}
			sch.NextPollAt = util.FormatTime(now.Add(time.Duration(interval)*time.Minute + deterministicJitter(sub.ID)))
		}
	} else {
		res := scheduler.Compute(now, cfg, sch)
		sch.State = res.State
		sch.WeekKey = res.WeekKey
		sch.NextPollAt = util.FormatTime(res.NextPollAt)
		sch.MissedWeeks = res.MissedWeeks
		sch.MissedWeekKey = res.MissedWeekKey
		sch.FoundThisWeek = res.FoundThisWeek
	}
	// A completion callback may have run while the RSS request was in flight.
	if anime != nil && (sch.MissedWeeks > prevMissed || sch.State == "HIATUS") {
		latest, e := a.DB.GetAnime(anime.ID)
		if e == nil && latest.Status == "archived" {
			return &CheckResult{Message: "本季完结，已归档", State: "DAILY", LogSkipped: true}, nil
		}
		if e == nil && latest.TotalEpisodes > 0 {
			if _, ready, _ := a.DB.CompletedSeason(sub.ID, latest.TotalEpisodes); ready {
				sch.State, sch.MissedWeeks, sch.MissedWeekKey = "DAILY", 0, ""
			}
		}
	}
	sch.LearnedSamplesJSON = ""
	_ = a.DB.SaveSchedule(&sch)
	if anime != nil && anime.Status != "finished" && sch.MissedWeeks >= settings.HiatusWeeks {
		_ = a.DB.UpdateAnimeStatus(anime.ID, "hiatus")
	}
	if sch.MissedWeeks > prevMissed || (sch.State == "HIATUS" && prevState != "HIATUS") {
		event := "missed_week"
		text := "本周窗口结束仍未取到新集"
		if sch.State == "HIATUS" {
			event = "hiatus"
			text = fmt.Sprintf("连续 %d 周未取到新集，已标记疑似停更", sch.MissedWeeks)
		}
		go a.notifySubscription(sub, anime, event, text)
	}
	result.State = sch.State
	result.NextPollAt = sch.NextPollAt
	if result.Pushed == 0 && result.Failed == 0 {
		_, fetchedMax := itemEpisodeRange(items)
		duplicates, waiting := 0, 0
		for _, rec := range result.Records {
			switch rec.Status {
			case "duplicate":
				duplicates++
			case "pending":
				waiting++
			}
		}
		result.Message = fmt.Sprintf("检查完成：抓取 %d，过滤 %d，候选 %d，选中 %d；偏移 %d，已有最大 %g，抓取最大 %d；重复 %d，等待 %d",
			result.Fetched, result.Filtered, len(chosen), len(selected), sub.Filters.EpisodeOffset, maxExisting, fetchedMax, duplicates, waiting)
	}
	return result, nil
}

func (a *App) ListSubscriptions() ([]model.Subscription, error) {
	list, err := a.DB.ListSubscriptions()
	if err != nil {
		return nil, err
	}
	for i := range list {
		sub := &list[i]
		var anime *model.Anime
		if sub.AnimeID != nil {
			anime, _ = a.DB.GetAnime(*sub.AnimeID)
		}
		local := a.localEpisodeSet(sub, anime)
		a.ensureStoredEpisodeOffsetWithLocal(sub, anime, local)
		existing := a.existingEpisodesFromLocal(sub, anime, local)
		if sub.AnimeID != nil && sub.Enabled && sub.AnimeStatus != "archived" {
			sub.SeasonNote = a.seasonNote(*sub.AnimeID)
		}
		if sub.AnimeID != nil {
			_, ready, _ := a.DB.CompletedSeason(sub.ID, sub.TotalEpisodes)
			sub.FinalePending = sub.Enabled && sub.AnimeStatus != "archived" && ready
			if sub.Enabled && sub.TotalEpisodes > 0 && !ready && existing[sub.TotalEpisodes] && sub.SeasonNote == "" && (sub.StatusChangedAt == "" || sub.StatusChangedAt == sub.CreatedAt) {
				sub.SeasonNote = "末集尚无下载完成记录"
			}
		}
		knownMax := a.knownMaxEpisode(sub, anime, existing)
		sub.AvailableCount = availableEpisodeCount(existing, knownMax)
		sub.MissingEpisodes = missingEpisodeNumbers(existing, knownMax)
	}
	return list, nil
}

func (a *App) ensureStoredEpisodeOffsetWithLocal(sub *model.Subscription, anime *model.Anime, local map[int]bool) {
	if sub == nil || sub.Filters.EpisodeOffsetAuto != "from_one" {
		return
	}
	rawMin, rawMax := a.DB.SubscriptionEpisodeRange(sub.ID)
	if rawMin <= 0 || len(local) == 0 {
		return
	}
	localMax := maxLocalEpisode(local)
	off := inferEpisodeOffset(rawMin, rawMax, local)
	if off == 0 && anime != nil && anime.TotalEpisodes > 0 && rawMax > anime.TotalEpisodes && allowsAbsoluteEpisodeOffset(anime) {
		// Bare absolute episode numbers such as 49..60 with a 12-episode
		// season: map the season's first file (49) to episode 1.
		off = rawMin - 1
	}
	if sub.Filters.EpisodeOffset > 0 {
		// Repair the common false positive where a newly available episode
		// (local 1-8, RSS 9) was mistaken for an absolute offset, but keep a
		// valid season offset such as 48.
		if off > 0 {
			if off != sub.Filters.EpisodeOffset {
				sub.Filters.EpisodeOffset = off
				_ = a.DB.UpdateSubscriptionFilters(sub.ID, sub.Filters)
			}
		} else if sub.Filters.EpisodeOffset <= 3 && ((rawMin > localMax && rawMin <= localMax+3) || rawMin == sub.Filters.EpisodeOffset+1) {
			sub.Filters.EpisodeOffset = 0
			_ = a.DB.UpdateSubscriptionFilters(sub.ID, sub.Filters)
		}
		return
	}
	if off > 0 && !allowsAbsoluteEpisodeOffset(anime) {
		off = 0
	}
	if off > 0 {
		sub.Filters.EpisodeOffset = off
		_ = a.DB.UpdateSubscriptionFilters(sub.ID, sub.Filters)
	}
}

func availableEpisodeCount(existing map[int]bool, total int) int {
	n := 0
	for ep := range existing {
		if ep <= 0 {
			continue
		}
		if total <= 0 || ep <= total {
			n++
		}
	}
	return n
}

func missingEpisodeNumbers(existing map[int]bool, total int) []int {
	max := total
	if max <= 0 {
		for ep := range existing {
			if ep > max {
				max = ep
			}
		}
	}
	var missing []int
	for ep := 1; ep <= max; ep++ {
		if !existing[ep] {
			missing = append(missing, ep)
		}
	}
	return missing
}

func (a *App) fetchParamsFor(sub *model.Subscription, anime *model.Anime) sources.FetchParams {
	p := sources.FetchParams{Title: sub.Title}
	if anime != nil {
		p.AnimeID = anime.ID
		p.MikanID = anime.MikanBangumiID
		p.MoeTagID = anime.MoeTagID
		p.Title = anime.TitleCN
		if p.Title == "" {
			p.Title = anime.Title
		}
		p.Names = animeNames(anime)
	}
	if v, ok := sub.Params["moe_tag_id"].(string); ok && v != "" {
		p.MoeTagID = v
	}
	if v, ok := sub.Params["keyword"].(string); ok {
		p.Keyword = v
	}
	if v, ok := sub.Params["url"].(string); ok {
		p.CustomURL = v
	}
	for _, sg := range sub.Subgroups {
		p.Subgroups = append(p.Subgroups, sources.SubgroupRef{Key: sg.SubgroupKey, Name: sg.Name, SourceGroupID: sg.SourceGroupID, SubgroupID: sg.SourceGroupID})
	}
	return p
}

func (a *App) ensureEpisodeOffset(sub *model.Subscription, anime *model.Anime, items []model.RSSItem) (int, bool) {
	if sub.Mode != "bangumi_subgroup" || sub.Filters.EpisodeOffsetAuto != "from_one" || anime == nil {
		return sub.Filters.EpisodeOffset, false
	}
	rawMin, rawMax := itemEpisodeRange(items)
	if rawMin <= 0 {
		return sub.Filters.EpisodeOffset, false
	}
	storedMin, storedMax := 0, 0
	if a.DB != nil {
		storedMin, storedMax = a.DB.SubscriptionEpisodeRange(sub.ID)
	}
	absoluteOffset := func() int {
		if anime.TotalEpisodes <= 0 || !allowsAbsoluteEpisodeOffset(anime) {
			return 0
		}
		if storedMin > 0 && storedMax >= storedMin {
			if storedMin <= 1 || storedMax <= anime.TotalEpisodes {
				return 0
			}
			return storedMin - 1
		}
		if rawMin <= 1 || rawMax <= anime.TotalEpisodes {
			return 0
		}
		return rawMax - anime.TotalEpisodes
	}
	if sub.Filters.EpisodeOffset > 0 {
		// Keep an existing season offset. A short RSS feed (only the newest
		// episodes) would otherwise infer a bogus smaller offset. Only clear
		// the common one-episode false positive.
		if sub.Filters.EpisodeOffset <= 3 && a.DB != nil {
			local := a.localEpisodeSet(sub, anime)
			if len(local) > 0 {
				localMax := maxLocalEpisode(local)
				if (rawMin > localMax && rawMin <= localMax+3) || rawMin == sub.Filters.EpisodeOffset+1 {
					return 0, true
				}
			}
		}
		return sub.Filters.EpisodeOffset, false
	}
	if a.DB != nil {
		local := a.localEpisodeSet(sub, anime)
		if len(local) > 0 {
			off := inferEpisodeOffset(rawMin, rawMax, local)
			if off == 0 {
				off = absoluteOffset()
			}
			if off > 0 && !allowsAbsoluteEpisodeOffset(anime) {
				off = 0
			}
			if off != sub.Filters.EpisodeOffset {
				return off, true
			}
			return sub.Filters.EpisodeOffset, false
		}
	}
	off := absoluteOffset()
	if off > 0 {
		return off, true
	}
	return sub.Filters.EpisodeOffset, false
}
func latestExistingEpisodePublishedSince(items []model.RSSItem, existing map[int]bool, since time.Time) bool {
	bestEp := 0.0
	bestAt := time.Time{}
	for _, it := range items {
		if it.IsBatch || it.Episode == nil {
			continue
		}
		if it.Version > 1 {
			continue
		}
		ep := *it.Episode
		if ep <= 0 || !existing[int(ep)] {
			continue
		}
		t, err := util.ParseTime(it.PublishedAtCST)
		if err != nil || t.IsZero() {
			continue
		}
		if ep > bestEp || (ep == bestEp && t.After(bestAt)) {
			bestEp = ep
			bestAt = t
		}
	}
	if bestEp == 0 {
		return false
	}
	return !bestAt.Before(since)
}

func itemEpisodeRange(items []model.RSSItem) (int, int) {
	lo, hi := 0, 0
	for _, it := range items {
		if it.IsBatch || it.Episode == nil {
			continue
		}
		ep := int(*it.Episode)
		if ep <= 0 {
			continue
		}
		if lo == 0 || ep < lo {
			lo = ep
		}
		if ep > hi {
			hi = ep
		}
	}
	return lo, hi
}

func allowsAbsoluteEpisodeOffset(anime *model.Anime) bool {
	if anime == nil {
		return false
	}
	period := regexp.MustCompile(`第\s*(\d{1,2})\s*期`)
	for _, title := range []string{anime.TitleCN, anime.Title} {
		if title == "" {
			continue
		}
		if titleparser.Parse(title).Season > 1 || period.MatchString(title) {
			return true
		}
	}
	return false
}

func maxLocalEpisode(local map[int]bool) int {
	max := 0
	for ep := range local {
		if ep > max {
			max = ep
		}
	}
	return max
}

func inferEpisodeOffset(rawMin, rawMax int, local map[int]bool) int {
	if rawMin <= 0 || rawMax < rawMin || len(local) == 0 {
		return 0
	}
	localMin, localMax, localCount := 0, 0, 0
	for ep := range local {
		if ep <= 0 {
			continue
		}
		localCount++
		if localMin == 0 || ep < localMin {
			localMin = ep
		}
		if ep > localMax {
			localMax = ep
		}
	}
	if localMin <= 0 || localMax <= 0 {
		return 0
	}
	// If the RSS range overlaps the local range, the two are already using the
	// same numbering. A short RSS feed often starts at episode 2 while local
	// files still contain episode 1; inferring an offset there would merge
	// episodes and hide new releases.
	if rawMin <= localMax && rawMax >= localMin {
		return 0
	}
	// A handful of newly released episodes just after the local range is
	// normal weekly growth, not an absolute-numbering season offset.
	if rawMin > localMax && rawMin <= localMax+3 {
		return 0
	}
	minOffset := rawMin - localMin
	maxOffset := rawMax - localMax
	choose := maxOffset
	rawCount := rawMax - rawMin + 1
	if localMin == 1 && rawCount >= localCount {
		choose = minOffset
	}
	if choose <= 0 {
		if minOffset > 0 {
			choose = minOffset
		} else if maxOffset > 0 {
			choose = maxOffset
		}
	}
	if choose <= 0 || choose >= rawMax {
		return 0
	}
	return choose
}

func applyEpisodeOffset(it model.RSSItem, f model.Filters) model.RSSItem {
	if it.Episode == nil || f.EpisodeOffset <= 0 {
		return it
	}
	ep := *it.Episode - float64(f.EpisodeOffset)
	if ep <= 0 {
		return it
	}
	it.Episode = &ep
	if it.EpisodeAbs != nil {
		abs := *it.EpisodeAbs - float64(f.EpisodeOffset)
		if abs > 0 {
			it.EpisodeAbs = &abs
		}
	}
	return it
}

func (a *App) scheduleFailure(sch *model.Schedule, now time.Time, err error) {
	sch.ConsecutiveFailures++
	sch.LastError = err.Error()
	backoff := 5 * time.Minute
	for i := 1; i < sch.ConsecutiveFailures && backoff < 6*time.Hour; i++ {
		backoff *= 2
	}
	if backoff > 6*time.Hour {
		backoff = 6 * time.Hour
	}
	settings := a.DB.Settings()
	cfg := scheduleConfig(*sch, settings)
	if sch.WeekdayCST >= 0 {
		probe := *sch
		probe.MissedWeekKey = "__probe"
		res := scheduler.Compute(now, cfg, probe)
		if !now.Before(res.WindowStart) && now.Before(res.WindowEnd) {
			// A week with a failed check must not count as a hiatus week.
			sch.MissedWeekKey = res.WeekKey
			if next := now.Add(backoff); next.After(res.WindowEnd) {
				sch.NextPollAt = util.FormatTime(res.WindowEnd)
			} else {
				sch.NextPollAt = util.FormatTime(next)
			}
		} else {
			sch.NextPollAt = util.FormatTime(now.Add(backoff))
		}
	} else {
		sch.NextPollAt = util.FormatTime(now.Add(backoff))
	}
	_ = a.DB.SaveSchedule(sch)
}

func (a *App) knownMaxEpisode(sub *model.Subscription, anime *model.Anime, existing map[int]bool) int {
	// Missing episodes are gaps inside the range the user has already
	// downloaded. Future/un-downloaded episodes are not "missing"; the check
	// scheduler is responsible for pushing those.
	max := 0
	for ep := range existing {
		if ep > max {
			max = ep
		}
	}
	if anime != nil && anime.TotalEpisodes > 0 && max > anime.TotalEpisodes {
		max = anime.TotalEpisodes
	}
	return max
}

func (a *App) maxExistingEpisode(sub *model.Subscription, anime *model.Anime) float64 {
	// Only downloaded records and local files count as "existing". RSS items
	// must not be included here: a newly fetched episode would otherwise mark
	// itself as already present and never be pushed.
	max := 0.0
	for ep := range a.existingEpisodes(sub, anime) {
		if float64(ep) > max {
			max = float64(ep)
		}
	}
	return max
}

func normalizeEpisodeVersions(versions map[int]int, offset int) map[int]int {
	if offset <= 0 || len(versions) == 0 {
		return versions
	}
	out := make(map[int]int, len(versions))
	for ep, v := range versions {
		key := normalizeEpisode(ep, offset)
		if key > 0 && v > out[key] {
			out[key] = v
		}
	}
	return out
}

func itemMatchesAnime(it *model.RSSItem, anime *model.Anime) bool {
	if anime == nil {
		return true
	}
	if it.BangumiID != nil && *it.BangumiID == anime.ID {
		// bangumi.moe items carry no anime id until mapped; when we did map,
		// trust the mapping only if the title still matches a known name.
	}
	names := animeNames(anime)
	if len(names) == 0 {
		return true
	}
	title := normalizeTitle(it.RawTitle)
	for _, n := range names {
		n = normalizeTitle(n)
		if n != "" && strings.Contains(title, n) {
			return true
		}
	}
	// Mikan RSS is already scoped to the anime; allow it if the subgroup RSS
	// was fetched for this anime.
	if it.SourceID == "mikan" {
		return true
	}
	return false
}

func subgroupNames(it model.RSSItem) []string {
	if it.SubgroupKey == "" {
		return nil
	}
	return strings.FieldsFunc(it.SubgroupKey, func(r rune) bool { return r == '&' || r == '＆' })
}

func chooseBest(items []model.RSSItem, prio map[int64]int) []model.RSSItem {
	groups := map[string]int{}
	var out []model.RSSItem
	for _, it := range items {
		key := fmt.Sprintf("hash:%s%s", it.InfoHash, it.DedupeKey)
		if it.Episode != nil {
			key = fmt.Sprintf("ep:%g", *it.Episode)
		}
		if idx, ok := groups[key]; ok {
			cur := out[idx]
			cp, cok := prio[it.ID]
			np, nok := prio[cur.ID]
			if !cok {
				cp = 1 << 20
			}
			if !nok {
				np = 1 << 20
			}
			if cp < np || (cp == np && it.Version > cur.Version) || (cp == np && it.Version == cur.Version && it.PublishedAtCST > cur.PublishedAtCST) {
				out[idx] = it
			}
			continue
		}
		groups[key] = len(out)
		out = append(out, it)
	}
	return out
}

func episodeExists(existing map[int]bool, it model.RSSItem) bool {
	if it.Episode == nil {
		return false
	}
	return existing[int(*it.Episode)]
}

func episodeOf(it model.RSSItem) float64 {
	if it.Episode == nil {
		return 0
	}
	return *it.Episode
}

func uniqueEpisodes(items []model.RSSItem, priorities map[string]int) []model.RSSItem {
	seen := map[string]bool{}
	var out []model.RSSItem
	for _, it := range items {
		key := ""
		if it.Episode != nil {
			key = fmt.Sprintf("ep:%g", *it.Episode)
		} else {
			key = "hash:" + it.InfoHash + it.DedupeKey
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, it)
	}
	return out
}

func animeWeekdayCST(anime *model.Anime, t string) int {
	if anime == nil || anime.WeekdayJST < 0 || anime.WeekdayJST > 6 {
		return -1
	}
	if anime.Kind != "" && anime.Kind != "tv" {
		return -1
	}
	h, _ := util.ParseHHMM(t, "22:00")
	if h < 6 {
		return (anime.WeekdayJST + 1) % 7
	}
	return anime.WeekdayJST
}

func manualWeekdayValue(sub *model.Subscription) (int, bool) {
	if sub == nil {
		return -1, false
	}
	v, ok := sub.Params["weekday_cst"].(float64)
	if !ok {
		return -1, false
	}
	wd := int(v)
	if wd < -1 || wd > 6 {
		return -1, false
	}
	return wd, true
}

func learnScheduleFromItems(items []model.RSSItem) (string, int, []time.Time, bool) {
	byEpisode := map[float64]time.Time{}
	for _, it := range items {
		if it.IsBatch || it.Episode == nil || it.PublishedAtCST == "" {
			continue
		}
		if it.Kind != "" && it.Kind != "tv" {
			continue
		}
		// v2/v3 releases are replacements, not new episodes. They must not
		// influence the weekly T or weekday.
		if it.Version > 1 {
			continue
		}
		ep := *it.Episode
		if ep <= 0 {
			continue
		}
		t, err := util.ParseTime(it.PublishedAtCST)
		if err != nil || t.IsZero() {
			continue
		}
		// Keep the earliest v1 release for each episode so duplicate subgroup
		// entries or a later re-upload cannot move the schedule.
		if prev, ok := byEpisode[ep]; !ok || t.Before(prev) {
			byEpisode[ep] = t
		}
	}
	samples := make([]time.Time, 0, len(byEpisode))
	for _, t := range byEpisode {
		samples = append(samples, t)
	}
	if len(samples) < 3 {
		return "", -1, nil, false
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i].Before(samples[j]) })
	if len(samples) > 4 {
		samples = samples[len(samples)-4:]
	}
	t, wd, ok := scheduler.LearnWindow(samples, "")
	return t, wd, samples, ok
}

func scheduleConfig(sch model.Schedule, s model.Settings) scheduler.Config {
	return scheduler.Config{Weekday: sch.WeekdayCST, T: sch.TCST, HighInterval: time.Duration(s.HighIntervalMin) * time.Minute, DailyCheck: s.DailyCheck, HiatusWeeks: s.HiatusWeeks, AutoReplace: s.AutoReplace}
}

func applyLearnedWindow(sub *model.Subscription, sch *model.Schedule, samples []time.Time) {
	locked := ""
	if sch.TLocked {
		locked = sch.TCST
	}
	t, wd, ok := scheduler.LearnWindow(samples, locked)
	if !ok {
		return
	}
	if manual, set := manualWeekdayValue(sub); set {
		// A manually selected weekday is a civil date, not a broadcast night.
		if manual < 0 {
			return
		}
		wd = manual
	}
	sch.TCST, sch.WeekdayCST = t, wd
}

// Repair the weekday/time pair before polling after an upgrade. A due job
// must still run immediately, even if the new schedule points into the future.
func (a *App) repairLearnedWindows(now time.Time) {
	subs, err := a.DB.ListSubscriptions()
	if err != nil {
		return
	}
	settings := a.DB.Settings()
	for i := range subs {
		sub := &subs[i]
		sch := sub.Schedule
		if sch == nil || !sub.Enabled || sub.AnimeStatus == "archived" {
			continue
		}
		day, clock := sch.WeekdayCST, sch.TCST
		applyLearnedWindow(sub, sch, parseSamples(sch.LearnedSamples))
		if day == sch.WeekdayCST && clock == sch.TCST {
			continue
		}
		if day != sch.WeekdayCST {
			sch.WeekKey = ""
			sch.FoundThisWeek = false
			sch.MissedWeekKey = ""
			sch.MissedWeeks = 0
		}
		if sch.NextPollAt > util.FormatTime(now) && sch.ConsecutiveFailures == 0 {
			r := scheduler.Compute(now, scheduleConfig(*sch, settings), *sch)
			sch.NextPollAt = util.FormatTime(r.NextPollAt)
			if !now.Before(r.WindowStart) && now.Before(r.WindowEnd) {
				sch.NextPollAt = util.FormatTime(now)
			}
			if sch.PauseUntil > sch.NextPollAt {
				sch.NextPollAt = sch.PauseUntil
			}
		}
		if err := a.DB.SaveSchedule(sch); err != nil && a.Log != nil {
			a.Log.Warnf("repair schedule %d: %v", sub.ID, err)
		}
	}
}

func appendSample(samples []string, published string) []string {
	for _, s := range samples {
		if s == published {
			return samples
		}
	}
	samples = append(samples, published)
	if len(samples) > 4 {
		samples = samples[len(samples)-4:]
	}
	return samples
}

func parseSamples(samples []string) []time.Time {
	var out []time.Time
	for _, s := range samples {
		if t, err := util.ParseTime(s); err == nil {
			out = append(out, t)
		}
	}
	return out
}

func deterministicJitter(id int64) time.Duration {
	return time.Duration((id*97)%300) * time.Second
}

func latestOnly(items []model.RSSItem) []model.RSSItem {
	latest := 0.0
	for _, it := range items {
		if !it.IsBatch && episodeOf(it) > latest {
			latest = episodeOf(it)
		}
	}
	if latest == 0 {
		return items
	}
	for _, it := range items {
		if !it.IsBatch && episodeOf(it) == latest {
			return []model.RSSItem{it}
		}
	}
	return nil
}

func (a *App) notifySubscription(sub *model.Subscription, anime *model.Anime, event, text string) {
	a.Notify(event, subscriptionNotice(sub, anime, text))
}

func subscriptionNotice(sub *model.Subscription, anime *model.Anime, text string) NotifyData {
	title := ""
	total := 0
	if anime != nil {
		title = anime.TitleCN
		if title == "" {
			title = anime.Title
		}
		if title == "" {
			title = anime.TitleJP
		}
		total = anime.TotalEpisodes
	}
	if title == "" && sub != nil {
		title = sub.Title
	}
	var sid *int64
	if sub != nil {
		id := sub.ID
		sid = &id
	}
	return NotifyData{Title: title, Season: 1, Total: total, Text: text, SubscriptionID: sid}
}

// Refresh metadata without running feed selection or queueing downloads.
func (a *App) RefreshSubscriptionTotal(id int64) (*model.Subscription, error) {
	sub, err := a.DB.GetSubscription(id)
	if err != nil {
		return nil, err
	}
	if sub.AnimeID == nil || !sub.Enabled || sub.AnimeStatus == "archived" {
		return sub, nil
	}
	a.reconcileSeason(*sub.AnimeID, nil, onDemand)
	sub, err = a.DB.GetSubscription(id)
	if err != nil {
		return nil, err
	}
	if sub.AnimeID != nil && sub.Enabled {
		sub.SeasonNote = a.seasonNote(*sub.AnimeID)
		_, sub.FinalePending, _ = a.DB.CompletedSeason(id, sub.TotalEpisodes)
	}
	return sub, nil
}
