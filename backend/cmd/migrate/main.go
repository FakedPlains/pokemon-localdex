package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"github.com/jackc/pgx/v5"
	"github.com/spf13/cobra"
	_ "modernc.org/sqlite"
)

// orderedTables lists all 34 schema tables in strict foreign-key dependency order.
var orderedTables = []string{
	"pokemon",
	"moves",
	"move_generation_records",
	"abilities",
	"ability_generation_records",
	"items",
	"item_generation_records",
	"pokemon_forms",
	"pokemon_form_stats",
	"pokemon_form_types",
	"pokemon_form_abilities",
	"pokemon_form_images",
	"evolution_chains",
	"pokemon_moves",
	"move_flags",
	"ability_battle_effects",
	"item_battle_effects",
	"move_battle_effects",
	"field_effects",
	"field_effect_modifiers",
	"field_effect_generation_records",
	"field_effect_sources",
	"champions_regulations",
	"champions_seasons",
	"champions_regulation_pokemon",
	"champions_regulation_items",
	"champions_usage_pokemon",
	"champions_usage_rank_daily",
	"champions_usage_moves",
	"champions_usage_items",
	"champions_usage_abilities",
	"champions_usage_natures",
	"champions_usage_partners",
	"champions_usage_ev_spreads",
}

func resolveDefaultPath(candidates ...string) string {
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return candidates[0]
}

func main() {
	utils.InitShanghaiLocal()

	var (
		fromSQLite string
		toPostgres string
		schemaFile string
		initSchema bool
		truncate   bool
		verify     bool
	)

	defaultSQLite := resolveDefaultPath("data/sqlite/localdex.sqlite", "../data/sqlite/localdex.sqlite")
	defaultSchema := resolveDefaultPath("schema/schema.postgres.sql", "backend/schema/schema.postgres.sql", "../backend/schema/schema.postgres.sql")

	rootCmd := &cobra.Command{
		Use:   "localdex-migrate",
		Short: "Migrate Pokemon LocalDex data from SQLite to standalone PostgreSQL",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(toPostgres) == "" {
				return fmt.Errorf("--to (or DATABASE_URL env var) is required, e.g. postgres://localdex:localdex@127.0.0.1:5432/localdex?sslmode=disable")
			}
			return runMigrate(cmd.Context(), fromSQLite, toPostgres, schemaFile, initSchema, truncate, verify)
		},
	}

	f := rootCmd.Flags()
	f.StringVar(&fromSQLite, "from", defaultSQLite, "Source SQLite database file path")
	f.StringVar(&toPostgres, "to", strings.TrimSpace(os.Getenv("DATABASE_URL")), "Target PostgreSQL connection URL (env DATABASE_URL)")
	f.StringVar(&schemaFile, "schema", defaultSchema, "PostgreSQL DDL schema file path")
	f.BoolVar(&initSchema, "init-schema", true, "Apply PostgreSQL DDL schema before importing data")
	f.BoolVar(&truncate, "truncate", true, "Truncate target PostgreSQL tables before importing data")
	f.BoolVar(&verify, "verify", true, "Verify per-table row counts after migration")

	if err := rootCmd.Execute(); err != nil {
		log.Fatalf("[MIGRATE] %v", err)
	}
}

func runMigrate(ctx context.Context, sqlitePath, pgURL, schemaPath string, initSchema, truncate, verify bool) error {
	start := time.Now()

	srcDB, err := sql.Open("sqlite", fmt.Sprintf("file:%s?mode=ro&_pragma=busy_timeout(5000)", sqlitePath))
	if err != nil {
		return fmt.Errorf("open source sqlite %s: %w", sqlitePath, err)
	}
	defer srcDB.Close()
	if err := srcDB.PingContext(ctx); err != nil {
		return fmt.Errorf("ping source sqlite %s: %w", sqlitePath, err)
	}

	pgConn, err := pgx.Connect(ctx, utils.EnsurePostgresTimezoneDSN(pgURL))
	if err != nil {
		return fmt.Errorf("connect target postgres: %w", err)
	}
	defer pgConn.Close(ctx)
	if _, err := pgConn.Exec(ctx, "SET TIME ZONE 'Asia/Shanghai'"); err != nil {
		return fmt.Errorf("set postgres timezone: %w", err)
	}

	if initSchema {
		ddl, err := os.ReadFile(schemaPath)
		if err != nil {
			return fmt.Errorf("read postgres schema %s: %w", schemaPath, err)
		}
		log.Printf("[MIGRATE] Applying PostgreSQL schema from %s...", schemaPath)
		if _, err := pgConn.Exec(ctx, string(ddl)); err != nil {
			return fmt.Errorf("apply postgres schema: %w", err)
		}
	}

	// Discover existing SQLite tables so missing optional tables are skipped gracefully.
	srcTables, err := listSQLiteTables(ctx, srcDB)
	if err != nil {
		return err
	}

	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin postgres tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if truncate {
		log.Printf("[MIGRATE] Truncating %d target PostgreSQL tables...", len(orderedTables))
		quoted := make([]string, len(orderedTables))
		for i, tbl := range orderedTables {
			quoted[i] = pgx.Identifier{tbl}.Sanitize()
		}
		if _, err := tx.Exec(ctx, "TRUNCATE TABLE "+strings.Join(quoted, ", ")+" RESTART IDENTITY CASCADE"); err != nil {
			return fmt.Errorf("truncate target tables: %w", err)
		}
	}

	expectedCounts := make(map[string]int64, len(orderedTables))
	var totalRows int64

	for _, tbl := range orderedTables {
		if !srcTables[tbl] {
			log.Printf("[MIGRATE] %-36s skipped (not in SQLite)", tbl)
			continue
		}
		copied, err := copyTable(ctx, srcDB, tx, tbl)
		if err != nil {
			return fmt.Errorf("copy table %s: %w", tbl, err)
		}
		expectedCounts[tbl] = copied
		totalRows += copied

		// Synchronize PostgreSQL identity sequence to MAX(id)
		if err := resetIdentitySequence(ctx, tx, tbl); err != nil {
			return fmt.Errorf("reset sequence for %s: %w", tbl, err)
		}
		log.Printf("[MIGRATE] %-36s %8d rows", tbl, copied)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit postgres tx: %w", err)
	}

	if verify {
		for _, tbl := range orderedTables {
			if !srcTables[tbl] {
				continue
			}
			var pgCount int64
			if err := pgConn.QueryRow(ctx, "SELECT COUNT(*) FROM "+pgx.Identifier{tbl}.Sanitize()).Scan(&pgCount); err != nil {
				return fmt.Errorf("verify count %s: %w", tbl, err)
			}
			if pgCount != expectedCounts[tbl] {
				return fmt.Errorf("row count mismatch on %s: sqlite=%d postgres=%d", tbl, expectedCounts[tbl], pgCount)
			}
		}
		log.Printf("[MIGRATE] Row count verification passed for all %d tables.", len(expectedCounts))
	}

	log.Printf("[MIGRATE] Done! Migrated %d total rows across %d tables in %s.", totalRows, len(expectedCounts), time.Since(start).Round(time.Millisecond))
	return nil
}

func listSQLiteTables(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		return nil, fmt.Errorf("list sqlite tables: %w", err)
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err == nil {
			out[name] = true
		}
	}
	return out, rows.Err()
}

func loadTargetColumnTypes(ctx context.Context, dstTx pgx.Tx, table string) (map[string]string, error) {
	rows, err := dstTx.Query(ctx, `
		SELECT column_name, data_type
		FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = $1
	`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	types := make(map[string]string)
	for rows.Next() {
		var col, dt string
		if err := rows.Scan(&col, &dt); err != nil {
			return nil, err
		}
		types[col] = dt
	}
	return types, rows.Err()
}

func convertCopyValue(val any, pgDataType string) (any, error) {
	if val == nil {
		return nil, nil
	}
	if b, ok := val.([]byte); ok {
		val = string(b)
	}
	switch pgDataType {
	case "timestamp with time zone", "timestamp without time zone":
		if s, ok := val.(string); ok {
			if strings.TrimSpace(s) == "" {
				return nil, nil
			}
			return utils.ParseTimestampShanghai(s)
		}
	case "date":
		if s, ok := val.(string); ok {
			if strings.TrimSpace(s) == "" {
				return nil, nil
			}
			ts, err := utils.ParseTimestampShanghai(s)
			if err != nil {
				return nil, err
			}
			return utils.ShanghaiDate(ts), nil
		}
	}
	return val, nil
}

func copyTable(ctx context.Context, srcDB *sql.DB, dstTx pgx.Tx, table string) (int64, error) {
	colTypes, err := loadTargetColumnTypes(ctx, dstTx, table)
	if err != nil {
		return 0, fmt.Errorf("load column types for %s: %w", table, err)
	}

	rows, err := srcDB.QueryContext(ctx, "SELECT * FROM "+table)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return 0, err
	}
	colCount := len(cols)
	rawVals := make([]any, colCount)
	scanPtrs := make([]any, colCount)
	for i := range rawVals {
		scanPtrs[i] = &rawVals[i]
	}

	const batchSize = 2000
	batch := make([][]any, 0, batchSize)
	var total int64

	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		n, err := dstTx.CopyFrom(ctx, pgx.Identifier{table}, cols, pgx.CopyFromRows(batch))
		if err != nil {
			return err
		}
		total += n
		batch = batch[:0]
		return nil
	}

	for rows.Next() {
		if err := rows.Scan(scanPtrs...); err != nil {
			return 0, err
		}
		rowCopy := make([]any, colCount)
		for i, v := range rawVals {
			converted, err := convertCopyValue(v, colTypes[cols[i]])
			if err != nil {
				return 0, fmt.Errorf("convert column %s.%s: %w", table, cols[i], err)
			}
			rowCopy[i] = converted
		}
		batch = append(batch, rowCopy)
		if len(batch) >= batchSize {
			if err := flush(); err != nil {
				return 0, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if err := flush(); err != nil {
		return 0, err
	}
	return total, nil
}

func resetIdentitySequence(ctx context.Context, tx pgx.Tx, table string) error {
	var seqName sql.NullString
	if err := tx.QueryRow(ctx, "SELECT pg_get_serial_sequence($1, 'id')", table).Scan(&seqName); err != nil {
		return err
	}
	if !seqName.Valid || seqName.String == "" {
		// Explicit primary key tables (pokemon, moves, abilities) have no identity sequence.
		return nil
	}
	var maxID sql.NullInt64
	if err := tx.QueryRow(ctx, "SELECT MAX(id) FROM "+pgx.Identifier{table}.Sanitize()).Scan(&maxID); err != nil {
		return err
	}
	if maxID.Valid && maxID.Int64 > 0 {
		_, err := tx.Exec(ctx, "SELECT setval($1, $2, true)", seqName.String, maxID.Int64)
		return err
	}
	_, err := tx.Exec(ctx, "SELECT setval($1, 1, false)", seqName.String)
	return err
}
