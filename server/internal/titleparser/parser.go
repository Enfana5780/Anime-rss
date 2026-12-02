package titleparser

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

type Parsed struct {
	Subgroup   string
	Subgroups  []string
	Episode    *float64
	EpisodeAbs *float64
	Version    int
	Season     int
	Resolution string
	Lang       string
	Codec      string
	Kind       string
	IsBatch    bool
	BatchStart *float64
	BatchEnd   *float64
	Parsed     bool
}

var (
	leadingBracket = regexp.MustCompile(`^\s*[\[【]([^\]】]{1,100})[\]】]`)
	seasonEpisode  = regexp.MustCompile(`(?i)\bS(\d{1,2})E(\d{1,4})(?:v(\d+))?\b`)
	epAbsBracket   = regexp.MustCompile(`\[\s*(\d{1,4}(?:\.5)?)\s*[\(（](\d{1,4})[\)）]\s*\]`)
	epChinese      = regexp.MustCompile(`第\s*(\d{1,4}(?:\.5)?)\s*[集话話]`)
	epBracket      = regexp.MustCompile(`\[\s*(\d{1,4}(?:\.5)?)(?:v(\d+))?\s*\]`)
	epDash         = regexp.MustCompile(`(?:\s[-–—]\s|\s)\s*(\d{1,4}(?:\.5)?)(?:v(\d+))?(?:\s|\[|\(|$)`)
	epParen        = regexp.MustCompile(`[\(（](\d{1,3})(?:v(\d+))?[\)）]`)
	rangeBracket   = regexp.MustCompile(`(?:\[\s*|【\s*)(\d{1,4})\s*[-~至]\s*(\d{1,4})\s*(?:合集|全集)?`)
	rangeChinese   = regexp.MustCompile(`第\s*(\d{1,4})\s*[-~至]\s*(\d{1,4})\s*[集话話]`)
	seasonRange    = regexp.MustCompile(`(?i)\bS(\d{1,2})\s*[-~]\s*S(\d{1,2})\b`)
	seasonChinese  = regexp.MustCompile(`第\s*([一二三四五六七八九十\d]{1,3})\s*季`)
	seasonN        = regexp.MustCompile(`(?i)\bSeason\s*(\d{1,2})\b`)
	seasonOrdinal  = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th)\s+Season\b`)
	seasonShort    = regexp.MustCompile(`(?i)\bS(\d{1,2})\b`)
	versionAny     = regexp.MustCompile(`(?i)(?:^|[\s\[\]\(\)])(?:v|ver\.?)\s*(\d{1,2})(?:$|[\s\[\]\(\)])`)
	res2160        = regexp.MustCompile(`(?i)(2160p|4k|3840\s*[x×]\s*2160)`)
	res1080        = regexp.MustCompile(`(?i)(1080p|1920\s*[x×]\s*1080)`)
	res720         = regexp.MustCompile(`(?i)(720p|1280\s*[x×]\s*720)`)
	res480         = regexp.MustCompile(`(?i)(480p|854\s*[x×]\s*480)`)
	digitsOnly     = regexp.MustCompile(`^[\d\s.]+$`)
	metaOnly       = regexp.MustCompile(`(?i)^(1080p?|720p?|2160p?|4k|webrip|web-dl|bdrip|hevc|avc|h\.?26[45]|x26[45]|aac|flac|mp4|mkv|简繁?|繁简?|chs|cht|gb|big5|合集|movie|ova|sp)$`)
)

var cnNum = map[string]int{"一": 1, "二": 2, "三": 3, "四": 4, "五": 5, "六": 6, "七": 7, "八": 8, "九": 9, "十": 10}

func Parse(raw string) Parsed {
	p := Parsed{Season: 1, Kind: "tv"}
	title := strings.TrimSpace(html.UnescapeString(raw))
	if title == "" {
		return p
	}
	// Subgroup: leading [..] or 【..】.
	if m := leadingBracket.FindStringSubmatch(title); m != nil {
		name := strings.TrimSpace(m[1])
		if name != "" && !metaOnly.MatchString(name) && !digitsOnly.MatchString(name) {
			p.Subgroup = name
			for _, part := range strings.FieldsFunc(name, func(r rune) bool { return r == '&' || r == '＆' }) {
				part = strings.TrimSpace(part)
				if part != "" {
					p.Subgroups = append(p.Subgroups, part)
				}
			}
			if len(p.Subgroups) == 0 {
				p.Subgroups = []string{name}
			}
		}
	}

	// Batch ranges must be checked before normal episode patterns.
	if m := seasonRange.FindStringSubmatch(title); m != nil {
		p.IsBatch = true
		p.Season = atoi(m[2])
	} else if m := rangeBracket.FindStringSubmatch(title); m != nil {
		start, end := parseFloat(m[1]), parseFloat(m[2])
		if end >= start && end > 0 {
			p.IsBatch = true
			p.BatchStart, p.BatchEnd = &start, &end
		}
	} else if m := rangeChinese.FindStringSubmatch(title); m != nil {
		start, end := parseFloat(m[1]), parseFloat(m[2])
		if end >= start && end > 0 {
			p.IsBatch = true
			p.BatchStart, p.BatchEnd = &start, &end
		}
	}
	if strings.Contains(title, "合集") || strings.Contains(title, "全集") || strings.Contains(title, "整理搬运") || strings.Contains(title, "BDRip 全集") {
		p.IsBatch = true
	}

	version := func(v string) {
		if v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				p.Version = n
			}
		}
	}
	if m := seasonEpisode.FindStringSubmatch(title); m != nil {
		p.Season = atoi(m[1])
		ep := parseFloat(m[2])
		p.Episode = &ep
		version(m[3])
	} else if m := epAbsBracket.FindStringSubmatch(title); m != nil {
		ep := parseFloat(m[1])
		abs := parseFloat(m[2])
		p.Episode, p.EpisodeAbs = &ep, &abs
	} else if m := epChinese.FindStringSubmatch(title); m != nil {
		ep := parseFloat(m[1])
		p.Episode = &ep
	} else if m := epBracket.FindStringSubmatch(title); m != nil {
		if ep, ok := validEpisode(m[1], title, m[0]); ok {
			p.Episode = &ep
			version(m[2])
		}
	}
	if p.Episode == nil {
		if m := epDash.FindStringSubmatch(title); m != nil {
			if ep, ok := validEpisode(m[1], title, m[0]); ok {
				p.Episode = &ep
				version(m[2])
			}
		}
	}
	if p.Episode == nil {
		for _, m := range epParen.FindAllStringSubmatch(title, -1) {
			if ep, ok := validEpisode(m[1], title, m[0]); ok {
				p.Episode = &ep
				version(m[2])
				break
			}
		}
	}
	if p.Version == 0 {
		if m := versionAny.FindStringSubmatch(title); m != nil {
			version(m[1])
		}
	}

	// Season from the title when no SxxExx carried it.
	if p.Season == 1 {
		if m := seasonChinese.FindStringSubmatch(title); m != nil {
			p.Season = parseCN(m[1])
		} else if m := seasonN.FindStringSubmatch(title); m != nil {
			p.Season = atoi(m[1])
		} else if m := seasonOrdinal.FindStringSubmatch(title); m != nil {
			p.Season = atoi(m[1])
		} else if m := seasonShort.FindStringSubmatch(title); m != nil {
			p.Season = atoi(m[1])
		}
	}
	if p.Season <= 0 {
		p.Season = 1
	}

	if res2160.MatchString(title) {
		p.Resolution = "2160p"
	} else if res1080.MatchString(title) {
		p.Resolution = "1080p"
	} else if res720.MatchString(title) {
		p.Resolution = "720p"
	} else if res480.MatchString(title) {
		p.Resolution = "480p"
	}

	lower := strings.ToLower(title)
	switch {
	case strings.Contains(title, "简繁"), strings.Contains(title, "繁简"), strings.Contains(title, "简日繁"), strings.Contains(title, "简繁日"):
		p.Lang = "bilingual"
	case strings.Contains(title, "粤语"), strings.Contains(title, "粵語"), strings.Contains(lower, "cantonese"):
		p.Lang = "cantonese"
	case strings.Contains(title, "繁体"), strings.Contains(title, "繁中"), strings.Contains(title, "繁日"),
		strings.Contains(lower, "big5"), regexp.MustCompile(`(?i)(^|[^a-z])cht([^a-z]|$)`).MatchString(title),
		strings.Contains(lower, "[tc]"):
		p.Lang = "traditional"
	case strings.Contains(title, "简体"), strings.Contains(title, "简中"), strings.Contains(title, "简日"),
		regexp.MustCompile(`(?i)(^|[^a-z])chs([^a-z]|$)`).MatchString(title),
		strings.Contains(lower, "[gb]"), strings.Contains(lower, "[sc]"):
		p.Lang = "simplified"
	}

	switch {
	case strings.Contains(lower, "hevc"), strings.Contains(lower, "h265"), strings.Contains(lower, "h.265"), strings.Contains(lower, "x265"):
		p.Codec = "HEVC"
	case strings.Contains(lower, "avc"), strings.Contains(lower, "h264"), strings.Contains(lower, "h.264"), strings.Contains(lower, "x264"):
		p.Codec = "AVC"
	case strings.Contains(lower, "av1"):
		p.Codec = "AV1"
	}

	switch {
	case strings.Contains(title, "剧场版"), strings.Contains(title, "劇場版"), regexp.MustCompile(`(?i)\bmovie\b`).MatchString(title):
		p.Kind = "movie"
	case regexp.MustCompile(`(?i)\b(OVA|OAD|OAV)\b`).MatchString(title):
		p.Kind = "ova"
	case regexp.MustCompile(`(?i)\b(SP|Special|NCOP|NCED|PV)\b`).MatchString(title), strings.Contains(title, "特别篇"), strings.Contains(title, "特別篇"), strings.Contains(title, "番外"):
		p.Kind = "sp"
	default:
		p.Kind = "tv"
	}

	if p.Episode == nil && !p.IsBatch && (p.Kind == "tv") {
		p.Parsed = false
	} else {
		p.Parsed = true
	}
	return p
}

func validEpisode(raw, title, matchText string) (float64, bool) {
	if raw == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	if n >= 1900 && n <= 2099 {
		return 0, false
	}
	// Reject resolution-like numbers when directly followed by p/i.
	idx := strings.Index(title, matchText)
	if idx >= 0 {
		after := strings.TrimLeft(title[idx+len(matchText):], " ]）)")
		if strings.HasPrefix(strings.ToLower(after), "p") || strings.HasPrefix(strings.ToLower(after), "i") {
			return 0, false
		}
	}
	if n > 9999 {
		return 0, false
	}
	return n, true
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func parseCN(s string) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	if v, ok := cnNum[s]; ok {
		return v
	}
	// 十一, 十二, 二十 etc.
	if strings.HasPrefix(s, "十") && len(s) == 2 {
		if v, ok := cnNum[string(s[1])]; ok {
			return 10 + v
		}
	}
	if strings.HasSuffix(s, "十") && len(s) == 2 {
		if v, ok := cnNum[string(s[0])]; ok {
			return v * 10
		}
	}
	if len(s) == 3 && strings.Contains(s, "十") {
		a, b := cnNum[string(s[0])], cnNum[string(s[2])]
		if a > 0 && b > 0 {
			return a*10 + b
		}
	}
	return 1
}

// NormalizeName is used for cross-source subgroup matching.
func NormalizeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer(
		" ", "", "\t", "", "　", "", "字幕组", "", "字幕組", "",
		"&amp;", "", "&", "", "＆", "", "(", "", ")", "", "（", "", "）", "",
	)
	return replacer.Replace(s)
}
