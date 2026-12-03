package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Enfana5780/anime-rss/internal/db"
	"github.com/Enfana5780/anime-rss/internal/model"
)

func TestListSubscriptionsInfersSeasonOffsetFromLocalFiles(t *testing.T) {
	root := t.TempDir()
	d, err := db.Open(filepath.Join(root, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.SetSetting("save_root", root); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("default_template", "${title}"); err != nil {
		t.Fatal(err)
	}

	anime := &model.Anime{
		Title: "药屋少女的呢喃 第三季", TitleCN: "药屋少女的呢喃 第三季",
		Status: "airing", Kind: "tv", TotalEpisodes: 0,
	}
	animeID, err := d.CreateAnime(anime)
	if err != nil {
		t.Fatal(err)
	}
	anime.ID = animeID
	sub := &model.Subscription{
		AnimeID: &animeID, Title: anime.Title, Mode: "bangumi_subgroup", SourceID: "mikan",
		SaveTemplate: "${title}", Enabled: true,
		Filters: model.Filters{EpisodeOffsetAuto: "from_one", Language: "any", Resolutions: []string{"1080p"}},
	}
	subID, err := d.CreateSubscription(sub)
	if err != nil {
		t.Fatal(err)
	}
	bid := animeID
	for ep := 49; ep <= 57; ep++ {
		value := float64(ep)
		hash := "hash-" + string(rune('a'+ep-49))
		if _, _, err := d.UpsertRSSItem(&model.RSSItem{
			SourceID: "mikan", InfoHash: hash, DedupeKey: hash, GUID: "mikan:" + hash,
			SubscriptionID: &subID, BangumiID: &bid, SubgroupKey: "test",
			RawTitle: "Kusuriya no Hitorigoto - " + string(rune('0'+ep/10)) + string(rune('0'+ep%10)),
			Episode:  &value, Resolution: "1080p", Kind: "tv",
		}); err != nil {
			t.Fatal(err)
		}
	}

	folder := filepath.Join(root, anime.TitleCN)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for ep := 1; ep <= 9; ep++ {
		name := filepath.Join(folder, "The.Apothecary.Diaries.S03E0"+string(rune('0'+ep))+".1080p.mkv")
		if err := os.WriteFile(name, []byte("video"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	a := &App{DB: d}
	list, err := a.ListSubscriptions()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("subscriptions = %d, want 1", len(list))
	}
	got := list[0]
	if got.Filters.EpisodeOffset != 48 {
		t.Fatalf("episode offset = %d, want 48", got.Filters.EpisodeOffset)
	}
	if got.AvailableCount != 9 {
		t.Fatalf("available = %d, want 9", got.AvailableCount)
	}
	if len(got.MissingEpisodes) != 0 {
		t.Fatalf("missing = %v, want none", got.MissingEpisodes)
	}
	if max := a.maxExistingEpisode(&got, anime); max != 9 {
		t.Fatalf("max existing = %v, want 9", max)
	}

	anime.TotalEpisodes = 24
	if err := d.UpdateAnime(anime); err != nil {
		t.Fatal(err)
	}
	list, err = a.ListSubscriptions()
	if err != nil {
		t.Fatal(err)
	}
	got = list[0]
	if got.AvailableCount != 9 {
		t.Fatalf("available after total = %d, want 9", got.AvailableCount)
	}
	if len(got.MissingEpisodes) != 15 || got.MissingEpisodes[0] != 10 || got.MissingEpisodes[14] != 24 {
		t.Fatalf("missing after total = %v, want 10..24", got.MissingEpisodes)
	}
}

func TestListSubscriptionsRepairsShortRSSOffset(t *testing.T) {
	root := t.TempDir()
	d, err := db.Open(filepath.Join(root, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.SetSetting("save_root", root); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting("default_template", "${title}"); err != nil {
		t.Fatal(err)
	}

	anime := &model.Anime{
		Title: "世界最强的魔女，就此开始", TitleCN: "世界最强的魔女，就此开始",
		Status: "airing", Kind: "tv", TotalEpisodes: 0,
	}
	animeID, err := d.CreateAnime(anime)
	if err != nil {
		t.Fatal(err)
	}
	anime.ID = animeID
	sub := &model.Subscription{
		AnimeID: &animeID, Title: anime.Title, Mode: "bangumi_subgroup", SourceID: "mikan",
		SaveTemplate: "${title}", Enabled: true,
		Filters: model.Filters{
			EpisodeOffset: 1, EpisodeOffsetAuto: "from_one",
			Language: "any", Resolutions: []string{"1080p"},
		},
	}
	subID, err := d.CreateSubscription(sub)
	if err != nil {
		t.Fatal(err)
	}
	bid := animeID
	for ep := 2; ep <= 9; ep++ {
		value := float64(ep)
		hash := "short-rss-" + string(rune('a'+ep-2))
		if _, _, err := d.UpsertRSSItem(&model.RSSItem{
			SourceID: "mikan", InfoHash: hash, DedupeKey: hash, GUID: "mikan:" + hash,
			SubscriptionID: &subID, BangumiID: &bid, SubgroupKey: "ani",
			RawTitle: "Show - " + string(rune('0'+ep/10)) + string(rune('0'+ep%10)),
			Episode:  &value, Resolution: "1080p", Kind: "tv",
		}); err != nil {
			t.Fatal(err)
		}
	}

	folder := filepath.Join(root, anime.TitleCN)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for ep := 1; ep <= 9; ep++ {
		name := filepath.Join(folder, "[Test] 世界最强的魔女，就此开始 - "+string(rune('0'+ep/10))+string(rune('0'+ep%10))+" [1080p].mkv")
		if err := os.WriteFile(name, []byte("video"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	a := &App{DB: d}
	list, err := a.ListSubscriptions()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("subscriptions = %d, want 1", len(list))
	}
	got := list[0]
	if got.Filters.EpisodeOffset != 0 {
		t.Fatalf("episode offset = %d, want 0", got.Filters.EpisodeOffset)
	}
	if got.AvailableCount != 9 {
		t.Fatalf("available = %d, want 9", got.AvailableCount)
	}
	if len(got.MissingEpisodes) != 0 {
		t.Fatalf("missing = %v, want none", got.MissingEpisodes)
	}
	if max := a.maxExistingEpisode(&got, anime); max != 9 {
		t.Fatalf("max existing = %v, want 9", max)
	}
}
