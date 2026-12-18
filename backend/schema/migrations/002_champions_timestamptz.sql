-- ============================================================
-- Migration 002: Champions timestamp upgrade, pure-ID association keys,
-- and required champions_seasons columns.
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


-- 4. Pure-ID keys for champions association tables
--    (former 003_champions_pure_id_keys.sql)
-- ── 1. champions_regulation_pokemon ──
DO $$
DECLARE
  c RECORD;
BEGIN
  -- Backfill missing form_id from default form
  UPDATE champions_regulation_pokemon crp
  SET form_id = pf.id
  FROM (
    SELECT DISTINCT ON (pokemon_id) pokemon_id, id
    FROM pokemon_forms
    ORDER BY pokemon_id, is_default DESC, id ASC
  ) pf
  WHERE crp.pokemon_id = pf.pokemon_id
    AND crp.form_id IS NULL;

  -- Remove rows that could not be linked to master tables
  DELETE FROM champions_regulation_pokemon
  WHERE pokemon_id IS NULL OR form_id IS NULL;

  -- Deduplicate by (regulation_id, form_id), keeping lowest sort_order then lowest id
  DELETE FROM champions_regulation_pokemon a
  USING (
    SELECT id,
           ROW_NUMBER() OVER (PARTITION BY regulation_id, form_id ORDER BY sort_order ASC, id ASC) AS rn
    FROM champions_regulation_pokemon
  ) d
  WHERE a.id = d.id AND d.rn > 1;

  -- Drop legacy unique constraints involving msp_code or name_zh
  FOR c IN
    SELECT con.conname
    FROM pg_constraint con
    JOIN pg_class rel ON rel.oid = con.conrelid
    JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
    WHERE nsp.nspname = current_schema()
      AND rel.relname = 'champions_regulation_pokemon'
      AND con.contype = 'u'
      AND pg_get_constraintdef(con.oid) ~ '(msp_code|name_zh)'
  LOOP
    EXECUTE format('ALTER TABLE champions_regulation_pokemon DROP CONSTRAINT %I', c.conname);
  END LOOP;

  ALTER TABLE champions_regulation_pokemon
    ALTER COLUMN pokemon_id SET NOT NULL,
    ALTER COLUMN form_id SET NOT NULL;

  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint con
    JOIN pg_class rel ON rel.oid = con.conrelid
    JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
    WHERE nsp.nspname = current_schema()
      AND rel.relname = 'champions_regulation_pokemon'
      AND con.contype = 'u'
      AND pg_get_constraintdef(con.oid) = 'UNIQUE (regulation_id, form_id)'
  ) THEN
    ALTER TABLE champions_regulation_pokemon
      ADD CONSTRAINT champions_regulation_pokemon_regulation_id_form_id_key
      UNIQUE (regulation_id, form_id);
  END IF;

  ALTER TABLE champions_regulation_pokemon
    DROP COLUMN IF EXISTS msp_code,
    DROP COLUMN IF EXISTS form_code,
    DROP COLUMN IF EXISTS name_zh;
END $$;

-- ── 2. champions_usage_pokemon (cascading child cleanup + daily history preservation) ──
DO $$
DECLARE
  c RECORD;
BEGIN
  -- Backfill missing form_id from default form
  UPDATE champions_usage_pokemon cup
  SET form_id = pf.id
  FROM (
    SELECT DISTINCT ON (pokemon_id) pokemon_id, id
    FROM pokemon_forms
    ORDER BY pokemon_id, is_default DESC, id ASC
  ) pf
  WHERE cup.pokemon_id = pf.pokemon_id
    AND cup.form_id IS NULL;

  -- Cascade-delete child rows of unlinked usage_pokemon rows
  CREATE TEMP TABLE _drop_unlinked_usage_pokemon (id INTEGER PRIMARY KEY) ON COMMIT DROP;
  INSERT INTO _drop_unlinked_usage_pokemon (id)
  SELECT id FROM champions_usage_pokemon WHERE pokemon_id IS NULL OR form_id IS NULL;

  DELETE FROM champions_usage_rank_daily WHERE usage_pokemon_id IN (SELECT id FROM _drop_unlinked_usage_pokemon);
  DELETE FROM champions_usage_moves      WHERE usage_pokemon_id IN (SELECT id FROM _drop_unlinked_usage_pokemon);
  DELETE FROM champions_usage_items      WHERE usage_pokemon_id IN (SELECT id FROM _drop_unlinked_usage_pokemon);
  DELETE FROM champions_usage_abilities  WHERE usage_pokemon_id IN (SELECT id FROM _drop_unlinked_usage_pokemon);
  DELETE FROM champions_usage_natures    WHERE usage_pokemon_id IN (SELECT id FROM _drop_unlinked_usage_pokemon);
  DELETE FROM champions_usage_partners   WHERE usage_pokemon_id IN (SELECT id FROM _drop_unlinked_usage_pokemon);
  DELETE FROM champions_usage_ev_spreads WHERE usage_pokemon_id IN (SELECT id FROM _drop_unlinked_usage_pokemon);
  DELETE FROM champions_usage_pokemon    WHERE id               IN (SELECT id FROM _drop_unlinked_usage_pokemon);

  -- Merge duplicate (season_id, format, event_id, form_id) rows while preserving daily rank history
  CREATE TEMP TABLE _dup_usage_pokemon_map (
    drop_id INTEGER PRIMARY KEY,
    keep_id INTEGER NOT NULL
  ) ON COMMIT DROP;

  INSERT INTO _dup_usage_pokemon_map (drop_id, keep_id)
  SELECT id AS drop_id, keep_id
  FROM (
    SELECT id,
           FIRST_VALUE(id) OVER (
             PARTITION BY season_id, format, event_id, form_id
             ORDER BY rank ASC, fetched_at DESC, id ASC
           ) AS keep_id,
           ROW_NUMBER() OVER (
             PARTITION BY season_id, format, event_id, form_id
             ORDER BY rank ASC, fetched_at DESC, id ASC
           ) AS rn
    FROM champions_usage_pokemon
  ) ranked
  WHERE rn > 1;

  -- Re-home daily rank snapshots onto keep_id without losing any non-overlapping dates
  INSERT INTO champions_usage_rank_daily (usage_pokemon_id, snapshot_date, rank, fetched_at)
  SELECT m.keep_id, d.snapshot_date, d.rank, d.fetched_at
  FROM champions_usage_rank_daily d
  JOIN _dup_usage_pokemon_map m ON m.drop_id = d.usage_pokemon_id
  ON CONFLICT (usage_pokemon_id, snapshot_date) DO NOTHING;

  DELETE FROM champions_usage_rank_daily WHERE usage_pokemon_id IN (SELECT drop_id FROM _dup_usage_pokemon_map);
  DELETE FROM champions_usage_moves      WHERE usage_pokemon_id IN (SELECT drop_id FROM _dup_usage_pokemon_map);
  DELETE FROM champions_usage_items      WHERE usage_pokemon_id IN (SELECT drop_id FROM _dup_usage_pokemon_map);
  DELETE FROM champions_usage_abilities  WHERE usage_pokemon_id IN (SELECT drop_id FROM _dup_usage_pokemon_map);
  DELETE FROM champions_usage_natures    WHERE usage_pokemon_id IN (SELECT drop_id FROM _dup_usage_pokemon_map);
  DELETE FROM champions_usage_partners   WHERE usage_pokemon_id IN (SELECT drop_id FROM _dup_usage_pokemon_map);
  DELETE FROM champions_usage_ev_spreads WHERE usage_pokemon_id IN (SELECT drop_id FROM _dup_usage_pokemon_map);
  DELETE FROM champions_usage_pokemon    WHERE id               IN (SELECT drop_id FROM _dup_usage_pokemon_map);

  -- Drop legacy unique constraint involving pokemon_slug
  FOR c IN
    SELECT con.conname
    FROM pg_constraint con
    JOIN pg_class rel ON rel.oid = con.conrelid
    JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
    WHERE nsp.nspname = current_schema()
      AND rel.relname = 'champions_usage_pokemon'
      AND con.contype = 'u'
      AND pg_get_constraintdef(con.oid) ~ 'pokemon_slug'
  LOOP
    EXECUTE format('ALTER TABLE champions_usage_pokemon DROP CONSTRAINT %I', c.conname);
  END LOOP;

  ALTER TABLE champions_usage_pokemon
    ALTER COLUMN pokemon_id SET NOT NULL,
    ALTER COLUMN form_id SET NOT NULL;

  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint con
    JOIN pg_class rel ON rel.oid = con.conrelid
    JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
    WHERE nsp.nspname = current_schema()
      AND rel.relname = 'champions_usage_pokemon'
      AND con.contype = 'u'
      AND pg_get_constraintdef(con.oid) = 'UNIQUE (season_id, format, event_id, form_id)'
  ) THEN
    ALTER TABLE champions_usage_pokemon
      ADD CONSTRAINT champions_usage_pokemon_season_format_event_form_key
      UNIQUE (season_id, format, event_id, form_id);
  END IF;

  ALTER TABLE champions_usage_pokemon
    DROP COLUMN IF EXISTS pokemon_slug;
END $$;

CREATE INDEX IF NOT EXISTS idx_usage_pokemon_fid ON champions_usage_pokemon(form_id);

-- ── 3. champions_usage_moves ──
DO $$
DECLARE
  c RECORD;
BEGIN
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'champions_usage_moves'
      AND column_name = 'move_name_zh'
  ) THEN
    UPDATE champions_usage_moves cum
    SET move_id = mv.id
    FROM moves mv
    WHERE cum.move_id IS NULL
      AND mv.name_zh = cum.move_name_zh;
  END IF;

  DELETE FROM champions_usage_moves WHERE move_id IS NULL;

  DELETE FROM champions_usage_moves a
  USING (
    SELECT id,
           ROW_NUMBER() OVER (PARTITION BY usage_pokemon_id, move_id ORDER BY rank ASC, percentage DESC, id ASC) AS rn
    FROM champions_usage_moves
  ) d
  WHERE a.id = d.id AND d.rn > 1;

  FOR c IN
    SELECT con.conname
    FROM pg_constraint con
    JOIN pg_class rel ON rel.oid = con.conrelid
    JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
    WHERE nsp.nspname = current_schema()
      AND rel.relname = 'champions_usage_moves'
      AND con.contype = 'u'
      AND pg_get_constraintdef(con.oid) ~ 'move_name_zh'
  LOOP
    EXECUTE format('ALTER TABLE champions_usage_moves DROP CONSTRAINT %I', c.conname);
  END LOOP;

  ALTER TABLE champions_usage_moves ALTER COLUMN move_id SET NOT NULL;

  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint con
    JOIN pg_class rel ON rel.oid = con.conrelid
    JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
    WHERE nsp.nspname = current_schema()
      AND rel.relname = 'champions_usage_moves'
      AND con.contype = 'u'
      AND pg_get_constraintdef(con.oid) = 'UNIQUE (usage_pokemon_id, move_id)'
  ) THEN
    ALTER TABLE champions_usage_moves
      ADD CONSTRAINT champions_usage_moves_usage_pokemon_id_move_id_key
      UNIQUE (usage_pokemon_id, move_id);
  END IF;

  ALTER TABLE champions_usage_moves DROP COLUMN IF EXISTS move_name_zh;
END $$;

-- ── 4. champions_usage_items ──
DO $$
DECLARE
  c RECORD;
BEGIN
  -- Backfill known pokechamdb Chinese alias mismatches before dropping unlinked rows
  -- (e.g. '诅咒之符' -> '咒术之符' / Spell Tag)
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'champions_usage_items'
      AND column_name = 'item_name_zh'
  ) THEN
    UPDATE champions_usage_items cui
    SET item_id = it.id
    FROM items it
    WHERE cui.item_id IS NULL
      AND it.name_zh = CASE cui.item_name_zh
        WHEN '诅咒之符' THEN '咒术之符'
        ELSE cui.item_name_zh
      END;
  END IF;

  DELETE FROM champions_usage_items WHERE item_id IS NULL;

  DELETE FROM champions_usage_items a
  USING (
    SELECT id,
           ROW_NUMBER() OVER (PARTITION BY usage_pokemon_id, item_id ORDER BY rank ASC, percentage DESC, id ASC) AS rn
    FROM champions_usage_items
  ) d
  WHERE a.id = d.id AND d.rn > 1;

  FOR c IN
    SELECT con.conname
    FROM pg_constraint con
    JOIN pg_class rel ON rel.oid = con.conrelid
    JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
    WHERE nsp.nspname = current_schema()
      AND rel.relname = 'champions_usage_items'
      AND con.contype = 'u'
      AND pg_get_constraintdef(con.oid) ~ 'item_name_zh'
  LOOP
    EXECUTE format('ALTER TABLE champions_usage_items DROP CONSTRAINT %I', c.conname);
  END LOOP;

  ALTER TABLE champions_usage_items ALTER COLUMN item_id SET NOT NULL;

  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint con
    JOIN pg_class rel ON rel.oid = con.conrelid
    JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
    WHERE nsp.nspname = current_schema()
      AND rel.relname = 'champions_usage_items'
      AND con.contype = 'u'
      AND pg_get_constraintdef(con.oid) = 'UNIQUE (usage_pokemon_id, item_id)'
  ) THEN
    ALTER TABLE champions_usage_items
      ADD CONSTRAINT champions_usage_items_usage_pokemon_id_item_id_key
      UNIQUE (usage_pokemon_id, item_id);
  END IF;

  ALTER TABLE champions_usage_items DROP COLUMN IF EXISTS item_name_zh;
END $$;

-- ── 5. champions_usage_abilities ──
DO $$
DECLARE
  c RECORD;
BEGIN
  -- Backfill known pokechamdb Chinese alias mismatches before dropping unlinked rows
  -- (e.g. '诅咒之躯' -> '咒术之躯' / Cursed Body, '引爆' -> '诱爆' / Aftermath)
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'champions_usage_abilities'
      AND column_name = 'ability_name_zh'
  ) THEN
    UPDATE champions_usage_abilities cua
    SET ability_id = ab.id
    FROM abilities ab
    WHERE cua.ability_id IS NULL
      AND ab.name_zh = CASE cua.ability_name_zh
        WHEN '诅咒之躯' THEN '咒术之躯'
        WHEN '引爆' THEN '诱爆'
        ELSE cua.ability_name_zh
      END;
  END IF;

  DELETE FROM champions_usage_abilities WHERE ability_id IS NULL;

  DELETE FROM champions_usage_abilities a
  USING (
    SELECT id,
           ROW_NUMBER() OVER (PARTITION BY usage_pokemon_id, ability_id ORDER BY rank ASC, percentage DESC, id ASC) AS rn
    FROM champions_usage_abilities
  ) d
  WHERE a.id = d.id AND d.rn > 1;

  FOR c IN
    SELECT con.conname
    FROM pg_constraint con
    JOIN pg_class rel ON rel.oid = con.conrelid
    JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
    WHERE nsp.nspname = current_schema()
      AND rel.relname = 'champions_usage_abilities'
      AND con.contype = 'u'
      AND pg_get_constraintdef(con.oid) ~ 'ability_name_zh'
  LOOP
    EXECUTE format('ALTER TABLE champions_usage_abilities DROP CONSTRAINT %I', c.conname);
  END LOOP;

  ALTER TABLE champions_usage_abilities ALTER COLUMN ability_id SET NOT NULL;

  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint con
    JOIN pg_class rel ON rel.oid = con.conrelid
    JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
    WHERE nsp.nspname = current_schema()
      AND rel.relname = 'champions_usage_abilities'
      AND con.contype = 'u'
      AND pg_get_constraintdef(con.oid) = 'UNIQUE (usage_pokemon_id, ability_id)'
  ) THEN
    ALTER TABLE champions_usage_abilities
      ADD CONSTRAINT champions_usage_abilities_usage_pokemon_id_ability_id_key
      UNIQUE (usage_pokemon_id, ability_id);
  END IF;

  ALTER TABLE champions_usage_abilities DROP COLUMN IF EXISTS ability_name_zh;
END $$;

-- ── 6. champions_usage_partners ──
DO $$
DECLARE
  c RECORD;
BEGIN
  -- Backfill missing partner_form_id from default form
  UPDATE champions_usage_partners cup
  SET partner_form_id = pf.id
  FROM (
    SELECT DISTINCT ON (pokemon_id) pokemon_id, id
    FROM pokemon_forms
    ORDER BY pokemon_id, is_default DESC, id ASC
  ) pf
  WHERE cup.partner_pokemon_id = pf.pokemon_id
    AND cup.partner_form_id IS NULL;

  DELETE FROM champions_usage_partners
  WHERE partner_pokemon_id IS NULL OR partner_form_id IS NULL;

  DELETE FROM champions_usage_partners a
  USING (
    SELECT id,
           ROW_NUMBER() OVER (PARTITION BY usage_pokemon_id, partner_form_id ORDER BY rank ASC, id ASC) AS rn
    FROM champions_usage_partners
  ) d
  WHERE a.id = d.id AND d.rn > 1;

  FOR c IN
    SELECT con.conname
    FROM pg_constraint con
    JOIN pg_class rel ON rel.oid = con.conrelid
    JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
    WHERE nsp.nspname = current_schema()
      AND rel.relname = 'champions_usage_partners'
      AND con.contype = 'u'
      AND pg_get_constraintdef(con.oid) ~ 'partner_slug'
  LOOP
    EXECUTE format('ALTER TABLE champions_usage_partners DROP CONSTRAINT %I', c.conname);
  END LOOP;

  ALTER TABLE champions_usage_partners
    ALTER COLUMN partner_pokemon_id SET NOT NULL,
    ALTER COLUMN partner_form_id SET NOT NULL;

  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint con
    JOIN pg_class rel ON rel.oid = con.conrelid
    JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
    WHERE nsp.nspname = current_schema()
      AND rel.relname = 'champions_usage_partners'
      AND con.contype = 'u'
      AND pg_get_constraintdef(con.oid) = 'UNIQUE (usage_pokemon_id, partner_form_id)'
  ) THEN
    ALTER TABLE champions_usage_partners
      ADD CONSTRAINT champions_usage_partners_usage_pokemon_id_partner_form_id_key
      UNIQUE (usage_pokemon_id, partner_form_id);
  END IF;

  ALTER TABLE champions_usage_partners DROP COLUMN IF EXISTS partner_slug;
END $$;



-- 5. champions_seasons required columns
--    regulation_id, start_at, end_at, source_url, source_fetched_at are NOT NULL.
--    source_title stays nullable. Rows that still have NULLs must be fixed first.
DO $$
DECLARE
  null_cols text[] := ARRAY[]::text[];
BEGIN
  IF EXISTS (SELECT 1 FROM champions_seasons WHERE regulation_id IS NULL) THEN
    null_cols := array_append(null_cols, 'regulation_id');
  END IF;
  IF EXISTS (SELECT 1 FROM champions_seasons WHERE start_at IS NULL) THEN
    null_cols := array_append(null_cols, 'start_at');
  END IF;
  IF EXISTS (SELECT 1 FROM champions_seasons WHERE end_at IS NULL) THEN
    null_cols := array_append(null_cols, 'end_at');
  END IF;
  IF EXISTS (SELECT 1 FROM champions_seasons WHERE source_url IS NULL OR btrim(source_url) = '') THEN
    null_cols := array_append(null_cols, 'source_url');
  END IF;
  IF EXISTS (SELECT 1 FROM champions_seasons WHERE source_fetched_at IS NULL) THEN
    null_cols := array_append(null_cols, 'source_fetched_at');
  END IF;
  IF array_length(null_cols, 1) IS NOT NULL THEN
    RAISE EXCEPTION 'champions_seasons has empty values in required columns: %', array_to_string(null_cols, ', ');
  END IF;

  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema() AND table_name = 'champions_seasons'
      AND column_name = 'regulation_id' AND is_nullable = 'YES'
  ) THEN
    ALTER TABLE champions_seasons ALTER COLUMN regulation_id SET NOT NULL;
  END IF;
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema() AND table_name = 'champions_seasons'
      AND column_name = 'start_at' AND is_nullable = 'YES'
  ) THEN
    ALTER TABLE champions_seasons ALTER COLUMN start_at SET NOT NULL;
  END IF;
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema() AND table_name = 'champions_seasons'
      AND column_name = 'end_at' AND is_nullable = 'YES'
  ) THEN
    ALTER TABLE champions_seasons ALTER COLUMN end_at SET NOT NULL;
  END IF;
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema() AND table_name = 'champions_seasons'
      AND column_name = 'source_url' AND is_nullable = 'YES'
  ) THEN
    ALTER TABLE champions_seasons ALTER COLUMN source_url SET NOT NULL;
  END IF;
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema() AND table_name = 'champions_seasons'
      AND column_name = 'source_fetched_at' AND is_nullable = 'YES'
  ) THEN
    ALTER TABLE champions_seasons ALTER COLUMN source_fetched_at SET NOT NULL;
  END IF;
END $$;

COMMIT;
