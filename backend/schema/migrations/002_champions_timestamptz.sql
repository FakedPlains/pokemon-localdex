-- ============================================================
-- Migration 002: Champions Season & Regulation TIMESTAMPTZ + Drop period_text
-- Idempotent upgrade script for existing PostgreSQL 16+ instances.
-- Run with: psql "$DATABASE_URL" -f backend/schema/migrations/002_champions_timestamptz.sql
--
-- Conversion rules (Asia/Shanghai, UTC+8):
--   start_at:
--     YYYY-MM-DD       -> YYYY-MM-DD 10:00:00+08:00
--     YYYY-MM-DDTHH:MM -> YYYY-MM-DD HH:MM:00+08:00
--     other timestamp  -> ::timestamptz
--   end_at:
--     YYYY-MM-DD       -> YYYY-MM-DD 23:59:59+08:00
--     YYYY-MM-DDTHH:MM -> YYYY-MM-DD HH:MM:59+08:00  (e.g. 09:59 -> 09:59:59+08:00)
--     other timestamp  -> ::timestamptz
-- ============================================================

BEGIN;

SET LOCAL TIME ZONE 'Asia/Shanghai';

-- 1. Upgrade champions_regulations.start_at & end_at from TEXT to TIMESTAMPTZ
DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'champions_regulations'
      AND column_name = 'start_at'
      AND data_type = 'text'
  ) THEN
    ALTER TABLE champions_regulations
      ALTER COLUMN start_at TYPE TIMESTAMPTZ
      USING (
        CASE
          WHEN NULLIF(btrim(start_at), '') IS NULL THEN NULL
          WHEN btrim(start_at) ~ '^\d{4}-\d{2}-\d{2}$' THEN (btrim(start_at) || ' 10:00:00+08:00')::timestamptz
          WHEN btrim(start_at) ~ '^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}$' THEN (replace(btrim(start_at), 'T', ' ') || ':00+08:00')::timestamptz
          ELSE btrim(start_at)::timestamptz
        END
      );
  END IF;

  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'champions_regulations'
      AND column_name = 'end_at'
      AND data_type = 'text'
  ) THEN
    ALTER TABLE champions_regulations
      ALTER COLUMN end_at TYPE TIMESTAMPTZ
      USING (
        CASE
          WHEN NULLIF(btrim(end_at), '') IS NULL THEN NULL
          WHEN btrim(end_at) ~ '^\d{4}-\d{2}-\d{2}$' THEN (btrim(end_at) || ' 23:59:59+08:00')::timestamptz
          WHEN btrim(end_at) ~ '^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}$' THEN (replace(btrim(end_at), 'T', ' ') || ':59+08:00')::timestamptz
          ELSE btrim(end_at)::timestamptz
        END
      );
  END IF;
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'champions_regulations'
      AND column_name = 'source_fetched_at'
      AND data_type = 'text'
  ) THEN
    ALTER TABLE champions_regulations
      ALTER COLUMN source_fetched_at TYPE TIMESTAMPTZ
      USING (
        CASE
          WHEN NULLIF(btrim(source_fetched_at), '') IS NULL THEN NULL
          ELSE btrim(source_fetched_at)::timestamptz
        END
      );
  END IF;
END $$;

-- 2. Upgrade champions_seasons.start_at, end_at & source_fetched_at from TEXT to TIMESTAMPTZ
DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'champions_seasons'
      AND column_name = 'start_at'
      AND data_type = 'text'
  ) THEN
    ALTER TABLE champions_seasons
      ALTER COLUMN start_at TYPE TIMESTAMPTZ
      USING (
        CASE
          WHEN NULLIF(btrim(start_at), '') IS NULL THEN NULL
          WHEN btrim(start_at) ~ '^\d{4}-\d{2}-\d{2}$' THEN (btrim(start_at) || ' 10:00:00+08:00')::timestamptz
          WHEN btrim(start_at) ~ '^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}$' THEN (replace(btrim(start_at), 'T', ' ') || ':00+08:00')::timestamptz
          ELSE btrim(start_at)::timestamptz
        END
      );
  END IF;

  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'champions_seasons'
      AND column_name = 'end_at'
      AND data_type = 'text'
  ) THEN
    ALTER TABLE champions_seasons
      ALTER COLUMN end_at TYPE TIMESTAMPTZ
      USING (
        CASE
          WHEN NULLIF(btrim(end_at), '') IS NULL THEN NULL
          WHEN btrim(end_at) ~ '^\d{4}-\d{2}-\d{2}$' THEN (btrim(end_at) || ' 23:59:59+08:00')::timestamptz
          WHEN btrim(end_at) ~ '^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}$' THEN (replace(btrim(end_at), 'T', ' ') || ':59+08:00')::timestamptz
          ELSE btrim(end_at)::timestamptz
        END
      );
  END IF;
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'champions_seasons'
      AND column_name = 'source_fetched_at'
      AND data_type = 'text'
  ) THEN
    ALTER TABLE champions_seasons
      ALTER COLUMN source_fetched_at TYPE TIMESTAMPTZ
      USING (
        CASE
          WHEN NULLIF(btrim(source_fetched_at), '') IS NULL THEN NULL
          ELSE btrim(source_fetched_at)::timestamptz
        END
      );
  END IF;
END $$;

-- 3. Drop redundant period_text column (derived dynamically in API service layer)
ALTER TABLE champions_regulations DROP COLUMN IF EXISTS period_text;
ALTER TABLE champions_seasons DROP COLUMN IF EXISTS period_text;

COMMIT;
