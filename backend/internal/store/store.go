package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const inChunkSize = 500

// Store provides pure single-table GORM database access across all models.
// No cross-model calls, DTO formatting, or business rules live in this layer.
type Store struct {
	gdb    *gorm.DB
	db     *sql.DB
	driver string
}

// IsPostgresDSN reports whether target looks like a PostgreSQL connection URL or keyword/value DSN.
func IsPostgresDSN(target string) bool {
	t := strings.TrimSpace(target)
	lower := strings.ToLower(t)
	return strings.HasPrefix(lower, "postgres://") ||
		strings.HasPrefix(lower, "postgresql://") ||
		(strings.Contains(lower, "host=") && (strings.Contains(lower, "dbname=") || strings.Contains(lower, "user=")))
}

// Open connects to a PostgreSQL database using the provided DSN/URL (DATABASE_URL).
func Open(target string) (*Store, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return nil, fmt.Errorf("PostgreSQL DATABASE_URL is required (e.g. postgres://user:pass@127.0.0.1:5433/localdex_test?sslmode=disable)")
	}
	if !IsPostgresDSN(target) {
		return nil, fmt.Errorf("unsupported database target %q: only PostgreSQL DSN/URL is supported", target)
	}

	gormCfg := &gorm.Config{
		Logger:                 logger.Default.LogMode(logger.Silent),
		SkipDefaultTransaction: true,
		PrepareStmt:            true,
	}

	gdb, err := gorm.Open(postgres.Open(target), gormCfg)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		return nil, fmt.Errorf("unwrap postgres sql.DB: %w", err)
	}
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &Store{gdb: gdb, db: sqlDB, driver: "postgres"}, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) Driver() string {
	if s == nil || s.driver == "" {
		return "unknown"
	}
	return s.driver
}

func (s *Store) Ping(ctx context.Context) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("store not initialized")
	}
	return s.db.PingContext(ctx)
}

func (s *Store) DB() *sql.DB {
	return s.db
}

func (s *Store) GormDB() *gorm.DB {
	return s.gdb
}

// WithTx executes fn within a database transaction, passing a transaction-scoped *Store
// so callers can compose multiple single-table store operations atomically.
func (s *Store) WithTx(ctx context.Context, fn func(tx *Store) error) error {
	return s.gdb.WithContext(ctx).Transaction(func(txDB *gorm.DB) error {
		return fn(&Store{
			gdb:    txDB,
			db:     s.db,
			driver: s.driver,
		})
	})
}

func (s *Store) HasData(ctx context.Context) bool {
	var cnt int64
	err := s.gdb.WithContext(ctx).Model(&PokemonModel{}).Count(&cnt).Error
	return err == nil && cnt > 0
}

// GenerationRecordRow holds the shared columns returned by *_generation_records tables.
type GenerationRecordRow struct {
	ID               int     `gorm:"column:id;primaryKey"`
	Generation       int     `gorm:"column:generation"`
	GameVersionCode  *string `gorm:"column:game_version_code"`
	Description      *string `gorm:"column:description"`
	Notes            *string `gorm:"column:notes"`
	VersionExclusive int     `gorm:"column:version_exclusive"`
}

func (s *Store) listGenerationRecords(ctx context.Context, table, fkCol string, entityID int) ([]GenerationRecordRow, error) {
	var rows []GenerationRecordRow
	err := s.gdb.WithContext(ctx).
		Table(table).
		Select("id", "generation", "game_version_code", "description", "notes", "version_exclusive").
		Where(fkCol+" = ?", entityID).
		Order("generation ASC").
		Find(&rows).Error
	return rows, err
}

// findByIDOrName looks up a row by numeric primary key `id` when `idOrName` parses as a positive integer
// (falling back to `name_zh` if not found), or directly by `name_zh` otherwise so index lookup is preserved.
func findByIDOrName[T any](ctx context.Context, gdb *gorm.DB, idOrName string) (*T, error) {
	db := gdb.WithContext(ctx)
	if numID, err := strconv.Atoi(idOrName); err == nil && numID > 0 {
		var row T
		err := db.Where("id = ?", numID).First(&row).Error
		if err == nil {
			return &row, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	var row T
	err := db.Where("name_zh = ?", idOrName).Order("id ASC").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// positionByID returns the 0-based position of `id` within a single-table `ORDER BY id ASC` query
// matching `applyFilters`, or nil when `id` is not present in the filtered set.
func (s *Store) positionByID(ctx context.Context, model any, id int, applyFilters func(*gorm.DB) *gorm.DB) (*int, error) {
	var res struct {
		Pos    int64 `gorm:"column:pos"`
		Exists int64 `gorm:"column:exists_cnt"`
	}
	tx := s.gdb.WithContext(ctx).Model(model)
	if applyFilters != nil {
		tx = applyFilters(tx)
	}
	if err := tx.
		Select("COUNT(CASE WHEN id < ? THEN 1 END) AS pos, COUNT(CASE WHEN id = ? THEN 1 END) AS exists_cnt", id, id).
		Where("id <= ?", id).
		Scan(&res).Error; err != nil {
		return nil, err
	}
	if res.Exists == 0 {
		return nil, nil
	}
	pos := int(res.Pos)
	return &pos, nil
}

func uniqueInts(ids []int) []int {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int]struct{}, len(ids))
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

func chunkInts(ids []int, size int) [][]int {
	if len(ids) == 0 {
		return nil
	}
	if size <= 0 {
		size = inChunkSize
	}
	chunks := make([][]int, 0, (len(ids)+size-1)/size)
	for start := 0; start < len(ids); start += size {
		end := start + size
		if end > len(ids) {
			end = len(ids)
		}
		chunks = append(chunks, ids[start:end])
	}
	return chunks
}
