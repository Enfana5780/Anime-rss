package scheduler

import (
	"testing"
	"time"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	tm, err := time.ParseInLocation("2006-01-02 15:04", s, util.CST)
	if err != nil {
		t.Fatal(err)
	}
	return tm
}

func baseCfg() Config {
	return Config{Weekday: 1, T: "22:00", HighInterval: 15 * time.Minute, DailyCheck: "12:00", HiatusWeeks: 3}
}

func TestArmedSchedule(t *testing.T) {
	now := mustTime(t, "2026-11-30 21:44") // Monday
	st := model.Schedule{State: "DAILY"}
	r := Compute(now, baseCfg(), st)
	if !r.NextPollAt.Equal(mustTime(t, "2026-11-30 21:45")) {
		t.Fatalf("before window next = %s", r.NextPollAt)
	}
	want := []string{
		"2026-11-30 22:00", "2026-11-30 22:15", "2026-11-30 22:30", "2026-11-30 22:45", "2026-11-30 23:00",
	}
	st = model.Schedule{State: r.State, WeekKey: r.WeekKey, FoundThisWeek: r.FoundThisWeek, MissedWeeks: r.MissedWeeks, MissedWeekKey: r.MissedWeekKey}
	now = mustTime(t, "2026-11-30 21:45")
	for i, w := range want {
		r = Compute(now, baseCfg(), st)
		if r.State != "ARMED" && i < len(want)-1 {
			t.Fatalf("at %s state = %s, want ARMED", now.Format("15:04"), r.State)
		}
		if !r.NextPollAt.Equal(mustTime(t, w)) {
			t.Fatalf("at %s next = %s, want %s", now.Format("15:04"), r.NextPollAt, w)
		}
		st.State, st.WeekKey, st.FoundThisWeek, st.MissedWeeks, st.MissedWeekKey = r.State, r.WeekKey, r.FoundThisWeek, r.MissedWeeks, r.MissedWeekKey
		now = r.NextPollAt
	}
	r = Compute(now, baseCfg(), st)
	st.State, st.WeekKey, st.MissedWeeks, st.MissedWeekKey = r.State, r.WeekKey, r.MissedWeeks, r.MissedWeekKey
	if st.State != "MISSED" {
		t.Fatalf("state at D = %s", st.State)
	}
	if st.MissedWeeks != 1 {
		t.Fatalf("missed weeks = %d", st.MissedWeeks)
	}
}

func TestFoundGoesDailyImmediately(t *testing.T) {
	now := mustTime(t, "2026-11-30 22:00")
	st := model.Schedule{State: "ARMED", WeekKey: "2026-11-30", FoundThisWeek: true}
	r := Compute(now, baseCfg(), st)
	if r.State != "DAILY" {
		t.Fatalf("state = %s", r.State)
	}
	if !r.NextPollAt.Equal(mustTime(t, "2026-12-01 12:00")) {
		t.Fatalf("next = %s", r.NextPollAt)
	}
}

func TestMissedSchedule(t *testing.T) {
	now := mustTime(t, "2026-11-30 23:00")
	st := model.Schedule{State: "ARMED", WeekKey: "2026-11-30"}
	r := Compute(now, baseCfg(), st)
	if r.State != "MISSED" || !r.NextPollAt.Equal(mustTime(t, "2026-12-01 00:00")) {
		t.Fatalf("at 23:00 state=%s next=%s", r.State, r.NextPollAt)
	}
	st.State, st.WeekKey, st.MissedWeeks, st.MissedWeekKey = r.State, r.WeekKey, r.MissedWeeks, r.MissedWeekKey
	now = mustTime(t, "2026-12-01 00:00")
	r = Compute(now, baseCfg(), st)
	if !r.NextPollAt.Equal(mustTime(t, "2026-12-01 01:00")) {
		t.Fatalf("at 00:00 next = %s", r.NextPollAt)
	}
	st.State, st.WeekKey, st.MissedWeeks, st.MissedWeekKey = r.State, r.WeekKey, r.MissedWeeks, r.MissedWeekKey
	now = mustTime(t, "2026-12-01 01:00")
	r = Compute(now, baseCfg(), st)
	if !r.NextPollAt.Equal(mustTime(t, "2026-12-01 02:00")) {
		t.Fatalf("at 01:00 next = %s", r.NextPollAt)
	}
	st.State, st.WeekKey, st.MissedWeeks, st.MissedWeekKey = r.State, r.WeekKey, r.MissedWeeks, r.MissedWeekKey
	now = mustTime(t, "2026-12-01 02:00")
	r = Compute(now, baseCfg(), st)
	if r.State != "DAILY" {
		t.Fatalf("state at Q = %s", r.State)
	}
	if !r.NextPollAt.Equal(mustTime(t, "2026-12-01 12:00")) {
		t.Fatalf("next at Q = %s", r.NextPollAt)
	}
}

func TestMidnightWindow(t *testing.T) {
	cfg := Config{Weekday: 1, T: "00:30", HighInterval: 30 * time.Minute, DailyCheck: "12:00", HiatusWeeks: 3}
	now := mustTime(t, "2026-11-30 00:15")
	st := model.Schedule{State: "DAILY"}
	r := Compute(now, cfg, st)
	if r.State != "ARMED" || !r.NextPollAt.Equal(mustTime(t, "2026-11-30 00:45")) {
		t.Fatalf("state=%s next=%s", r.State, r.NextPollAt)
	}
	st.State, st.WeekKey = r.State, r.WeekKey
	now = mustTime(t, "2026-11-30 01:00")
	r = Compute(now, cfg, st)
	if !r.NextPollAt.Equal(mustTime(t, "2026-11-30 01:15")) {
		t.Fatalf("next=%s", r.NextPollAt)
	}
	st.State, st.WeekKey = r.State, r.WeekKey
	now = mustTime(t, "2026-11-30 01:30")
	r = Compute(now, cfg, st)
	if r.State != "MISSED" || !r.NextPollAt.Equal(mustTime(t, "2026-11-30 02:00")) {
		t.Fatalf("state=%s next=%s", r.State, r.NextPollAt)
	}
}

func TestHiatusAfterThreeMissedWeeks(t *testing.T) {
	week := mustTime(t, "2026-11-30 23:00")
	st := model.Schedule{State: "ARMED"}
	for i := 0; i < 3; i++ {
		now := week.AddDate(0, 0, i*7)
		st.WeekKey = util.CSTDate(now.AddDate(0, 0, 0))
		r := Compute(now, baseCfg(), st)
		st.State, st.WeekKey, st.MissedWeeks, st.MissedWeekKey = r.State, r.WeekKey, r.MissedWeeks, r.MissedWeekKey
	}
	if st.State != "HIATUS" {
		t.Fatalf("state = %s, missed = %d", st.State, st.MissedWeeks)
	}
}

func TestNewWeekResetsFound(t *testing.T) {
	now := mustTime(t, "2026-11-30 21:45")
	st := model.Schedule{State: "DAILY", WeekKey: "2026-11-23", FoundThisWeek: true}
	r := Compute(now, baseCfg(), st)
	if r.FoundThisWeek {
		t.Fatal("found flag should reset on a new week")
	}
	if r.State != "ARMED" {
		t.Fatalf("state = %s", r.State)
	}
}

func TestLearnT(t *testing.T) {
	samples := []time.Time{
		mustTime(t, "2026-11-01 22:03"),
		mustTime(t, "2026-11-08 22:01"),
		mustTime(t, "2026-11-15 21:59"),
	}
	got, ok := LearnT(samples, "22:00")
	if !ok || got != "22:01" {
		t.Fatalf("learned = %s, ok = %v", got, ok)
	}
	got, ok = LearnT(samples[:2], "22:00")
	if ok || got != "22:00" {
		t.Fatalf("two samples should not learn: %s %v", got, ok)
	}
}

func TestLearnWeekday(t *testing.T) {
	samples := []time.Time{
		mustTime(t, "2026-11-01 19:08"),
		mustTime(t, "2026-11-08 19:05"),
		mustTime(t, "2026-11-15 19:10"),
	}
	if got := LearnWeekday(samples); got != 0 {
		t.Fatalf("weekday = %d, want 0 (Sunday)", got)
	}
}
