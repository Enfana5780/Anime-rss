package service

import (
	"os"
	"path/filepath"
	"strconv"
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

	anime.TotalEpisodes = 57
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
	if len(got.MissingEpisodes) != 0 {
		t.Fatalf("future episodes must not count as missing: %v", got.MissingEpisodes)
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

func TestMaxExistingIgnoresRSSItems(t *testing.T) {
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
	anime := &model.Anime{Title: "Show", TitleCN: "Show", Status: "airing", Kind: "tv"}
	animeID, err := d.CreateAnime(anime)
	if err != nil {
		t.Fatal(err)
	}
	anime.ID = animeID
	sub := &model.Subscription{
		AnimeID: &animeID, Title: "Show", Mode: "bangumi_subgroup", SourceID: "mikan",
		SaveTemplate: "${title}", Enabled: true,
		Filters: model.Filters{EpisodeOffsetAuto: "from_one", Language: "any", Resolutions: []string{"1080p"}},
	}
	subID, err := d.CreateSubscription(sub)
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(root, "Show")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for ep := 1; ep <= 9; ep++ {
		p := filepath.Join(folder, "Show - "+string(rune('0'+ep/10))+string(rune('0'+ep%10))+" [1080p].mkv")
		if err := os.WriteFile(p, []byte("video"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ep := 10.0
	if _, _, err := d.UpsertRSSItem(&model.RSSItem{
		SourceID: "mikan", InfoHash: "ep10", DedupeKey: "ep10", GUID: "ep10",
		SubscriptionID: &subID, BangumiID: &animeID, SubgroupKey: "test",
		RawTitle: "Show - 10 [1080p]", Episode: &ep, Resolution: "1080p", Kind: "tv",
	}); err != nil {
		t.Fatal(err)
	}
	a := &App{DB: d}
	got := a.maxExistingEpisode(&model.Subscription{ID: subID, Filters: model.Filters{EpisodeOffsetAuto: "from_one"}}, anime)
	if got != 9 {
		t.Fatalf("max existing = %v, want 9 (RSS 10 must not count)", got)
	}
}

func TestMissingCountUsesKnownEpisodesNotFutureTotal(t *testing.T) {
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
	anime := &model.Anime{Title: "Show", TitleCN: "Show", Status: "airing", Kind: "tv", TotalEpisodes: 57}
	animeID, err := d.CreateAnime(anime)
	if err != nil {
		t.Fatal(err)
	}
	anime.ID = animeID
	sub := &model.Subscription{
		AnimeID: &animeID, Title: "Show", Mode: "bangumi_subgroup", SourceID: "mikan",
		SaveTemplate: "${title}", Enabled: true,
		Filters: model.Filters{EpisodeOffsetAuto: "from_one", Language: "any", Resolutions: []string{"1080p"}},
	}
	subID, err := d.CreateSubscription(sub)
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(root, "Show")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, ep := range []int{1, 2, 3, 5} {
		p := filepath.Join(folder, "Show - "+string(rune('0'+ep))+" [1080p].mkv")
		if err := os.WriteFile(p, []byte("video"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ep := 10.0
	if _, _, err := d.UpsertRSSItem(&model.RSSItem{
		SourceID: "mikan", InfoHash: "ep10-known", DedupeKey: "ep10-known", GUID: "ep10-known",
		SubscriptionID: &subID, BangumiID: &animeID, SubgroupKey: "test",
		RawTitle: "Show - 10 [1080p]", Episode: &ep, Resolution: "1080p", Kind: "tv",
	}); err != nil {
		t.Fatal(err)
	}
	a := &App{DB: d}
	list, err := a.ListSubscriptions()
	if err != nil {
		t.Fatal(err)
	}
	got := list[0]
	if got.AvailableCount != 4 {
		t.Fatalf("available = %d, want 4", got.AvailableCount)
	}
	want := []int{4}
	if len(got.MissingEpisodes) != len(want) || got.MissingEpisodes[0] != 4 {
		t.Fatalf("missing = %v, want %v", got.MissingEpisodes, want)
	}
}

func TestS03E09IsNewEpisodeNotOffset(t *testing.T) {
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
	anime := &model.Anime{Title: "乱马第三季", TitleCN: "乱马第三季", Status: "airing", Kind: "tv", TotalEpisodes: 12}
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
	folder := filepath.Join(root, anime.TitleCN)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for ep := 1; ep <= 8; ep++ {
		p := filepath.Join(folder, "Ranma - S03E0"+string(rune('0'+ep))+" [1080p].mkv")
		if err := os.WriteFile(p, []byte("video"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ep := 9.0
	if _, _, err := d.UpsertRSSItem(&model.RSSItem{
		SourceID: "mikan", InfoHash: "ranma-s03e09", DedupeKey: "ranma-s03e09", GUID: "ranma-s03e09",
		SubscriptionID: &subID, BangumiID: &animeID, SubgroupKey: "test",
		RawTitle: "Ranma - S03E09 [1080p]", Episode: &ep, Resolution: "1080p", Kind: "tv",
	}); err != nil {
		t.Fatal(err)
	}
	a := &App{DB: d}
	list, err := a.ListSubscriptions()
	if err != nil {
		t.Fatal(err)
	}
	got := list[0]
	if got.Filters.EpisodeOffset != 0 {
		t.Fatalf("offset = %d, want 0", got.Filters.EpisodeOffset)
	}
	if got.AvailableCount != 8 || len(got.MissingEpisodes) != 0 {
		t.Fatalf("available=%d missing=%v", got.AvailableCount, got.MissingEpisodes)
	}
	if max := a.maxExistingEpisode(&got, anime); max != 8 {
		t.Fatalf("max existing = %v, want 8", max)
	}
	if off, changed := a.ensureEpisodeOffset(&got, anime, []model.RSSItem{{Episode: &ep, Kind: "tv"}}); changed || off != 0 {
		t.Fatalf("ensure offset = %d changed=%v, want 0 false", off, changed)
	}
}

func TestAbsoluteSeasonRangeMapsToOffset(t *testing.T) {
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
	anime := &model.Anime{Title: "药屋少女第三季", TitleCN: "药屋少女第三季", Status: "airing", Kind: "tv", TotalEpisodes: 12}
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
	folder := filepath.Join(root, anime.TitleCN)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, ep := range []int{49, 50, 51, 53} {
		p := filepath.Join(folder, "Show - "+strconv.Itoa(ep)+" [1080p].mkv")
		if err := os.WriteFile(p, []byte("video"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for ep := 49; ep <= 60; ep++ {
		value := float64(ep)
		hash := "absolute-" + strconv.Itoa(ep)
		if _, _, err := d.UpsertRSSItem(&model.RSSItem{
			SourceID: "mikan", InfoHash: hash, DedupeKey: hash, GUID: hash,
			SubscriptionID: &subID, BangumiID: &animeID, SubgroupKey: "test",
			RawTitle: "Show - " + strconv.Itoa(ep) + " [1080p]", Episode: &value, Resolution: "1080p", Kind: "tv",
		}); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{DB: d}
	list, err := a.ListSubscriptions()
	if err != nil {
		t.Fatal(err)
	}
	got := list[0]
	if got.Filters.EpisodeOffset != 48 {
		t.Fatalf("offset = %d, want 48", got.Filters.EpisodeOffset)
	}
	if got.AvailableCount != 4 {
		t.Fatalf("available = %d, want 4", got.AvailableCount)
	}
	want := []int{4}
	if len(got.MissingEpisodes) != len(want) || got.MissingEpisodes[0] != 4 {
		t.Fatalf("missing = %v, want %v", got.MissingEpisodes, want)
	}
}

func TestSeasonOffsetSurvivesShortFeed(t *testing.T) {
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
	anime := &model.Anime{Title: "药屋少女第三季", TitleCN: "药屋少女第三季", Status: "airing", Kind: "tv", TotalEpisodes: 12}
	animeID, err := d.CreateAnime(anime)
	if err != nil {
		t.Fatal(err)
	}
	anime.ID = animeID
	sub := &model.Subscription{
		AnimeID: &animeID, Title: anime.Title, Mode: "bangumi_subgroup", SourceID: "mikan",
		SaveTemplate: "${title}", Enabled: true,
		Filters: model.Filters{EpisodeOffsetAuto: "from_one", EpisodeOffset: 48, Language: "any", Resolutions: []string{"1080p"}},
	}
	subID, err := d.CreateSubscription(sub)
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(root, anime.TitleCN)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, ep := range []int{49, 50, 51, 53} {
		p := filepath.Join(folder, "Show - "+strconv.Itoa(ep)+" [1080p].mkv")
		if err := os.WriteFile(p, []byte("video"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Stored history only reaches 52; fallback must still keep offset 48.
	for ep := 49; ep <= 52; ep++ {
		value := float64(ep)
		hash := "short-stored-" + strconv.Itoa(ep)
		if _, _, err := d.UpsertRSSItem(&model.RSSItem{
			SourceID: "mikan", InfoHash: hash, DedupeKey: hash, GUID: hash,
			SubscriptionID: &subID, BangumiID: &animeID, SubgroupKey: "test",
			RawTitle: "Show - " + strconv.Itoa(ep) + " [1080p]", Episode: &value, Resolution: "1080p", Kind: "tv",
		}); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{DB: d}
	got, err := d.GetSubscription(subID)
	if err != nil {
		t.Fatal(err)
	}
	a.ensureStoredEpisodeOffsetWithLocal(got, anime, a.localEpisodeSet(got, anime))
	if got.Filters.EpisodeOffset != 48 {
		t.Fatalf("stored offset = %d, want 48", got.Filters.EpisodeOffset)
	}
	// A short current feed of only 57-60 must not overwrite 48 with a small
	// inferred offset.
	var current []model.RSSItem
	for ep := 57; ep <= 60; ep++ {
		value := float64(ep)
		current = append(current, model.RSSItem{Episode: &value, Kind: "tv"})
	}
	if off, changed := a.ensureEpisodeOffset(got, anime, current); changed || off != 48 {
		t.Fatalf("short-feed offset = %d changed=%v, want 48 false", off, changed)
	}
}
