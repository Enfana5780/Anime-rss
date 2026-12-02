package pathrender

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/titleparser"
	"github.com/Enfana5780/anime-rss/internal/util"
	"github.com/mozillazg/go-pinyin"
)

type Context struct {
	Title      string
	Season     int
	Year       int
	Month      int
	AirDate    time.Time
	Episode    *float64
	IsBatch    bool
	Subgroup   string
	Resolution string
	Codec      string
	TMDBID     string
	TMDBName   string
	BGMID      int64
	JPTitle    string
	Letter     string
}

type Preset struct {
	Name     string `json:"name"`
	Template string `json:"template"`
	Example  string `json:"example,omitempty"`
}

var Presets = []Preset{
	{Name: "默认：番名/季", Template: "${title}/Season ${seasonFormat}", Example: "死神 千年血战篇-祸进谭/Season 01/"},
	{Name: "仅番名", Template: "${title}", Example: "死神 千年血战篇-祸进谭/"},
	{Name: "放送季/番名", Template: "${air_season}/${title}", Example: "2026 夏季/死神 千年血战篇-祸进谭/"},
	{Name: "放送季/番名/季", Template: "${air_season}/${title}/Season ${seasonFormat}", Example: "2026 夏季/死神 千年血战篇-祸进谭/Season 01/"},
	{Name: "季度/番名", Template: "${year} ${quarterName}/${title}", Example: "2026 夏/死神 千年血战篇-祸进谭/"},
	{Name: "番名/每集一个文件夹", Template: "${title}/${episodeFormat}", Example: "死神 千年血战篇-祸进谭/10/"},
	{Name: "番名/字幕组", Template: "${title}/${subgroup}", Example: "死神 千年血战篇-祸进谭/桜都字幕组/"},
}

var varPattern = regexp.MustCompile(`\$\{([a-zA-Z_]+)\}`)

func ContextForAnime(a *model.Anime, p titleparser.Parsed) Context {
	ctx := Context{
		Title:      cleanTitle(a.TitleCN, a.Title),
		Season:     p.Season,
		Subgroup:   p.Subgroup,
		Resolution: p.Resolution,
		Codec:      p.Codec,
		BGMID:      a.BGMSubjectID,
		JPTitle:    a.TitleJP,
	}
	if ctx.Title == "" {
		ctx.Title = a.Title
	}
	if a.AirStart != "" {
		if t, err := util.ParseTime(a.AirStart); err == nil {
			ctx.AirDate = t
		} else if t, err := util.ParseTime(a.AirStart + "-01"); err == nil {
			ctx.AirDate = t
		}
	}
	if !ctx.AirDate.IsZero() {
		ctx.Year, ctx.Month = ctx.AirDate.Year(), int(ctx.AirDate.Month())
	}
	if ctx.Season <= 0 {
		ctx.Season = 1
	}
	if p.Episode != nil {
		ep := *p.Episode
		ctx.Episode = &ep
	}
	ctx.IsBatch = p.IsBatch
	ctx.Letter = initial(ctx.Title)
	return ctx
}

func cleanTitle(cn, fallback string) string {
	t := strings.TrimSpace(cn)
	if t == "" {
		t = strings.TrimSpace(fallback)
	}
	t = strings.TrimSuffix(t, "-")
	return strings.TrimSpace(t)
}

func initial(s string) string {
	for _, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		if unicode.Is(unicode.Han, r) {
			args := pinyin.NewArgs()
			args.Style = pinyin.FirstLetter
			py := pinyin.LazyPinyin(string(r), args)
			if len(py) > 0 && py[0] != "" {
				return strings.ToUpper(py[0][:1])
			}
		}
		return strings.ToUpper(string(r))
	}
	return ""
}

func quarter(m int) (int, string) {
	switch {
	case m >= 1 && m <= 3:
		return 1, "冬"
	case m >= 4 && m <= 6:
		return 4, "春"
	case m >= 7 && m <= 9:
		return 7, "夏"
	default:
		return 10, "秋"
	}
}

func (c Context) value(name string) string {
	switch name {
	case "title":
		return c.Title
	case "season":
		if c.Season <= 0 {
			return "1"
		}
		return strconv.Itoa(c.Season)
	case "seasonFormat":
		s := c.Season
		if s <= 0 {
			s = 1
		}
		return fmt.Sprintf("%02d", s)
	case "year":
		if c.Year == 0 {
			return ""
		}
		return strconv.Itoa(c.Year)
	case "month":
		if c.Month == 0 {
			return ""
		}
		return strconv.Itoa(c.Month)
	case "monthFormat":
		if c.Month == 0 {
			return ""
		}
		return fmt.Sprintf("%02d", c.Month)
	case "quarter":
		q, _ := quarter(c.Month)
		if c.Month == 0 {
			return ""
		}
		return strconv.Itoa(q)
	case "quarterFormat":
		q, _ := quarter(c.Month)
		if c.Month == 0 {
			return ""
		}
		return fmt.Sprintf("%02d", q)
	case "quarterName":
		if c.Month == 0 {
			return ""
		}
		_, n := quarter(c.Month)
		return n
	case "air_season":
		if c.Year == 0 {
			return ""
		}
		_, n := quarter(c.Month)
		return fmt.Sprintf("%d %s季", c.Year, n)
	case "episode":
		if c.IsBatch {
			return "合集"
		}
		if c.Episode == nil {
			return ""
		}
		return strconv.FormatFloat(*c.Episode, 'f', -1, 64)
	case "episodeFormat":
		if c.IsBatch {
			return "合集"
		}
		if c.Episode == nil {
			return ""
		}
		if *c.Episode == float64(int(*c.Episode)) {
			return fmt.Sprintf("%02d", int(*c.Episode))
		}
		return fmt.Sprintf("%04.1f", *c.Episode)
	case "subgroup":
		return c.Subgroup
	case "resolution":
		return c.Resolution
	case "codec":
		return c.Codec
	case "tmdbid":
		return c.TMDBID
	case "themoviedbName":
		return c.TMDBName
	case "bgmId":
		if c.BGMID == 0 {
			return ""
		}
		return strconv.FormatInt(c.BGMID, 10)
	case "jpTitle":
		return c.JPTitle
	case "letter":
		return c.Letter
	}
	return ""
}

// Render expands a template and returns a safe relative path. Every segment is
// cleaned, empty segments are dropped, and ".." is rejected.
func Render(tpl string, ctx Context) (string, error) {
	if strings.TrimSpace(tpl) == "" {
		return "", fmt.Errorf("保存模板不能为空")
	}
	out := varPattern.ReplaceAllStringFunc(tpl, func(m string) string {
		name := m[2 : len(m)-1]
		// Variable values must never act as path separators. In particular a
		// title like 乱马1/2 must stay one directory segment.
		return CleanSegment(ctx.value(name))
	})
	out = strings.ReplaceAll(out, "\\", "/")
	parts := strings.Split(out, "/")
	cleaned := make([]string, 0, len(parts))
	for _, p := range parts {
		p = CleanSegment(p)
		if p == "" {
			continue
		}
		if p == "." || p == ".." {
			return "", fmt.Errorf("路径不允许包含 ..")
		}
		cleaned = append(cleaned, p)
	}
	if len(cleaned) == 0 {
		return "", fmt.Errorf("模板渲染结果为空")
	}
	return strings.Join(cleaned, "/"), nil
}

var invalidChars = strings.NewReplacer(
	"/", "／", "\\", "＼", ":", "：", "*", "＊", "?", "？",
	"\"", "＂", "<", "＜", ">", "＞", "|", "｜",
)

var reservedName = regexp.MustCompile(`(?i)^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])(\..*)?$`)

func CleanSegment(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	s = invalidChars.Replace(s)
	s = strings.Trim(s, " .")
	if s == "" || s == ".." {
		return ""
	}
	if reservedName.MatchString(s) {
		if i := strings.Index(s, "."); i > 0 {
			s = s[:i] + "_" + s[i:]
		} else {
			s += "_"
		}
	}
	runes := []rune(s)
	if len(runes) > 100 {
		runes = runes[:100]
	}
	return strings.Trim(string(runes), " .")
}

// Resolve joins a relative rendered path under root and verifies containment.
func Resolve(root, rel string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", fmt.Errorf("未设置保存根目录，请先在设置中完成授权并选择目录")
	}
	if strings.Contains(rel, "..") {
		return "", fmt.Errorf("路径越界：包含 ..")
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	full := filepath.Join(rootAbs, filepath.FromSlash(rel))
	fullAbs, err := filepath.Abs(full)
	if err != nil {
		return "", err
	}
	r, err := filepath.Rel(rootAbs, fullAbs)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("路径必须位于保存根目录内")
	}
	return fullAbs, nil
}

func Preview(tpl string, ctx Context) (string, error) {
	rel, err := Render(tpl, ctx)
	if err != nil {
		return "", err
	}
	return rel + "/", nil
}
