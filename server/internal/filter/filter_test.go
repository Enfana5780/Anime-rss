package filter

import (
	"testing"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/titleparser"
)

func item(title string) (*model.RSSItem, []string) {
	p := titleparser.Parse(title)
	ep := 0.0
	if p.Episode != nil {
		ep = *p.Episode
	}
	it := &model.RSSItem{
		RawTitle: title, Episode: p.Episode, Version: p.Version, Resolution: p.Resolution,
		Lang: p.Lang, Codec: p.Codec, Kind: p.Kind, IsBatch: p.IsBatch, ParseFailed: !p.Parsed,
		SubgroupKey: p.Subgroup,
	}
	if p.Episode != nil {
		it.Episode = &ep
	}
	return it, p.Subgroups
}

func defaults() model.Filters {
	return model.Filters{ExcludeBatch: true, Resolutions: []string{"1080p"}, Language: "any", SkipHalfEpisode: true}
}

func TestFilterResolutionAndBatch(t *testing.T) {
	it, names := item("[G] Show - 08 [1080p][CHS]")
	if r := Apply(defaults(), Input{Item: it, SubgroupNames: names}); !r.Pass {
		t.Fatalf("expected pass: %s", r.Reason)
	}
	it720, names720 := item("[G] Show - 08 [720p][CHS]")
	if r := Apply(defaults(), Input{Item: it720, SubgroupNames: names720}); r.Pass {
		t.Fatal("720p should be rejected by 1080p whitelist")
	}
	batch, namesB := item("[G] Show [01-12 合集][1080p][CHS]")
	if r := Apply(defaults(), Input{Item: batch, SubgroupNames: namesB}); r.Pass {
		t.Fatal("batch should be rejected by default")
	}
	f := defaults()
	f.AllowBatch = true
	if r := Apply(f, Input{Item: batch, SubgroupNames: namesB}); !r.Pass {
		t.Fatalf("batch should pass when allowed: %s", r.Reason)
	}
}

func TestFilterSubgroupAndLanguage(t *testing.T) {
	it, names := item("[LoliHouse] Show - 08 [1080p][简体]")
	f := defaults()
	if r := Apply(f, Input{Item: it, SubgroupNames: names, AllowedSubgroups: []string{"lolihouse"}}); !r.Pass {
		t.Fatalf("subgroup should match: %s", r.Reason)
	}
	if r := Apply(f, Input{Item: it, SubgroupNames: names, AllowedSubgroups: []string{"sakura"}}); r.Pass {
		t.Fatal("unlisted subgroup should fail")
	}
	f.Language = "traditional"
	if r := Apply(f, Input{Item: it, SubgroupNames: names}); r.Pass {
		t.Fatal("simplified should fail when traditional requested")
	}
	f.Language = "simplified"
	if r := Apply(f, Input{Item: it, SubgroupNames: names}); !r.Pass {
		t.Fatalf("simplified should pass: %s", r.Reason)
	}
	bilingual, bn := item("[G] Show - 08 [1080p][简繁内封]")
	if r := Apply(f, Input{Item: bilingual, SubgroupNames: bn}); !r.Pass {
		t.Fatalf("bilingual should satisfy simplified: %s", r.Reason)
	}
}

func TestFilterRules(t *testing.T) {
	it, names := item("[G] Show - 08 [1080p][CHS]")
	f := defaults()
	f.Exclude = []string{`(?i)1080p.*CHS`}
	if r := Apply(f, Input{Item: it, SubgroupNames: names}); r.Pass {
		t.Fatal("exclude regex should match")
	}
	f = defaults()
	f.Include = []string{`Show`}
	if r := Apply(f, Input{Item: it, SubgroupNames: names}); !r.Pass {
		t.Fatalf("include should match: %s", r.Reason)
	}
	f.Include = []string{`Other`}
	if r := Apply(f, Input{Item: it, SubgroupNames: names}); r.Pass {
		t.Fatal("missing include should fail")
	}
	f = defaults()
	f.GlobalExclude = []string{`(?i)chs`}
	if r := Apply(f, Input{Item: it, SubgroupNames: names}); r.Pass {
		t.Fatal("global exclude should match")
	}
}

func TestFilterHalfAndStart(t *testing.T) {
	it, names := item("[G] Show - 08.5 [1080p][CHS]")
	if r := Apply(defaults(), Input{Item: it, SubgroupNames: names}); r.Pass {
		t.Fatal("half episode should be skipped")
	}
	f := defaults()
	f.SkipHalfEpisode = false
	start := 10.0
	f.StartEpisode = &start
	if r := Apply(f, Input{Item: it, SubgroupNames: names}); r.Pass {
		t.Fatal("episode before start should be skipped")
	}
}

func TestLatestOnly(t *testing.T) {
	it, names := item("[G] Show - 08 [1080p][CHS]")
	it.PublishedAtCST = "2026-11-01T22:00:00+08:00"
	f := defaults()
	f.LatestOnly = true
	if r := Apply(f, Input{Item: it, SubgroupNames: names, LatestEpisode: 10, LatestDate: "2026-11-02T22:00:00+08:00"}); r.Pass {
		t.Fatal("older episode should be skipped")
	}
	if r := Apply(f, Input{Item: it, SubgroupNames: names, LatestEpisode: 8, LatestDate: "2026-11-01T22:00:00+08:00"}); !r.Pass {
		t.Fatalf("latest should pass: %s", r.Reason)
	}
}

func TestPriority(t *testing.T) {
	p := SortByPriority([]string{"LoliHouse"}, map[string]int{"LoliHouse": 0, "桜都字幕组": 1})
	if p != 0 {
		t.Fatalf("priority = %d", p)
	}
}
