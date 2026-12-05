package sources

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/Enfana5780/anime-rss/internal/model"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../../fixtures/" + name)
	if err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	return b
}

func TestParseMikanWeekFixture(t *testing.T) {
	body := readFixture(t, "mikan/week-2026-autumn.html")
	items, err := ParseMikanWeek(body, "https://mikanani.kas.pub")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) < 50 {
		t.Fatalf("only %d items", len(items))
	}
	byDay := map[int]int{}
	for _, it := range items {
		byDay[it.Weekday]++
	}
	for d := 0; d <= 8; d++ {
		if byDay[d] == 0 {
			t.Errorf("weekday %d has no items", d)
		}
	}
	found := false
	for _, it := range items {
		if it.MikanID == 4032 {
			found = true
			if it.Title == "" || it.CoverURL == "" {
				t.Errorf("card fields missing: %+v", it)
			}
		}
	}
	if !found {
		t.Error("mikan 4032 not found in week table")
	}
}

func TestParseMikanAnimePageFixture(t *testing.T) {
	body := readFixture(t, "mikan/anime-4032.html")
	page, err := ParseMikanAnimePage(body, "https://mikanani.kas.pub")
	if err != nil {
		t.Fatal(err)
	}
	if page.Title == "" {
		t.Fatal("title empty")
	}
	if page.BGMSubjectID != 530725 {
		t.Errorf("bgm id = %d", page.BGMSubjectID)
	}
	if len(page.Subgroups) < 5 {
		t.Fatalf("subgroups = %d", len(page.Subgroups))
	}
	found := false
	for _, sg := range page.Subgroups {
		if sg.SubgroupID == "370" && sg.Name == "LoliHouse" {
			found = true
		}
	}
	if !found {
		t.Errorf("LoliHouse/370 not parsed: %+v", page.Subgroups)
	}
}

func TestParseMikanRSSFixture(t *testing.T) {
	body := readFixture(t, "mikan/rss-4032-370.xml")
	items, err := parseRSS(body, "mikan", "https://mikanani.kas.pub")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("no items")
	}
	first := items[0]
	if first.InfoHash == "" {
		t.Error("infohash missing")
	}
	if first.TorrentURL == "" {
		t.Error("torrent url missing")
	}
	if first.PublishedAtCST == "" {
		t.Error("published time missing")
	}
	if first.Resolution != "1080p" || first.Lang != "bilingual" {
		t.Errorf("parsed fields: %+v", first)
	}
}

func TestParseMoeJSON(t *testing.T) {
	var resp moeTorrentsResponse
	body := readFixture(t, "bangumi-moe/api-torrent-search-tag.json")
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Torrents) == 0 {
		t.Fatal("no torrents")
	}
	b := &BangumiMoe{BaseURL: "https://bangumi.moe"}
	it := b.toItem(resp.Torrents[0])
	if it.RawTitle == "" || it.TorrentURL == "" || it.PublishedAtCST == "" {
		t.Errorf("mapped item: %+v", it)
	}
}

func TestParseRSSNyaa(t *testing.T) {
	body := readFixture(t, "nyaa/search-bleach.xml")
	items, err := parseRSS(body, "nyaa", "https://nyaa.si")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("no items")
	}
	if items[0].InfoHash == "" {
		t.Errorf("nyaa infohash missing: %+v", items[0])
	}
}

func TestParseRSSDmhy(t *testing.T) {
	body := readFixture(t, "dmhy/search-bleach.xml")
	items, err := parseRSS(body, "dmhy", "https://share.dmhy.org")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("no items")
	}
	if items[0].TorrentURL == "" {
		t.Errorf("dmhy torrent missing: %+v", items[0])
	}
}

var _ = model.RSSItem{}

func TestParseMikanAnimePageItems(t *testing.T) {
	body := readFixture(t, "mikan/anime-4032.html")
	page, err := ParseMikanAnimePage(body, "https://mikanani.kas.pub")
	if err != nil {
		t.Fatal(err)
	}
	if !page.ItemsLoaded {
		t.Fatal("items not loaded")
	}
	found := false
	for _, sg := range page.Subgroups {
		if sg.Name == "Kirara Fantasia" {
			found = true
			if len(sg.Items) == 0 {
				t.Fatal("Kirara items empty")
			}
			if sg.Items[0].SubgroupKey != sg.Key {
				t.Fatalf("key %s", sg.Items[0].SubgroupKey)
			}
			if sg.Items[0].TorrentURL == "" {
				t.Fatal("torrent url empty")
			}
		}
	}
	if !found {
		t.Fatal("Kirara subgroup not found")
	}
}

func TestTransientMikanError(t *testing.T) {
	for _, msg := range []string{
		"请求失败: Get \"https://mikanani.kas.pub/...\": context deadline exceeded",
		"请求失败: Get \"https://mikanani.kas.pub/...\": EOF",
		"read tcp: connection reset by peer",
	} {
		if !isTransientMikanError(errors.New(msg)) {
			t.Fatalf("expected transient: %s", msg)
		}
	}
	if isTransientMikanError(errors.New("401 Unauthorized")) {
		t.Fatal("401 should not be transient")
	}
}

func TestParseMikanPageDate(t *testing.T) {
	cases := map[string]string{
		"12/4/2026 11:30 PM": "2026-12-04T23:30:00+08:00",
		"2026/12/04 23:30":   "2026-12-04T23:30:00+08:00",
		"2026/12/4 23:30":    "2026-12-04T23:30:00+08:00",
		"2026-12-04 23:30":   "2026-12-04T23:30:00+08:00",
		"2026-12-4 23:30":    "2026-12-04T23:30:00+08:00",
	}
	for input, want := range cases {
		if got := parseMikanPageDate(input); got != want {
			t.Fatalf("parseMikanPageDate(%q) = %q, want %q", input, got, want)
		}
	}
}
