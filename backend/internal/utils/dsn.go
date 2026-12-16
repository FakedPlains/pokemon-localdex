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
