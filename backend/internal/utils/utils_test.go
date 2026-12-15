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

func TestEnsurePostgresTimezoneDSN(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "url without timezone",
			in:   "postgres://u:p@127.0.0.1:5432/localdex?sslmode=disable",
			want: "postgres://u:p@127.0.0.1:5432/localdex?TimeZone=Asia%2FShanghai&sslmode=disable",
		},
		{
			name: "url already has timezone lowercase",
			in:   "postgres://u:p@127.0.0.1:5432/localdex?sslmode=disable&timezone=UTC",
			want: "postgres://u:p@127.0.0.1:5432/localdex?sslmode=disable&timezone=UTC",
		},
		{
			name: "keyword dsn without timezone",
			in:   "host=127.0.0.1 user=localdex dbname=localdex sslmode=disable",
			want: "host=127.0.0.1 user=localdex dbname=localdex sslmode=disable TimeZone=Asia/Shanghai",
		},
		{
			name: "keyword dsn with timezone",
			in:   "host=127.0.0.1 dbname=localdex TimeZone=Asia/Shanghai",
			want: "host=127.0.0.1 dbname=localdex TimeZone=Asia/Shanghai",
		},
	}
	for _, tc := range cases {
		got := EnsurePostgresTimezoneDSN(tc.in)
		if got != tc.want {
			t.Errorf("%s: EnsurePostgresTimezoneDSN(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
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
}
