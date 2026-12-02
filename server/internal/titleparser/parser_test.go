package titleparser

import "testing"

func TestParseDocumentSamples(t *testing.T) {
	cases := []struct {
		title    string
		episode  float64
		abs      float64
		version  int
		season   int
		res      string
		lang     string
		codec    string
		batch    bool
		kind     string
		subgroup string
	}{
		{"[LoliHouse] 魔法骑士雷阿斯 / Magic Knight Rayearth (2026) - 08v2 [WebRip 1080p HEVC-10bit AAC][简繁内封字幕]", 8, 0, 2, 1, "1080p", "bilingual", "HEVC", false, "tv", "LoliHouse"},
		{"【豌豆字幕组】[药屋少女的呢喃（药师少女的独语）/ Kusuriya no Hitorigoto S3][09(57)][简体][1080P][MP4]", 9, 57, 0, 3, "1080p", "simplified", "", false, "tv", "豌豆字幕组"},
		{"[豌豆字幕组&风之圣殿字幕组&LoliHouse] 死神 千年血战篇 / BLEACH Sennen Kessen-hen [27-50 合集][WebRip 1080p HEVC-10bit AAC][简繁外挂字幕][Fin]", 0, 0, 0, 1, "1080p", "bilingual", "HEVC", true, "tv", "豌豆字幕组&风之圣殿字幕组&LoliHouse"},
		{"[黒ネズミたち] 拉拉熊 / Rilakkuma - 34 (CR 1920x1080 AVC AAC MKV)", 34, 0, 0, 1, "1080p", "", "AVC", false, "tv", "黒ネズミたち"},
		{"大神偷卡门.Carmen Sandiego (2019) S01-S04 (1080p NF WEB-DL x265 HEVC 10bit EAC3 5.1)", 0, 0, 0, 4, "1080p", "", "HEVC", true, "tv", ""},
		{"[ANi] Rilakkuma / 拉拉熊 - 34 [1080P][Baha][WEB-DL][AAC AVC][CHT][MP4]", 34, 0, 0, 1, "1080p", "traditional", "AVC", false, "tv", "ANi"},
	}
	for _, tc := range cases {
		p := Parse(tc.title)
		if p.Episode == nil || *p.Episode != tc.episode {
			if tc.episode != 0 || p.Episode != nil {
				t.Errorf("%s: episode = %v, want %v", tc.title, p.Episode, tc.episode)
			}
		}
		if tc.abs != 0 && (p.EpisodeAbs == nil || *p.EpisodeAbs != tc.abs) {
			t.Errorf("%s: abs = %v, want %v", tc.title, p.EpisodeAbs, tc.abs)
		}
		if p.Version != tc.version {
			t.Errorf("%s: version = %d, want %d", tc.title, p.Version, tc.version)
		}
		if p.Season != tc.season {
			t.Errorf("%s: season = %d, want %d", tc.title, p.Season, tc.season)
		}
		if p.Resolution != tc.res {
			t.Errorf("%s: resolution = %q, want %q", tc.title, p.Resolution, tc.res)
		}
		if p.Lang != tc.lang {
			t.Errorf("%s: lang = %q, want %q", tc.title, p.Lang, tc.lang)
		}
		if p.Codec != tc.codec {
			t.Errorf("%s: codec = %q, want %q", tc.title, p.Codec, tc.codec)
		}
		if p.IsBatch != tc.batch {
			t.Errorf("%s: batch = %v, want %v", tc.title, p.IsBatch, tc.batch)
		}
		if p.Kind != tc.kind {
			t.Errorf("%s: kind = %q, want %q", tc.title, p.Kind, tc.kind)
		}
		if p.Subgroup != tc.subgroup {
			t.Errorf("%s: subgroup = %q, want %q", tc.title, p.Subgroup, tc.subgroup)
		}
	}
}

func TestParseBatchRange(t *testing.T) {
	p := Parse("[Group] Show [41-50][1080p][CHS]")
	if !p.IsBatch || p.BatchStart == nil || *p.BatchStart != 41 || p.BatchEnd == nil || *p.BatchEnd != 50 {
		t.Fatalf("unexpected batch: %+v", p)
	}
}

func TestParseMovieAndSP(t *testing.T) {
	if p := Parse("[G] 某剧场版 Movie [1080p]"); p.Kind != "movie" {
		t.Errorf("kind = %s", p.Kind)
	}
	if p := Parse("[G] Show OVA [1080p]"); p.Kind != "ova" {
		t.Errorf("kind = %s", p.Kind)
	}
	if p := Parse("[G] Show 特别篇 [1080p]"); p.Kind != "sp" {
		t.Errorf("kind = %s", p.Kind)
	}
}

func TestNormalizeName(t *testing.T) {
	if NormalizeName("LoliHouse") != "lolihouse" {
		t.Fatal("lolihouse normalization failed")
	}
	if NormalizeName("桜都字幕组") != "桜都" {
		t.Fatal("subgroup suffix normalization failed")
	}
}
