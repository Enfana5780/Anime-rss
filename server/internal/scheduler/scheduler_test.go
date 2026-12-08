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
	st.State, st.WeekKey, st.FoundThisWeek = r.State, r.WeekKey, r.FoundThisWeek

	high := []string{
		"2026-11-30 22:00", "2026-11-30 22:15", "2026-11-30 22:30",
		"2026-11-30 22:45", "2026-11-30 23:00",
	}
	now = mustTime(t, "2026-11-30 21:45")
	for _, want := range high {
		r = Compute(now, baseCfg(), st)
		if r.State != "ARMED" {
			t.Fatalf("at %s state = %s, want ARMED", now.Format("15:04"), r.State)
		}
		if !r.NextPollAt.Equal(mustTime(t, want)) {
			t.Fatalf("at %s next = %s, want %s", now.Format("15:04"), r.NextPollAt, want)
		}
		st.State, st.WeekKey = r.State, r.WeekKey
		now = r.NextPollAt
	}

	// T+60 enters the three hourly medium checks.
	r = Compute(now, baseCfg(), st)
	if r.State != "MEDIUM" || !r.NextPollAt.Equal(mustTime(t, "2026-12-01 00:00")) {
		t.Fatalf("at high end state=%s next=%s", r.State, r.NextPollAt)
	}
	st.State, st.WeekKey = r.State, r.WeekKey
	now = r.NextPollAt
	for _, want := range []string{"2026-12-01 01:00", "2026-12-01 02:00"} {
		r = Compute(now, baseCfg(), st)
		if r.State != "MEDIUM" || !r.NextPollAt.Equal(mustTime(t, want)) {
			t.Fatalf("at %s state=%s next=%s, want %s", now.Format("15:04"), r.State, r.NextPollAt, want)
		}
		st.State, st.WeekKey = r.State, r.WeekKey
		now = r.NextPollAt
	}

	r = Compute(now, baseCfg(), st)
	if r.State != "MISSED" || r.MissedWeeks != 1 {
		t.Fatalf("after medium state=%s missed=%d", r.State, r.MissedWeeks)
	}
	if !r.NextPollAt.Equal(mustTime(t, "2026-12-01 12:00")) {
		t.Fatalf("after medium next = %s", r.NextPollAt)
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
	now := mustTime(t, "2026-12-01 02:00")
	st := model.Schedule{State: "MEDIUM", WeekKey: "2026-11-30"}
	r := Compute(now, baseCfg(), st)
	if r.State != "MISSED" || r.MissedWeeks != 1 {
		t.Fatalf("at medium end state=%s missed=%d", r.State, r.MissedWeeks)
	}
	if !r.NextPollAt.Equal(mustTime(t, "2026-12-01 12:00")) {
		t.Fatalf("at medium end next=%s", r.NextPollAt)
	}
}

func TestMidnightWindow(t *testing.T) {
	cfg := Config{Weekday: 1, T: "00:30", HighInterval: 15 * time.Minute, DailyCheck: "12:00", HiatusWeeks: 3}
	now := mustTime(t, "2026-11-30 00:15")
	st := model.Schedule{State: "DAILY"}
	r := Compute(now, cfg, st)
	if r.State != "ARMED" || !r.NextPollAt.Equal(mustTime(t, "2026-11-30 00:30")) {
		t.Fatalf("state=%s next=%s", r.State, r.NextPollAt)
	}
	st.State, st.WeekKey = r.State, r.WeekKey
	now = mustTime(t, "2026-11-30 01:30")
	r = Compute(now, cfg, st)
	if r.State != "MEDIUM" || !r.NextPollAt.Equal(mustTime(t, "2026-11-30 02:30")) {
		t.Fatalf("at high end state=%s next=%s", r.State, r.NextPollAt)
	}
}

func TestLateNightWindowDoesNotSpillIntoNextDay(t *testing.T) {
	cfg := Config{Weekday: 6, T: "01:25", HighInterval: 15 * time.Minute, DailyCheck: "21:00", HiatusWeeks: 3}
	st := model.Schedule{State: "ARMED", WeekKey: "2026-12-05"}
	now := mustTime(t, "2026-12-05 02:25")
	r := Compute(now, cfg, st)
	if r.State != "MEDIUM" || !r.NextPollAt.Equal(mustTime(t, "2026-12-05 03:25")) {
		t.Fatalf("at high end state=%s next=%s", r.State, r.NextPollAt)
	}
	st.State, st.WeekKey = r.State, r.WeekKey
	now = r.NextPollAt
	for _, want := range []string{"2026-12-05 04:25", "2026-12-05 05:25"} {
		r = Compute(now, cfg, st)
		if r.State != "MEDIUM" || !r.NextPollAt.Equal(mustTime(t, want)) {
			t.Fatalf("at %s state=%s next=%s, want %s", now.Format("15:04"), r.State, r.NextPollAt, want)
		}
		st.State, st.WeekKey = r.State, r.WeekKey
		now = r.NextPollAt
	}
	r = Compute(now, cfg, st)
	if r.State != "MISSED" {
		t.Fatalf("after medium state=%s", r.State)
	}
	if !r.NextPollAt.Equal(mustTime(t, "2026-12-05 21:00")) {
		t.Fatalf("after medium next=%s, want 21:00 daily", r.NextPollAt)
	}
}

func TestHiatusAfterThreeMissedWeeks(t *testing.T) {
	week := mustTime(t, "2026-12-01 02:00") // Tuesday, after Monday 22:00 window
	st := model.Schedule{State: "MEDIUM"}
	for i := 0; i < 3; i++ {
		now := week.AddDate(0, 0, i*7)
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

func TestLearnWindowStartUsesEarliestNightSample(t *testing.T) {
	samples := []time.Time{
		mustTime(t, "2026-11-28 01:25"),
		mustTime(t, "2026-12-04 23:25"),
		mustTime(t, "2026-12-05 01:17"),
		mustTime(t, "2026-12-05 01:40"),
	}
	got, ok := LearnWindowStart(samples, "22:00")
	if !ok || got != "23:25" {
		t.Fatalf("window start = %q, ok = %v", got, ok)
	}
	if got, ok := LearnWindowStart(samples[:2], "22:00"); ok || got != "22:00" {
		t.Fatalf("two samples should not learn: %q %v", got, ok)
	}
}

func TestLearnWindowStartAfterMidnightOnly(t *testing.T) {
	samples := []time.Time{
		time.Date(2026, 11, 15, 0, 30, 0, 0, util.CST),
		time.Date(2026, 11, 22, 0, 31, 0, 0, util.CST),
		time.Date(2026, 11, 29, 1, 25, 0, 0, util.CST),
	}
	got, ok := LearnWindowStart(samples, "")
	if !ok {
		t.Fatal("expected a learned window start")
	}
	if got != "00:30" {
		t.Fatalf("T = %q, want 00:30", got)
	}
}

func TestFoundWeekArmsEarlyNextWindow(t *testing.T) {
	cfg := Config{Weekday: 0, T: "00:30", HighInterval: 15 * time.Minute, DailyCheck: "21:00", HiatusWeeks: 3}
	now := mustTime(t, "2026-12-05 21:00") // Saturday
	st := model.Schedule{State: "DAILY", WeekKey: "2026-11-29", FoundThisWeek: true}
	r := Compute(now, cfg, st)
	if r.State != "DAILY" {
		t.Fatalf("state = %s, want DAILY", r.State)
	}
	want := mustTime(t, "2026-12-06 00:15")
	if !r.NextPollAt.Equal(want) {
		t.Fatalf("next = %s, want %s", r.NextPollAt, want)
	}

	// At the window open the schedule must enter the high-frequency grid.
	r = Compute(want, cfg, st)
	if r.State != "ARMED" || !r.NextPollAt.Equal(mustTime(t, "2026-12-06 00:30")) {
		t.Fatalf("at window open state=%s next=%s", r.State, r.NextPollAt)
	}
}
