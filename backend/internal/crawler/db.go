package crawler

import (
	"database/sql"
	"fmt"
	"strings"
)

// CoreSchemaTables lists the tables required by crawler DML operations.
// All table/index DDL is managed exclusively by backend/schema/schema.postgres.sql (never by crawler code).
var CoreSchemaTables = []string{
	"pokemon",
	"pokemon_forms",
	"pokemon_form_stats",
	"pokemon_form_types",
	"pokemon_form_abilities",
	"pokemon_form_images",
	"evolution_chains",
	"pokemon_moves",
	"moves",
	"move_generation_records",
	"abilities",
	"ability_generation_records",
	"items",
	"item_generation_records",
	"field_effects",
	"field_effect_modifiers",
	"field_effect_generation_records",
	"field_effect_sources",
	"champions_regulations",
	"champions_seasons",
	"champions_regulation_pokemon",
	"champions_regulation_items",
	"champions_usage_pokemon",
	"champions_usage_moves",
	"champions_usage_items",
	"champions_usage_abilities",
	"champions_usage_natures",
	"champions_usage_partners",
	"champions_usage_ev_spreads",
}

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

// VerifySchemaTables performs a read-only check confirming that all required tables
// already exist in the current PostgreSQL schema. Schema initialization must be performed via
// backend/schema/schema.postgres.sql.
func VerifySchemaTables(db *sql.DB, requiredTables ...string) error {
	if len(requiredTables) == 0 {
		requiredTables = CoreSchemaTables
	}
	rows, err := db.Query("SELECT tablename FROM pg_tables WHERE schemaname = current_schema()")
	if err != nil {
		return fmt.Errorf("query schema tables: %w", err)
	}
	defer rows.Close()

	existing := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err == nil {
			existing[name] = true
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("scan schema tables: %w", err)
	}

	var missing []string
	for _, tbl := range requiredTables {
		if !existing[tbl] {
			missing = append(missing, tbl)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf(
			"database schema is not initialized (missing tables: %s); please apply backend/schema/schema.postgres.sql first",
			strings.Join(missing, ", "),
		)
	}
	return nil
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
