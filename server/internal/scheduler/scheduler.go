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
	weekday := ((cfg.Weekday % 7) + 7) % 7
	// Most recent window start (A) at or before now.
	daysSince := (int(now.Weekday()) - weekday + 7) % 7
	candidateT := util.StartOfDay(now).AddDate(0, 0, -daysSince).Add(time.Duration(tHour)*time.Hour + time.Duration(tMin)*time.Minute)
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
	if st.WeekKey != weekKey {
		res.FoundThisWeek = false
	}
	hiatus := res.MissedWeeks >= cfg.HiatusWeeks

	if res.FoundThisWeek {
		res.State = "DAILY"
		// Do not wait past the next weekly window. This matters for early
		// morning shows (for example Sunday 00:30): the previous evening's
		// daily check must arm the upcoming 00:15 window instead of sleeping
		// until 21:00 the next day.
		res.NextPollAt = earliest(nextDaily(now, cfg.DailyCheck), nextWindowStart(now, weekday, tHour, tMin))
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
	// The high and medium windows are over. Mark the week missed once, then
	// return to the daily schedule instead of continuing hourly all day.
	if res.MissedWeekKey != weekKey {
		res.MissedWeeks++
		res.MissedWeekKey = weekKey
		hiatus = res.MissedWeeks >= cfg.HiatusWeeks
	}
	if hiatus {
		res.State = "HIATUS"
	} else {
		res.State = "MISSED"
	}
	res.NextPollAt = earliest(nextDaily(now, cfg.DailyCheck), nextWindowStart(now, weekday, tHour, tMin))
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

func nextHourly(now, origin time.Time) time.Time {
	if now.Before(origin) {
		return origin
	}
	diff := now.Sub(origin)
	n := diff/time.Hour + 1
	return origin.Add(n * time.Hour)
}

func firstAtOrAfter(t time.Time, hour, minute int) time.Time {
	t = t.In(util.CST)
	c := util.StartOfDay(t).Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
	if c.Before(t) {
		c = c.AddDate(0, 0, 1)
	}
	return c
}

func earliest(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// LearnWindowStart picks the earliest recent publish time as the check window
// start. Times before noon are treated as an extension of the previous night
// so a 23:25 episode and a 01:25 episode compare correctly.
func LearnWindowStart(samples []time.Time, defaultT string) (string, bool) {
	if len(samples) < 3 {
		return defaultT, false
	}
	if len(samples) > 4 {
		samples = samples[len(samples)-4:]
	}
	// Normalized values are in [0, 2880): after-midnight times get +24h.
	// Initialise above that range so a show whose samples are all after
	// midnight (for example 00:30) still yields the correct clock time.
	earliest := 48 * 60
	for _, s := range samples {
		s = s.In(util.CST)
		m := s.Hour()*60 + s.Minute()
		if m < 12*60 {
			m += 24 * 60
		}
		if m < earliest {
			earliest = m
		}
	}
	earliest %= 24 * 60
	t := time.Date(2000, 1, 1, earliest/60, earliest%60, 0, 0, util.CST)
	return t.Format("15:04"), true
}

// LearnT takes the median clock time of up to four samples. It returns the
// learned HH:MM and false while there are fewer than three usable samples.
func LearnT(samples []time.Time, defaultT string) (string, bool) {
	if len(samples) == 0 {
		return defaultT, false
	}
	if len(samples) > 4 {
		samples = samples[len(samples)-4:]
	}
	minutes := make([]int, 0, len(samples))
	for _, s := range samples {
		s = s.In(util.CST)
		minutes = append(minutes, s.Hour()*60+s.Minute())
	}
	if len(minutes) < 3 {
		return defaultT, false
	}
	sort.Ints(minutes)
	median := minutes[len(minutes)/2]
	t := time.Date(2000, 1, 1, median/60, median%60, 0, 0, util.CST)
	return t.Format("15:04"), true
}

func DateKey(t time.Time) string { return util.CSTDate(t) }

// LearnWeekday returns the most common weekday (CST) among recent samples.
func LearnWeekday(samples []time.Time) int {
	if len(samples) == 0 {
		return -1
	}
	if len(samples) > 4 {
		samples = samples[len(samples)-4:]
	}
	counts := map[int]int{}
	best, bestN := -1, 0
	for _, s := range samples {
		wd := int(s.In(util.CST).Weekday())
		counts[wd]++
		if counts[wd] > bestN {
			best, bestN = wd, counts[wd]
		}
	}
	return best
}
