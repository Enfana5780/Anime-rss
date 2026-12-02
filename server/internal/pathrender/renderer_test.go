package pathrender

import (
	"strings"
	"testing"
	"time"

	"github.com/Enfana5780/anime-rss/internal/util"
)

func testCtx() Context {
	ep := 10.0
	return Context{
		Title:      "死神 千年血战篇-祸进谭",
		Season:     1,
		Year:       2026,
		Month:      7,
		AirDate:    time.Date(2026, 7, 25, 0, 0, 0, 0, util.CST),
		Episode:    &ep,
		Subgroup:   "桜都字幕组",
		Resolution: "1080p",
		BGMID:      530725,
		JPTitle:    "BLEACH 千年血戦篇-禍進譚-",
	}
}

func TestPresetRender(t *testing.T) {
	cases := map[string]string{
		"${title}/Season ${seasonFormat}":               "死神 千年血战篇-祸进谭/Season 01",
		"${title}":                                      "死神 千年血战篇-祸进谭",
		"${air_season}/${title}":                        "2026 夏季/死神 千年血战篇-祸进谭",
		"${air_season}/${title}/Season ${seasonFormat}": "2026 夏季/死神 千年血战篇-祸进谭/Season 01",
		"${year} ${quarterName}/${title}":               "2026 夏/死神 千年血战篇-祸进谭",
		"${title}/${episodeFormat}":                     "死神 千年血战篇-祸进谭/10",
		"${title}/${subgroup}":                          "死神 千年血战篇-祸进谭/桜都字幕组",
	}
	for tpl, want := range cases {
		got, err := Render(tpl, testCtx())
		if err != nil {
			t.Fatalf("%s: %v", tpl, err)
		}
		if got != want {
			t.Errorf("%s: got %q want %q", tpl, got, want)
		}
	}
}

func TestCleanSegments(t *testing.T) {
	ctx := testCtx()
	ctx.Title = `A/B:C*D?E"F<G>H|I`
	got, err := Render("${title}", ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(got, `:*?"<>|`) {
		t.Fatalf("unsafe path: %q", got)
	}
	if CleanSegment("..") != "" {
		t.Fatal(".. must be removed")
	}
}

func TestResolveContainment(t *testing.T) {
	root := t.TempDir()
	full, err := Resolve(root, "Show/Season 01")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(full, root) {
		t.Fatalf("outside root: %s", full)
	}
	if _, err := Resolve(root, "../escape"); err == nil {
		t.Fatal("expected traversal rejection")
	}
	if _, err := Resolve("", "Show"); err == nil {
		t.Fatal("expected missing root error")
	}
}

func TestEmptyVariable(t *testing.T) {
	got, err := Render("${title}/${unknown}", testCtx())
	if err != nil {
		t.Fatal(err)
	}
	if got != "死神 千年血战篇-祸进谭" {
		t.Fatalf("got %q", got)
	}
}

func TestBatchEpisode(t *testing.T) {
	ctx := testCtx()
	ctx.IsBatch = true
	got, err := Render("${title}/${episode}", ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(got, "/合集") {
		t.Fatalf("got %q", got)
	}
}

func TestSlashInTitleStaysOneSegment(t *testing.T) {
	ctx := testCtx()
	ctx.Title = "乱马1/2"
	got, err := Render("${title}/Season ${seasonFormat}", ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got != "乱马1／2/Season 01" {
		t.Fatalf("got %q", got)
	}
}

func TestReservedNames(t *testing.T) {
	if got := CleanSegment("CON"); got != "CON_" {
		t.Fatalf("got %q", got)
	}
	if got := CleanSegment("COM1.txt"); got != "COM1_.txt" {
		t.Fatalf("got %q", got)
	}
}
