package filter

import (
	"regexp"
	"strings"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/titleparser"
)

type Input struct {
	Item             *model.RSSItem
	SubgroupNames    []string
	AllowedSubgroups []string // normalized; empty means no restriction
	MaxEpisode       float64
	LatestEpisode    float64
	LatestDate       string
}

type Result struct {
	Pass   bool
	Reason string
}

func Apply(f model.Filters, in Input) Result {
	it := in.Item
	if it == nil {
		return Result{false, "条目为空"}
	}
	if it.ParseFailed || (it.Episode == nil && !it.IsBatch && it.Kind == "tv") {
		return Result{false, "未识别"}
	}
	if it.IsBatch && !f.AllowBatch {
		return Result{false, "合集已排除"}
	}
	if len(in.AllowedSubgroups) > 0 {
		ok := false
		for _, name := range in.SubgroupNames {
			n := titleparser.NormalizeName(name)
			for _, allowed := range in.AllowedSubgroups {
				a := titleparser.NormalizeName(allowed)
				if n == a || strings.Contains(n, a) || strings.Contains(a, n) {
					ok = true
					break
				}
			}
			if ok {
				break
			}
		}
		if !ok {
			return Result{false, "字幕组不在订阅列表"}
		}
	}
	if len(f.Resolutions) == 0 {
		f.Resolutions = []string{"1080p"}
	}
	if it.Resolution == "" {
		return Result{false, "分辨率未识别"}
	}
	resOK := false
	for _, r := range f.Resolutions {
		if strings.EqualFold(strings.TrimSpace(r), it.Resolution) {
			resOK = true
			break
		}
	}
	if !resOK {
		return Result{false, "分辨率不在白名单"}
	}
	if f.Language != "" && f.Language != "any" {
		switch f.Language {
		case "simplified":
			if it.Lang != "simplified" && it.Lang != "bilingual" {
				return Result{false, "字幕语言不符"}
			}
		case "traditional":
			if it.Lang != "traditional" && it.Lang != "bilingual" {
				return Result{false, "字幕语言不符"}
			}
		case "bilingual":
			if it.Lang != "bilingual" {
				return Result{false, "字幕语言不符"}
			}
		case "cantonese":
			if it.Lang != "cantonese" {
				return Result{false, "字幕语言不符"}
			}
		default:
			return Result{false, "未知字幕语言设置"}
		}
	}
	for _, pattern := range f.Include {
		if pattern == "" {
			continue
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return Result{false, "包含规则无效"}
		}
		if !re.MatchString(it.RawTitle) {
			return Result{false, "未匹配包含规则"}
		}
	}
	for _, pattern := range f.Exclude {
		if pattern == "" {
			continue
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return Result{false, "排除规则无效"}
		}
		if re.MatchString(it.RawTitle) {
			return Result{false, "命中排除规则"}
		}
	}
	for _, rule := range f.SubgroupRules {
		idx := strings.Index(rule, ":")
		if idx <= 0 {
			continue
		}
		name, pattern := strings.TrimSpace(rule[:idx]), strings.TrimSpace(rule[idx+1:])
		if name == "" || pattern == "" {
			continue
		}
		matched := false
		for _, sg := range in.SubgroupNames {
			if strings.Contains(titleparser.NormalizeName(sg), titleparser.NormalizeName(name)) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return Result{false, "字幕组限定规则无效"}
		}
		if re.MatchString(it.RawTitle) {
			return Result{false, "命中字幕组限定规则"}
		}
	}
	for _, pattern := range f.GlobalExclude {
		if pattern == "" {
			continue
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return Result{false, "全局排除规则无效"}
		}
		if re.MatchString(it.RawTitle) {
			return Result{false, "命中全局排除规则"}
		}
	}
	if f.SkipHalfEpisode && it.Episode != nil && *it.Episode != float64(int(*it.Episode)) {
		return Result{false, "跳过 .5 集"}
	}
	if f.StartEpisode != nil && it.Episode != nil && *it.Episode < *f.StartEpisode {
		return Result{false, "早于起始集数"}
	}
	if f.LatestOnly && it.Episode != nil && in.LatestEpisode > 0 {
		if *it.Episode < in.LatestEpisode && it.PublishedAtCST != in.LatestDate {
			return Result{false, "不是最新集"}
		}
	}
	return Result{true, ""}
}

// SortByPriority returns a stable priority for a parsed subgroup. Lower is
// better. Unknown groups get a large priority.
func SortByPriority(names []string, priorities map[string]int) int {
	best := 1 << 30
	for _, name := range names {
		n := titleparser.NormalizeName(name)
		for k, p := range priorities {
			k = titleparser.NormalizeName(k)
			if n == k || strings.Contains(n, k) || strings.Contains(k, n) {
				if p < best {
					best = p
				}
			}
		}
	}
	return best
}
