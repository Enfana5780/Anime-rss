package service

import (
	"testing"
	"time"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func TestLearnScheduleFromItems(t *testing.T) {
	mk := func(ep float64, published string) model.RSSItem {
		return model.RSSItem{Episode: &ep, Kind: "tv", PublishedAtCST: published}
	}
	items := []model.RSSItem{
		mk(3, "2026-11-18T21:05:00+08:00"),
		mk(1, "2026-11-04T21:03:00+08:00"),
		mk(2, "2026-11-11T21:01:00+08:00"),
	}
	gotT, gotWD, samples, ok := learnScheduleFromItems(items)
	if !ok || gotT != "21:01" || gotWD != 3 || len(samples) != 3 {
		t.Fatalf("learned T=%q weekday=%d samples=%d ok=%v", gotT, gotWD, len(samples), ok)
	}
	if _, _, _, ok := learnScheduleFromItems(items[:2]); ok {
		t.Fatal("two samples should not learn a schedule")
	}
}

func TestApplyEpisodeOffset(t *testing.T) {
	ep := 50.0
	abs := 50.0
	it := model.RSSItem{Episode: &ep, EpisodeAbs: &abs}
	got := applyEpisodeOffset(it, model.Filters{EpisodeOffset: 40})
	if got.Episode == nil || *got.Episode != 10 {
		t.Fatalf("episode = %v", got.Episode)
	}
	if got.EpisodeAbs == nil || *got.EpisodeAbs != 10 {
		t.Fatalf("abs = %v", got.EpisodeAbs)
	}
	// Raw item is not mutated.
	if *it.Episode != 50 {
		t.Fatal("input was mutated")
	}
}

func TestEnsureEpisodeOffset(t *testing.T) {
	a := &App{}
	ep := 50.0
	sub := &model.Subscription{Mode: "bangumi_subgroup", Filters: model.Filters{EpisodeOffsetAuto: "from_one"}}
	anime := &model.Anime{Title: "药屋少女第三季", TotalEpisodes: 10}
	off, changed := a.ensureEpisodeOffset(sub, anime, []model.RSSItem{{Episode: &ep}})
	if !changed || off != 40 {
		t.Fatalf("off=%d changed=%v", off, changed)
	}
	sub.Filters.EpisodeOffset = 3
	if off, changed := a.ensureEpisodeOffset(sub, anime, []model.RSSItem{{Episode: &ep}}); changed || off != 3 {
		t.Fatalf("manual offset should be kept: %d %v", off, changed)
	}
	// Season 1 shows should not be shifted just because the RSS item number is
	// larger than the known episode count; those are normally new episodes.
	sub.Filters.EpisodeOffset = 0
	firstSeason := &model.Anime{Title: "世界最强的魔女，就此开始", TotalEpisodes: 10}
	if off, changed := a.ensureEpisodeOffset(sub, firstSeason, []model.RSSItem{{Episode: &ep}}); changed || off != 0 {
		t.Fatalf("first season should keep absolute numbering: %d %v", off, changed)
	}
}

func TestInferEpisodeOffset(t *testing.T) {
	local := func(from, to int) map[int]bool {
		out := map[int]bool{}
		for i := from; i <= to; i++ {
			out[i] = true
		}
		return out
	}
	cases := []struct {
		name           string
		rawMin, rawMax int
		local          map[int]bool
		want           int
	}{
		{"full season absolute to relative", 49, 57, local(1, 9), 48},
		{"behind season", 49, 57, local(1, 5), 48},
		{"late local files", 49, 57, local(5, 9), 48},
		{"short recent feed", 53, 57, local(1, 9), 48},
		{"already absolute", 49, 57, local(49, 57), 0},
		{"already relative", 1, 9, local(1, 9), 0},
		{"recent feed starts at 2", 2, 9, local(1, 9), 0},
		{"recent feed overlaps local", 8, 12, local(1, 9), 0},
		{"single new episode", 9, 9, local(1, 8), 0},
		{"small gap new episodes", 10, 18, local(1, 9), 0},
		{"single episode", 50, 50, local(1, 1), 49},
	}
	for _, tc := range cases {
		if got := inferEpisodeOffset(tc.rawMin, tc.rawMax, tc.local); got != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestNormalizeEpisode(t *testing.T) {
	if got := normalizeEpisode(49, 48); got != 1 {
		t.Fatalf("got %d, want 1", got)
	}
	if got := normalizeEpisode(9, 48); got != 9 {
		t.Fatalf("got %d, want 9", got)
	}
	if got := normalizeEpisode(49, 0); got != 49 {
		t.Fatalf("got %d, want 49", got)
	}
}

func TestNormalizeEpisodeVersions(t *testing.T) {
	got := normalizeEpisodeVersions(map[int]int{49: 2, 57: 3, 1: 1}, 48)
	if got[1] != 2 || got[9] != 3 {
		t.Fatalf("versions = %v", got)
	}
}

func TestAnimeWeekdayCST(t *testing.T) {
	anime := &model.Anime{WeekdayJST: 5, Kind: "tv"} // Friday JST
	if got := animeWeekdayCST(anime, "23:25"); got != 5 {
		t.Fatalf("Friday evening weekday = %d, want 5", got)
	}
	if got := animeWeekdayCST(anime, "01:25"); got != 6 {
		t.Fatalf("late-night weekday = %d, want 6", got)
	}
}

func TestLearnScheduleUsesEarliestNightWeekday(t *testing.T) {
	items := []model.RSSItem{
		{Episode: floatPtr(11), PublishedAtCST: util.FormatTime(time.Date(2026, 11, 20, 23, 30, 0, 0, util.CST))},
		{Episode: floatPtr(12), PublishedAtCST: util.FormatTime(time.Date(2026, 11, 28, 1, 25, 0, 0, util.CST))},
		{Episode: floatPtr(13), PublishedAtCST: util.FormatTime(time.Date(2026, 11, 27, 23, 30, 0, 0, util.CST))},
		{Episode: floatPtr(14), PublishedAtCST: util.FormatTime(time.Date(2026, 12, 5, 1, 25, 0, 0, util.CST))},
		{Episode: floatPtr(15), PublishedAtCST: util.FormatTime(time.Date(2026, 12, 4, 23, 30, 0, 0, util.CST))},
	}
	gotT, gotWD, _, ok := learnScheduleFromItems(items)
	if !ok {
		t.Fatal("expected schedule to be learned")
	}
	if gotT != "23:30" {
		t.Fatalf("T = %q, want 23:30", gotT)
	}
	if gotWD != 5 {
		t.Fatalf("weekday = %d, want 5 (Friday)", gotWD)
	}
}

func floatPtr(v float64) *float64 { return &v }

func TestLearnScheduleIgnoresReplacementVersion(t *testing.T) {
	items := []model.RSSItem{
		// A v2 replacement published on Tuesday 22:00 must not move the
		// schedule of a Sunday 00:30 show.
		{Episode: floatPtr(9), Version: 2, PublishedAtCST: "2026-12-01T22:00:00+08:00"},
		{Episode: floatPtr(11), Version: 2, PublishedAtCST: "2026-12-01T22:00:00+08:00"},
		{Episode: floatPtr(10), PublishedAtCST: "2026-11-29T00:30:00+08:00"},
		{Episode: floatPtr(9), PublishedAtCST: "2026-11-22T00:30:00+08:00"},
		{Episode: floatPtr(8), PublishedAtCST: "2026-11-15T00:30:00+08:00"},
		{Episode: floatPtr(7), PublishedAtCST: "2026-11-08T00:30:00+08:00"},
	}
	gotT, gotWD, samples, ok := learnScheduleFromItems(items)
	if !ok {
		t.Fatal("expected schedule to be learned")
	}
	if gotT != "00:30" {
		t.Fatalf("T = %q, want 00:30", gotT)
	}
	if gotWD != 0 {
		t.Fatalf("weekday = %d, want 0 (Sunday)", gotWD)
	}
	if len(samples) != 4 {
		t.Fatalf("samples = %d, want 4 v1 episodes", len(samples))
	}
}

func TestLatestExistingEpisodeIgnoresReplacementVersion(t *testing.T) {
	ep9 := 9.0
	items := []model.RSSItem{
		{Episode: &ep9, Version: 1, PublishedAtCST: "2026-11-22T00:30:00+08:00"},
		{Episode: &ep9, Version: 2, PublishedAtCST: "2026-12-01T22:00:00+08:00"},
	}
	since := time.Date(2026, 11, 29, 0, 15, 0, 0, util.CST)
	if latestExistingEpisodePublishedSince(items, map[int]bool{9: true}, since) {
		t.Fatal("v2 replacement must not count as this week's new episode")
	}
}
