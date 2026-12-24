package scheduler

import (
	"testing"
	"time"

	"github.com/Enfana5780/anime-rss/internal/model"
)

func TestSaturdayWindowOpensFriday(t *testing.T) {
	cfg := baseCfg()
	cfg.Weekday = 6
	cfg.T = "00:05"
	for _, now := range []string{"2026-12-04 23:50", "2026-12-04 23:59"} {
		r := Compute(mustTime(t, now), cfg, model.Schedule{})
		if r.WeekKey != "2026-12-05" || r.State != "ARMED" || !r.NextPollAt.Equal(mustTime(t, "2026-12-05 00:05")) {
			t.Errorf("%s: %+v", now, r)
		}
	}
}
func TestMedianAcrossFridayMidnight(t *testing.T) {
	nights := []time.Time{mustTime(t, "2026-11-20 22:15"), mustTime(t, "2026-11-28 00:15"), mustTime(t, "2026-12-05 01:30")}
	if hh, _ := LearnT(nights, ""); hh != "00:15" {
		t.Errorf("night median=%s", hh)
	}
}

func TestEveningAndDawnAreOneNight(t *testing.T) {
	samples := []time.Time{mustTime(t, "2026-11-20 22:15"), mustTime(t, "2026-11-28 00:15"), mustTime(t, "2026-12-05 01:30")}
	for _, test := range []struct {
		lock, want string
		day        int
	}{{"", "22:15", 5}, {"00:15", "00:15", 6}, {"23:50", "23:50", 5}} {
		got, day, ok := LearnWindow(samples, test.lock)
		if !ok || day != test.day || got != test.want {
			t.Errorf("lock=%q got %d %s", test.lock, day, got)
		}
	}
	for i := range samples {
		samples[i] = samples[i].AddDate(0, 0, 1).UTC()
	}
	if _, day, _ := LearnWindow(samples, "00:15"); day != 0 {
		t.Fatal("Saturday to Sunday rollover failed")
	}
}

func TestAfterReleaseChecks(t *testing.T) {
	cfg := baseCfg()
	cfg.AutoReplace = true
	st := model.Schedule{WeekKey: "2026-11-30", FoundThisWeek: true}
	for now, want := range map[string]string{"2026-11-30 22:00": "2026-12-01 22:00", "2026-12-01 22:00": "2026-12-03 22:00", "2026-12-03 22:00": "2026-12-07 21:45"} {
		r := Compute(mustTime(t, now), cfg, st)
		if !r.NextPollAt.Equal(mustTime(t, want)) {
			t.Errorf("%s -> %s want %s", now, r.NextPollAt, want)
		}
	}
	r := Compute(mustTime(t, "2026-12-01 02:00"), cfg, model.Schedule{MissedWeeks: 2})
	if r.State != "HIATUS" || !r.NextPollAt.Equal(mustTime(t, "2026-12-08 02:00")) {
		t.Fatal(r)
	}
}

func TestFridaySaturdayMedianKeepsDate(t *testing.T) {
	samples := []time.Time{mustTime(t, "2026-11-13 22:10"), mustTime(t, "2026-11-20 23:00"), mustTime(t, "2026-11-28 01:30"), mustTime(t, "2026-12-05 01:40")}
	clock, ok := LearnT(samples, "")
	if !ok || clock != "00:15" || LearnWeekday(samples) != 6 {
		t.Fatalf("got day=%d clock=%s", LearnWeekday(samples), clock)
	}
	cfg := baseCfg()
	cfg.T = clock
	cfg.Weekday = LearnWeekday(samples)
	r := Compute(mustTime(t, "2026-12-11 23:59"), cfg, model.Schedule{FoundThisWeek: true, WeekKey: "2026-12-05"})
	if !r.NextPollAt.Equal(mustTime(t, "2026-12-12 00:00")) {
		t.Fatalf("got next=%v", r.NextPollAt)
	}
}
