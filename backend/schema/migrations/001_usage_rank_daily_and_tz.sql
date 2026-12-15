-- ============================================================
-- Migration 001: Daily Usage Rank Narrow Table + Asia/Shanghai TIMESTAMPTZ
-- Idempotent upgrade script for existing PostgreSQL 16+ instances.
-- Run with: psql "$DATABASE_URL" -f backend/schema/migrations/001_usage_rank_daily_and_tz.sql
-- ============================================================

BEGIN;

-- 1. Lock current database default timezone to Asia/Shanghai
DO $$
BEGIN
  EXECUTE format('ALTER DATABASE %I SET timezone TO %L', current_database(), 'Asia/Shanghai');
END $$;

SET LOCAL TIME ZONE 'Asia/Shanghai';

-- 2. Upgrade champions_usage_pokemon.fetched_at from TEXT to TIMESTAMPTZ (idempotent)
DO $$
BEGIN
  IF EXISTS (
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'champions_usage_pokemon'
      AND column_name = 'fetched_at'
      AND data_type = 'text'
  ) THEN
    ALTER TABLE champions_usage_pokemon
      ALTER COLUMN fetched_at TYPE TIMESTAMPTZ
      USING (
        CASE
          WHEN NULLIF(btrim(fetched_at), '') IS NULL THEN CURRENT_TIMESTAMP
          ELSE btrim(fetched_at)::timestamptz
        END
      );
    ALTER TABLE champions_usage_pokemon
      ALTER COLUMN fetched_at SET DEFAULT CURRENT_TIMESTAMP;
  END IF;
END $$;

-- 3. Create narrow daily usage rank history table
CREATE TABLE IF NOT EXISTS champions_usage_rank_daily (
  usage_pokemon_id INTEGER NOT NULL, -- FK -> champions_usage_pokemon(id)
  snapshot_date DATE NOT NULL,       -- 数据归属日期（Asia/Shanghai 业务自然日，任务执行日 T-1）
  rank SMALLINT NOT NULL,
  fetched_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (usage_pokemon_id, snapshot_date)
);
CREATE INDEX IF NOT EXISTS idx_usage_rank_daily_date
  ON champions_usage_rank_daily(snapshot_date, usage_pokemon_id);

-- 4. Seed baseline snapshot from existing champions_usage_pokemon rows (T-1 in Asia/Shanghai, idempotent)
INSERT INTO champions_usage_rank_daily (usage_pokemon_id, snapshot_date, rank, fetched_at)
SELECT
  id,
  (fetched_at AT TIME ZONE 'Asia/Shanghai')::date - 1,
  rank,
  fetched_at
FROM champions_usage_pokemon
ON CONFLICT (usage_pokemon_id, snapshot_date) DO NOTHING;

COMMIT;
