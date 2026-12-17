package utils

import (
	"fmt"
	"strings"
	"time"
)

const ShanghaiTZName = "Asia/Shanghai"

// ShanghaiLocation is the canonical Asia/Shanghai timezone used across DB connections,
// scheduled usage snapshots, crawler timestamps, and API timestamp serialization.
var ShanghaiLocation = func() *time.Location {
	loc, err := time.LoadLocation(ShanghaiTZName)
	if err != nil {
		return time.FixedZone(ShanghaiTZName, 8*3600)
	}
	return loc
}()

// InitShanghaiLocal locks the process default timezone (time.Local) to Asia/Shanghai.
func InitShanghaiLocal() {
	time.Local = ShanghaiLocation
}

// NowShanghai returns the current instant in Asia/Shanghai.
func NowShanghai() time.Time {
	return time.Now().In(ShanghaiLocation)
}

// ShanghaiDate truncates t to 00:00:00 of its calendar day in Asia/Shanghai.
func ShanghaiDate(t time.Time) time.Time {
	sh := t.In(ShanghaiLocation)
	return time.Date(sh.Year(), sh.Month(), sh.Day(), 0, 0, 0, 0, ShanghaiLocation)
}

// ShanghaiPrevDate returns the previous calendar day (T-1, 00:00:00) in Asia/Shanghai.
// Used when recording daily snapshot_date for jobs that fetch yesterday's settled data.
func ShanghaiPrevDate(t time.Time) time.Time {
	return ShanghaiDate(t).AddDate(0, 0, -1)
}

// FormatShanghaiDate formats t as YYYY-MM-DD in Asia/Shanghai.
func FormatShanghaiDate(t time.Time) string {
	return t.In(ShanghaiLocation).Format("2006-01-02")
}

// FormatShanghaiRFC3339 formats t as RFC3339 in Asia/Shanghai, returning "" for zero time.
func FormatShanghaiRFC3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(ShanghaiLocation).Format(time.RFC3339)
}

// FormatShanghaiRFC3339Ptr formats a *time.Time as RFC3339 in Asia/Shanghai, returning "" for nil/zero.
func FormatShanghaiRFC3339Ptr(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.In(ShanghaiLocation).Format(time.RFC3339)
}

// NormalizeTimePtrShanghai returns a new *time.Time in Asia/Shanghai, or nil for nil/zero.
func NormalizeTimePtrShanghai(t *time.Time) *time.Time {
	if t == nil || t.IsZero() {
		return nil
	}
	sh := t.In(ShanghaiLocation)
	return &sh
}

// ParseTimestampShanghai parses common ISO-8601 / PostgreSQL / SQLite date-time strings
// and normalizes the resulting time.Time to Asia/Shanghai.
func ParseTimestampShanghai(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty timestamp")
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999-07",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05-07",
	} {
		if parsed, err := time.Parse(layout, s); err == nil {
			return parsed.In(ShanghaiLocation), nil
		}
	}
	for _, layout := range []string{
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02",
	} {
		if parsed, err := time.ParseInLocation(layout, s, ShanghaiLocation); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported timestamp format %q", raw)
}
