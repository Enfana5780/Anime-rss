package util

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

var CST = mustLoadCST()

func mustLoadCST() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		// Fixed offset fallback: China has no DST.
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}

// Clock is injectable so scheduling logic can be tested with a simulated clock.
type Clock interface {
	Now() time.Time
}

type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now().In(CST) }

type FixedClock struct{ T time.Time }

func (c FixedClock) Now() time.Time { return c.T.In(CST) }

func NowString() string { return time.Now().In(CST).Format(time.RFC3339) }

func FormatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(CST).Format(time.RFC3339)
}

func ParseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	layouts := []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02"}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, CST); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法解析时间 %q", s)
}

func ParseFlexibleTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	if t, err := ParseTime(s); err == nil {
		return t
	}
	layouts := []string{
		time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822,
		"Mon, 02 Jan 2006 15:04:05 GMT", "2006/01/02 15:04:05",
		"2006/01/02", "01/02/2006 3:04 PM", "1/2/2006 3:04 PM",
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.In(CST)
		}
	}
	return time.Time{}
}

// CSTDate returns a YYYY-MM-DD key in China Standard Time.
func CSTDate(t time.Time) string { return t.In(CST).Format("2006-01-02") }

// StartOfDay returns midnight in CST.
func StartOfDay(t time.Time) time.Time {
	t = t.In(CST)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, CST)
}

func ParseHHMM(s string, def string) (hour, minute int) {
	if s == "" {
		s = def
	}
	if _, err := fmt.Sscanf(s, "%d:%d", &hour, &minute); err != nil {
		_, _ = fmt.Sscanf(def, "%d:%d", &hour, &minute)
	}
	if hour < 0 || hour > 23 {
		hour = 0
	}
	if minute < 0 || minute > 59 {
		minute = 0
	}
	return
}

func RandomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func Clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func BoolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
