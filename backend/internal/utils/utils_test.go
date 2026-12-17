package utils

import (
	"strings"
	"testing"
	"time"
)

func TestIsPostgresDSN(t *testing.T) {
	if !IsPostgresDSN("postgres://user:pass@localhost:5432/localdex?sslmode=disable") {
		t.Error("expected postgres:// URL to be recognized")
	}
	if !IsPostgresDSN("postgresql://localhost/localdex") {
		t.Error("expected postgresql:// URL to be recognized")
	}
	if !IsPostgresDSN("host=localhost user=localdex dbname=localdex port=5432") {
		t.Error("expected keyword/value DSN to be recognized")
	}
	if IsPostgresDSN("data/sqlite/localdex.sqlite") || IsPostgresDSN(":memory:") {
		t.Error("did not expect non-Postgres path to be recognized")
	}
}

func TestRedactDSN(t *testing.T) {
	got := RedactDSN("postgres://localdex:secret@127.0.0.1:5432/localdex?sslmode=disable")
	if strings.Contains(got, "secret") || !strings.Contains(got, "localdex:%2A%2A%2A@") && !strings.Contains(got, "localdex:***@") {
		t.Fatalf("expected password redacted, got %q", got)
	}
}

func TestParseTimestampShanghaiAndDate(t *testing.T) {
	// UTC 2026-12-14T20:30:00Z -> Asia/Shanghai 2026-12-15 04:30:00+08:00
	ts, err := ParseTimestampShanghai("2026-12-14T20:30:00Z")
	if err != nil {
		t.Fatalf("ParseTimestampShanghai: %v", err)
	}
	if _, offset := ts.Zone(); offset != 8*3600 {
		t.Fatalf("expected +08:00 offset, got %d", offset)
	}
	if got := FormatShanghaiDate(ts); got != "2026-12-15" {
		t.Fatalf("expected Shanghai date 2026-12-15, got %s", got)
	}
	d := ShanghaiDate(ts)
	if d.Year() != 2026 || d.Month() != time.December || d.Day() != 15 || d.Hour() != 0 {
		t.Fatalf("unexpected ShanghaiDate: %v", d)
	}
	prev := ShanghaiPrevDate(ts)
	if got := FormatShanghaiDate(prev); got != "2026-12-14" {
		t.Fatalf("expected ShanghaiPrevDate 2026-12-14, got %s", got)
	}
	if !strings.HasSuffix(ts.Format(time.RFC3339), "+08:00") {
		t.Fatalf("expected RFC3339 +08:00, got %s", ts.Format(time.RFC3339))
	}

	if got := FormatShanghaiRFC3339(time.Time{}); got != "" {
		t.Fatalf("FormatShanghaiRFC3339(zero) = %q, want empty", got)
	}
	if got := FormatShanghaiRFC3339(ts); got != "2026-12-15T04:30:00+08:00" {
		t.Fatalf("FormatShanghaiRFC3339 = %q, want 2026-12-15T04:30:00+08:00", got)
	}
	if got := FormatShanghaiRFC3339Ptr(nil); got != "" {
		t.Fatalf("FormatShanghaiRFC3339Ptr(nil) = %q, want empty", got)
	}
	if got := FormatShanghaiRFC3339Ptr(&ts); got != "2026-12-15T04:30:00+08:00" {
		t.Fatalf("FormatShanghaiRFC3339Ptr = %q, want 2026-12-15T04:30:00+08:00", got)
	}
	if got := NormalizeTimePtrShanghai(nil); got != nil {
		t.Fatalf("NormalizeTimePtrShanghai(nil) = %v, want nil", got)
	}
	utc := time.Date(2026, 12, 14, 20, 30, 0, 0, time.UTC)
	norm := NormalizeTimePtrShanghai(&utc)
	if norm == nil || norm.Format(time.RFC3339) != "2026-12-15T04:30:00+08:00" {
		t.Fatalf("NormalizeTimePtrShanghai(utc) = %v, want 2026-12-15T04:30:00+08:00", norm)
	}
}
