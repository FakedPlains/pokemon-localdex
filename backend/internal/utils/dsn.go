package utils

import (
	"net/url"
	"strings"
)

// IsPostgresDSN reports whether target looks like a PostgreSQL connection URL or keyword/value DSN.
func IsPostgresDSN(target string) bool {
	t := strings.TrimSpace(target)
	lower := strings.ToLower(t)
	return strings.HasPrefix(lower, "postgres://") ||
		strings.HasPrefix(lower, "postgresql://") ||
		(strings.Contains(lower, "host=") && (strings.Contains(lower, "dbname=") || strings.Contains(lower, "user=")))
}

// EnsurePostgresTimezoneDSN appends TimeZone=Asia/Shanghai to a PostgreSQL URL or
// keyword/value DSN unless a timezone parameter is already explicitly configured.
func EnsurePostgresTimezoneDSN(dsn string) string {
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" {
		return trimmed
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return trimmed
		}
		q := u.Query()
		for k := range q {
			if strings.EqualFold(k, "timezone") {
				return trimmed
			}
		}
		raw := strings.TrimRight(u.RawQuery, "&")
        if raw == "" {
            u.RawQuery = "TimeZone=" + ShanghaiTZName
        } else {
            u.RawQuery = raw + "&TimeZone=" + ShanghaiTZName
        }
		return u.String()
	}
	for _, field := range strings.Fields(trimmed) {
		if idx := strings.IndexByte(field, '='); idx > 0 {
			if strings.EqualFold(field[:idx], "timezone") {
				return trimmed
			}
		}
	}
	return trimmed + " TimeZone=" + ShanghaiTZName
}

// RedactDSN masks the password in a PostgreSQL URL for safe logging.
func RedactDSN(dsn string) string {
	if u, err := url.Parse(dsn); err == nil && u.User != nil {
		if _, hasPass := u.User.Password(); hasPass {
			u.User = url.UserPassword(u.User.Username(), "***")
			return u.String()
		}
	}
	return dsn
}
