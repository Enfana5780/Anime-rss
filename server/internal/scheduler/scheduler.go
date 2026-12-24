package scheduler

import (
	"sort"
	"time"

	"github.com/Enfana5780/anime-rss/internal/model"
	"github.com/Enfana5780/anime-rss/internal/util"
)

type Config struct {
	Weekday      int // 0=Sunday ... 6=Saturday, -1 = no weekly window
	T            string
	HighInterval time.Duration
	DailyCheck   string
	HiatusWeeks  int
	AutoReplace  bool
}

type Result struct {
	State         string
	NextPollAt    time.Time
	WeekKey       string
	FoundThisWeek bool
	MissedWeeks   int
	MissedWeekKey string
	WindowStart   time.Time
	WindowMissed  time.Time
	WindowEnd     time.Time
}

func Compute(now time.Time, cfg Config, st model.Schedule) Result {
	now = now.In(util.CST)
	if cfg.Weekday < 0 {
		return fixedResult(now, cfg, st)
	}
	if cfg.HighInterval <= 0 {
		cfg.HighInterval = 15 * time.Minute
	}
	if cfg.HiatusWeeks <= 0 {
		cfg.HiatusWeeks = 3
	}
	tHour, tMin := util.ParseHHMM(cfg.T, "22:00")
	weekday := cfg.Weekday % 7
	// Most recent window start (A) at or before now.
	daysSince := (int(now.Weekday()) - weekday + 7) % 7
	candidateT := util.StartOfDay(now).AddDate(0, 0, -daysSince).Add(time.Duration(tHour)*time.Hour + time.Duration(tMin)*time.Minute)
	// The first check for a Saturday 00:05 release is on Friday at 23:50.
	if !now.Before(candidateT.AddDate(0, 0, 7).Add(-15 * time.Minute)) {
		candidateT = candidateT.AddDate(0, 0, 7)
	}
	a := candidateT.Add(-15 * time.Minute)
	if now.Before(a) {
		res := Result{
			WeekKey:       util.CSTDate(candidateT),
			MissedWeeks:   st.MissedWeeks,
			MissedWeekKey: st.MissedWeekKey,
			WindowStart:   a,
			WindowMissed:  candidateT.Add(240 * time.Minute),
			WindowEnd:     candidateT.Add(240 * time.Minute),
		}
		res.State = "DAILY"
		res.NextPollAt = earliest(nextDaily(now, cfg.DailyCheck), a)
		return res
	}
	highEnd := candidateT.Add(60 * time.Minute)
	mediumEnd := candidateT.Add(240 * time.Minute)
	weekKey := util.CSTDate(candidateT)

	res := Result{
		WeekKey:       weekKey,
		FoundThisWeek: st.FoundThisWeek && st.WeekKey == weekKey,
		MissedWeeks:   st.MissedWeeks,
		MissedWeekKey: st.MissedWeekKey,
		WindowStart:   a,
		WindowMissed:  mediumEnd,
		WindowEnd:     mediumEnd,
	}
	hiatus := res.MissedWeeks >= cfg.HiatusWeeks

	nextWeek := nextWindowStart(now, weekday, tHour, tMin)
	if res.FoundThisWeek {
		res.State = "DAILY"
		res.NextPollAt = nextWeek
		if cfg.AutoReplace {
			for _, h := range []int{24, 72} {
				if at := candidateT.Add(time.Duration(h) * time.Hour); at.After(now) {
					res.NextPollAt = earliest(at, nextWeek)
					break
				}
			}
		}
		return res
	}
	if hiatus {
		res.State = "HIATUS"
		// Check once at the end of each release window, not before release.
		res.NextPollAt = mediumEnd
		if !mediumEnd.After(now) {
			res.NextPollAt = mediumEnd.AddDate(0, 0, 7)
		}
		return res
	}
	if now.Before(highEnd) {
		res.State = "ARMED"
		res.NextPollAt = nextOnGrid(now, a, cfg.HighInterval)
		return res
	}
	if now.Before(mediumEnd) {
		res.State = "MEDIUM"
		res.NextPollAt = nextMedium(now, candidateT)
		return res
	}
	// Give late releases another day, with six-hour spacing.
	if res.MissedWeekKey != weekKey {
		res.MissedWeeks++
		res.MissedWeekKey = weekKey
	}
	if res.MissedWeeks >= cfg.HiatusWeeks {
		res.State = "HIATUS"
		res.NextPollAt = mediumEnd.AddDate(0, 0, 7)
	} else {
		res.State = "MISSED"
		res.NextPollAt = earliest(nextDaily(now, cfg.DailyCheck), nextWeek)
		if limit := candidateT.Add(24 * time.Hour); now.Before(limit) {
			res.NextPollAt = earliest(nextOnGrid(now, mediumEnd, 6*time.Hour), limit)
		}
	}
	return res
}

func fixedResult(now time.Time, cfg Config, st model.Schedule) Result {
	interval := time.Duration(30) * time.Minute
	res := Result{State: "DAILY", WeekKey: util.CSTDate(now), FoundThisWeek: false, MissedWeeks: st.MissedWeeks, MissedWeekKey: st.MissedWeekKey}
	res.NextPollAt = now.Add(interval)
	return res
}

func nextDaily(now time.Time, hhmm string) time.Time {
	h, m := util.ParseHHMM(hhmm, "12:00")
	start := util.StartOfDay(now)
	t := start.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	if !t.After(now) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

func nextWindowStart(now time.Time, weekday, h, m int) time.Time {
	now = now.In(util.CST)
	days := (weekday - int(now.Weekday()) + 7) % 7
	start := util.StartOfDay(now).AddDate(0, 0, days)
	a := start.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute - 15*time.Minute)
	if !a.After(now) {
		a = a.AddDate(0, 0, 7)
	}
	return a
}

func nextOnGrid(now, origin time.Time, interval time.Duration) time.Time {
	if now.Before(origin) {
		return origin
	}
	diff := now.Sub(origin)
	n := diff/interval + 1
	return origin.Add(n * interval)
}

func nextMedium(now, t time.Time) time.Time {
	for _, minutes := range []int{120, 180, 240} {
		next := t.Add(time.Duration(minutes) * time.Minute)
		if next.After(now) {
			return next
		}
	}
	return t.Add(240 * time.Minute)
}

func earliest(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// Release nights start at noon in Beijing. Keep the civil weekday and
// clock together even when a release slips past midnight.
func night(t time.Time) (int, int) {
	t = t.In(util.CST)
	minute := t.Hour()*60 + t.Minute()
	if minute < 720 {
		minute += 1440
		t = t.AddDate(0, 0, -1)
	}
	return int(t.Weekday()), minute
}

// LearnWindow chooses the earliest publication on the most common night.
// When only the clock is locked, map it to the correct side of midnight.
func LearnWindow(samples []time.Time, lockedClock string) (string, int, bool) {
	if len(samples) < 3 {
		return "", -1, false
	}
	if len(samples) > 4 {
		samples = samples[len(samples)-4:]
	}
	var counts [7]int
	best := -1
	for i := len(samples) - 1; i >= 0; i-- {
		wd, _ := night(samples[i])
		counts[wd]++
		if best < 0 || counts[wd] > counts[best] {
			best = wd
		}
	}
	if counts[best] < 2 {
		return "", -1, false
	}
	first := 48 * 60
	for _, t := range samples {
		if wd, m := night(t); wd == best && m < first {
			first = m
		}
	}
	if lockedClock != "" {
		h, m := util.ParseHHMM(lockedClock, "22:00")
		first = h*60 + m
		if first < 720 {
			first += 1440
		}
	}
	return clock(first), (best + first/1440) % 7, true
}

func clock(minutes int) string {
	return time.Date(2000, 1, 1, 0, minutes, 0, 0, util.CST).Format("15:04")
}

func LearnWindowStart(samples []time.Time, defaultT string) (string, bool) {
	t, _, ok := LearnWindow(samples, "")
	if !ok {
		return defaultT, false
	}
	return t, true
}

// LearnT calculates a median on a continuous evening-to-morning timeline.
func LearnT(samples []time.Time, defaultT string) (string, bool) {
	if len(samples) < 3 {
		return defaultT, false
	}
	if len(samples) > 4 {
		samples = samples[len(samples)-4:]
	}
	var minutes []int
	for _, t := range samples {
		_, m := night(t)
		minutes = append(minutes, m)
	}
	sort.Ints(minutes)
	mid := len(minutes) / 2
	return clock((minutes[mid] + minutes[(len(minutes)-1)/2]) / 2), true
}

func DateKey(t time.Time) string { return util.CSTDate(t) }

// LearnWeekday is paired with LearnT. For example, an even sample
// spanning Friday 23:00 and Saturday 01:30 has a Saturday 00:15 median.
func LearnWeekday(samples []time.Time) int {
	t, ok := LearnT(samples, "")
	if !ok {
		return -1
	}
	_, wd, _ := LearnWindow(samples, t)
	return wd
}
