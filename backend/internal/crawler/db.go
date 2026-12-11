package crawler

import (
	"database/sql"
	"fmt"
	"strings"
)

// IsPostgresTarget reports whether target is a PostgreSQL DSN/URL.
func IsPostgresTarget(target string) bool {
	t := strings.TrimSpace(target)
	lower := strings.ToLower(t)
	return strings.HasPrefix(lower, "postgres://") ||
		strings.HasPrefix(lower, "postgresql://") ||
		(strings.Contains(lower, "host=") && (strings.Contains(lower, "dbname=") || strings.Contains(lower, "user=")))
}

// OpenDB opens a PostgreSQL database (via DSN/URL) for crawler read/write (DML-only) operations.
func OpenDB(target string) (*sql.DB, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return nil, fmt.Errorf("PostgreSQL DATABASE_URL is required (e.g. postgres://user:pass@127.0.0.1:5433/localdex_test?sslmode=disable)")
	}
	if !IsPostgresTarget(target) {
		return nil, fmt.Errorf("unsupported database target %q: only PostgreSQL DSN/URL is supported", target)
	}

	db, err := sql.Open(pgRebindDriverName, target)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return db, nil
}

func nullableStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func sourceFields(src *RawPage) (any, any, any) {
	if src == nil {
		return nil, nil, nil
	}
	return nullableStr(src.URL), nullableStr(src.Title), nullableStr(src.FetchedAt)
}

func lookupAbilityID(tx *sql.Tx, name string) *int64 {
	if name == "" {
		return nil
	}
	var id int64
	if err := tx.QueryRow("SELECT id FROM abilities WHERE name_zh = ? OR name_ja = ? LIMIT 1", name, name).Scan(&id); err != nil {
		return nil
	}
	return &id
}

func lookupPokemonByName(tx *sql.Tx, name string) *int64 {
	if name == "" {
		return nil
	}
	var id int64
	if err := tx.QueryRow("SELECT id FROM pokemon WHERE name_zh = ? LIMIT 1", name).Scan(&id); err != nil {
		return nil
	}
	return &id
}

func lookupItemID(tx *sql.Tx, nameZh string) *int64 {
	if nameZh == "" {
		return nil
	}
	fw := ToFullwidthAlnum(nameZh)
	var id int64
	err := tx.QueryRow(
		"SELECT id FROM items WHERE name_zh IN (?, ?) OR name_ja IN (?, ?) LIMIT 1",
		nameZh, fw, nameZh, fw,
	).Scan(&id)
	if err != nil {
		return nil
	}
	return &id
}
