package service

import (
	"testing"

	"github.com/Enfana5780/anime-rss/internal/model"
)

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
	anime := &model.Anime{TotalEpisodes: 10}
	off, changed := a.ensureEpisodeOffset(sub, anime, []model.RSSItem{{Episode: &ep}})
	if !changed || off != 40 {
		t.Fatalf("off=%d changed=%v", off, changed)
	}
	sub.Filters.EpisodeOffset = 3
	if off, changed := a.ensureEpisodeOffset(sub, anime, []model.RSSItem{{Episode: &ep}}); changed || off != 3 {
		t.Fatalf("manual offset should be kept: %d %v", off, changed)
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
		{"second season start", 10, 18, local(1, 9), 9},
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
