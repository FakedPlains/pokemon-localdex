-- ============================================================
-- Migration 003:
--   1. Unify pokemon_form_{stats,types,abilities} from (generation_start, generation_end)
--      to non-null (generation, game_version_code) effective-from + version-override keys.
--   2. Canonicalize game_version_code casing/aliases (matching utils.NormalizeGameVersionCode)
--      across all 4 *_generation_records, pokemon_form_{stats,types,abilities}, and pokemon_moves
--      (former 005), and enforce NOT NULL DEFAULT '' + composite UNIQUE on
--      ability_generation_records, item_generation_records, and field_effect_generation_records.
--   3. Add UNIQUE(name_zh) natural key on items.
--   4. Add nullable structured_data JSONB column to all four *_generation_records tables
--      for native table/stat-card/collapsible rendering on Web.
--   5. Add form-level metadata columns (category, height_m, weight_kg, introduced_generation)
--      to pokemon_forms, repair legacy boundary pokemon.introduced_generation (#1..#1025),
--      and backfill default forms + unambiguous regional/mechanic forms.
--   6. Refactor evolution_chains into a canonical, deduplicated species-evolution edge table
--      (former 004 / DATA-01: drop synthetic form-change & null-source rows, normalize default
--      form pointers to NULL, deduplicate edges, reassign canonical chain_id = MIN(pokemon_id)
--      and sort_order, enforce NOT NULL / no-self-loop CHECK / UNIQUE NULLS NOT DISTINCT).
--   7. Add comprehensive PostgreSQL COMMENT ON TABLE / COLUMN for all 34 tables.
--
-- Idempotent upgrade script for existing PostgreSQL 16+ instances.
-- Run with: psql "$DATABASE_URL" -f backend/schema/migrations/003_generation_version_and_comments.sql
-- ============================================================

BEGIN;

SET LOCAL TIME ZONE 'Asia/Shanghai';

-- ============================================================
-- 1. Normalize *_generation_records (canonical game_version_code + NOT NULL DEFAULT '' + composite UNIQUE)
-- ============================================================
CREATE OR REPLACE FUNCTION pg_temp.normalize_game_version_code(raw TEXT)
RETURNS TEXT
LANGUAGE SQL
IMMUTABLE
AS $$
  SELECT CASE LOWER(BTRIM(COALESCE(raw, '')))
    WHEN ''       THEN ''
    WHEN 'rg'     THEN 'RG'
    WHEN 'rbg'    THEN 'RG'
    WHEN 'rb'     THEN 'RB'
    WHEN 'b'      THEN 'B'
    WHEN 'y'      THEN 'Y'
    WHEN 'gs'     THEN 'GS'
    WHEN 'c'      THEN 'C'
    WHEN 'rs'     THEN 'RS'
    WHEN 'e'      THEN 'E'
    WHEN 'frlg'   THEN 'FRLG'
    WHEN 'dp'     THEN 'DP'
    WHEN 'pt'     THEN 'Pt'
    WHEN 'hgss'   THEN 'HGSS'
    WHEN 'bw'     THEN 'BW'
    WHEN 'b2w2'   THEN 'B2W2'
    WHEN 'xy'     THEN 'XY'
    WHEN 'oras'   THEN 'ORAS'
    WHEN 'sm'     THEN 'SM'
    WHEN 'usum'   THEN 'USUM'
    WHEN 'lple'   THEN 'LPLE'
    WHEN 'lgpe'   THEN 'LPLE'
    WHEN 'swsh'   THEN 'SWSH'
    WHEN 'swshe'  THEN 'SWSHE'
    WHEN 'bdsp'   THEN 'BDSP'
    WHEN 'la'     THEN 'LA'
    WHEN 'sv'     THEN 'SV'
    WHEN 'svt'    THEN 'SVT'
    WHEN 'sv-dlc' THEN 'SVT'
    WHEN 'za'     THEN 'ZA'
    WHEN 'champ'  THEN 'CHAMP'
    ELSE BTRIM(raw)
  END
$$;

DO $$
DECLARE
  con_name TEXT;
BEGIN
  -- 1.0 move_generation_records (canonicalize legacy lowercase/alias game_version_code)
  DELETE FROM move_generation_records
  WHERE id IN (
    SELECT id FROM (
      SELECT id,
             ROW_NUMBER() OVER (
               PARTITION BY move_id, generation, pg_temp.normalize_game_version_code(game_version_code)
               ORDER BY (CASE WHEN game_version_code = pg_temp.normalize_game_version_code(game_version_code) THEN 0 ELSE 1 END) ASC, id DESC
             ) AS rn
      FROM move_generation_records
    ) ranked
    WHERE rn > 1
  );
  UPDATE move_generation_records
  SET game_version_code = pg_temp.normalize_game_version_code(game_version_code)
  WHERE game_version_code IS DISTINCT FROM pg_temp.normalize_game_version_code(game_version_code);

  -- 1.1 ability_generation_records
  DELETE FROM ability_generation_records
  WHERE id IN (
    SELECT id FROM (
      SELECT id,
             ROW_NUMBER() OVER (
               PARTITION BY ability_id, generation, pg_temp.normalize_game_version_code(game_version_code)
               ORDER BY (CASE WHEN game_version_code = pg_temp.normalize_game_version_code(game_version_code) THEN 0 ELSE 1 END) ASC, id DESC
             ) AS rn
      FROM ability_generation_records
    ) ranked
    WHERE rn > 1
  );
  UPDATE ability_generation_records
  SET game_version_code = pg_temp.normalize_game_version_code(game_version_code)
  WHERE game_version_code IS DISTINCT FROM pg_temp.normalize_game_version_code(game_version_code);

  ALTER TABLE ability_generation_records
    ALTER COLUMN game_version_code SET DEFAULT '',
    ALTER COLUMN game_version_code SET NOT NULL;

  FOR con_name IN
    SELECT c.conname
    FROM pg_constraint c
    JOIN pg_class t ON t.oid = c.conrelid
    JOIN pg_namespace n ON n.oid = t.relnamespace
    WHERE n.nspname = current_schema()
      AND t.relname = 'ability_generation_records'
      AND c.contype = 'u'
  LOOP
    EXECUTE format('ALTER TABLE ability_generation_records DROP CONSTRAINT IF EXISTS %I', con_name);
  END LOOP;
  ALTER TABLE ability_generation_records
    ADD CONSTRAINT ability_generation_records_ability_id_generation_game_vers_key
    UNIQUE (ability_id, generation, game_version_code);

  -- 1.2 item_generation_records
  DELETE FROM item_generation_records
  WHERE id IN (
    SELECT id FROM (
      SELECT id,
             ROW_NUMBER() OVER (
               PARTITION BY item_id, generation, pg_temp.normalize_game_version_code(game_version_code)
               ORDER BY (CASE WHEN game_version_code = pg_temp.normalize_game_version_code(game_version_code) THEN 0 ELSE 1 END) ASC, id DESC
             ) AS rn
      FROM item_generation_records
    ) ranked
    WHERE rn > 1
  );
  UPDATE item_generation_records
  SET game_version_code = pg_temp.normalize_game_version_code(game_version_code)
  WHERE game_version_code IS DISTINCT FROM pg_temp.normalize_game_version_code(game_version_code);

  ALTER TABLE item_generation_records
    ALTER COLUMN game_version_code SET DEFAULT '',
    ALTER COLUMN game_version_code SET NOT NULL;

  FOR con_name IN
    SELECT c.conname
    FROM pg_constraint c
    JOIN pg_class t ON t.oid = c.conrelid
    JOIN pg_namespace n ON n.oid = t.relnamespace
    WHERE n.nspname = current_schema()
      AND t.relname = 'item_generation_records'
      AND c.contype = 'u'
  LOOP
    EXECUTE format('ALTER TABLE item_generation_records DROP CONSTRAINT IF EXISTS %I', con_name);
  END LOOP;
  ALTER TABLE item_generation_records
    ADD CONSTRAINT item_generation_records_item_id_generation_game_version_co_key
    UNIQUE (item_id, generation, game_version_code);

  -- 1.3 field_effect_generation_records
  DELETE FROM field_effect_generation_records
  WHERE id IN (
    SELECT id FROM (
      SELECT id,
             ROW_NUMBER() OVER (
               PARTITION BY field_effect_id, generation, pg_temp.normalize_game_version_code(game_version_code)
               ORDER BY (CASE WHEN game_version_code = pg_temp.normalize_game_version_code(game_version_code) THEN 0 ELSE 1 END) ASC, id DESC
             ) AS rn
      FROM field_effect_generation_records
    ) ranked
    WHERE rn > 1
  );
  UPDATE field_effect_generation_records
  SET game_version_code = pg_temp.normalize_game_version_code(game_version_code)
  WHERE game_version_code IS DISTINCT FROM pg_temp.normalize_game_version_code(game_version_code);

  ALTER TABLE field_effect_generation_records
    ALTER COLUMN game_version_code SET DEFAULT '',
    ALTER COLUMN game_version_code SET NOT NULL;

  DROP INDEX IF EXISTS uq_fegr_effect_gen_ver;
  FOR con_name IN
    SELECT c.conname
    FROM pg_constraint c
    JOIN pg_class t ON t.oid = c.conrelid
    JOIN pg_namespace n ON n.oid = t.relnamespace
    WHERE n.nspname = current_schema()
      AND t.relname = 'field_effect_generation_records'
      AND c.contype = 'u'
  LOOP
    EXECUTE format('ALTER TABLE field_effect_generation_records DROP CONSTRAINT IF EXISTS %I', con_name);
  END LOOP;
  ALTER TABLE field_effect_generation_records
    ADD CONSTRAINT field_effect_generation_records_field_effect_id_generation__key
    UNIQUE (field_effect_id, generation, game_version_code);
END $$;

-- ============================================================
-- 2. Add UNIQUE(name_zh) natural key on items (abort explicitly if duplicates exist)
-- ============================================================
DO $$
DECLARE
  dup_names TEXT;
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint c
    JOIN pg_class t ON t.oid = c.conrelid
    JOIN pg_namespace n ON n.oid = t.relnamespace
    WHERE n.nspname = current_schema()
      AND t.relname = 'items'
      AND c.contype = 'u'
      AND c.conname = 'items_name_zh_key'
  ) THEN
    SELECT string_agg(name_zh, ', ') INTO dup_names
    FROM (
      SELECT name_zh FROM items GROUP BY name_zh HAVING COUNT(*) > 1
    ) d;
    IF dup_names IS NOT NULL THEN
      RAISE EXCEPTION 'Cannot add UNIQUE(name_zh) on items; duplicate names found: %', dup_names;
    END IF;
    ALTER TABLE items ADD CONSTRAINT items_name_zh_key UNIQUE (name_zh);
  END IF;
END $$;

-- ============================================================
-- 3. Migrate pokemon_form_stats: (generation_start, generation_end) -> (generation, game_version_code)
-- ============================================================
DO $$
DECLARE
  con_name TEXT;
BEGIN
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'pokemon_form_stats'
      AND column_name = 'generation_start'
  ) THEN
    ALTER TABLE pokemon_form_stats
      ADD COLUMN IF NOT EXISTS generation INTEGER NOT NULL DEFAULT 0,
      ADD COLUMN IF NOT EXISTS game_version_code TEXT NOT NULL DEFAULT '';

    -- Promote open-ended current rows (generation_start IS NULL AND generation_end IS NULL)
    -- to max_closed_end + 1 when closed historical rows exist without a newer explicit open row,
    -- preventing historical generation_start >= 1 rows from shadowing current data via MAX(generation).
    WITH form_bounds AS (
      SELECT
        form_id,
        MAX(generation_end) FILTER (WHERE generation_end IS NOT NULL AND generation_end < 99) AS max_closed_end,
        MAX(generation_start) FILTER (WHERE generation_end IS NULL AND generation_start IS NOT NULL AND generation_start < 99) AS max_open_start
      FROM pokemon_form_stats
      GROUP BY form_id
    )
    UPDATE pokemon_form_stats t
    SET
      generation = CASE
        WHEN t.generation_start IS NOT NULL THEN t.generation_start
        WHEN t.generation_end IS NOT NULL THEN 0
        WHEN fb.max_closed_end IS NOT NULL
             AND (fb.max_open_start IS NULL OR fb.max_open_start <= fb.max_closed_end)
          THEN LEAST(fb.max_closed_end + 1, 98)
        ELSE 0
      END,
      game_version_code = ''
    FROM form_bounds fb
    WHERE fb.form_id = t.form_id;

    -- Deduplicate by (form_id, generation, game_version_code), preferring open-ended current rows then highest id.
    DELETE FROM pokemon_form_stats
    WHERE id IN (
      SELECT id FROM (
        SELECT id,
               ROW_NUMBER() OVER (
                 PARTITION BY form_id, generation, game_version_code
                 ORDER BY (CASE WHEN generation_end IS NULL THEN 0 ELSE 1 END) ASC, id DESC
               ) AS rn
        FROM pokemon_form_stats
      ) ranked
      WHERE rn > 1
    );

    FOR con_name IN
      SELECT c.conname
      FROM pg_constraint c
      JOIN pg_class t ON t.oid = c.conrelid
      JOIN pg_namespace n ON n.oid = t.relnamespace
      WHERE n.nspname = current_schema()
        AND t.relname = 'pokemon_form_stats'
        AND c.contype = 'u'
    LOOP
      EXECUTE format('ALTER TABLE pokemon_form_stats DROP CONSTRAINT IF EXISTS %I', con_name);
    END LOOP;

    ALTER TABLE pokemon_form_stats
      DROP COLUMN IF EXISTS generation_start,
      DROP COLUMN IF EXISTS generation_end;

    ALTER TABLE pokemon_form_stats
      ADD CONSTRAINT pokemon_form_stats_form_id_generation_game_version_code_key
      UNIQUE (form_id, generation, game_version_code);
  END IF;
END $$;
CREATE INDEX IF NOT EXISTS idx_form_stats_form_ver_gen ON pokemon_form_stats(form_id, game_version_code, generation);

-- ============================================================
-- 4. Migrate pokemon_form_types: (generation_start, generation_end) -> (generation, game_version_code)
-- ============================================================
DO $$
DECLARE
  con_name TEXT;
BEGIN
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'pokemon_form_types'
      AND column_name = 'generation_start'
  ) THEN
    ALTER TABLE pokemon_form_types
      ADD COLUMN IF NOT EXISTS generation INTEGER NOT NULL DEFAULT 0,
      ADD COLUMN IF NOT EXISTS game_version_code TEXT NOT NULL DEFAULT '';

    -- Promote open-ended current rows (generation_start IS NULL AND generation_end IS NULL)
    -- to max_closed_end + 1 when closed historical rows exist without a newer explicit open row,
    -- preventing historical generation_start >= 1 rows (e.g. Clefable Gen 1-5 Normal) from shadowing current types.
    WITH form_bounds AS (
      SELECT
        form_id,
        MAX(generation_end) FILTER (WHERE generation_end IS NOT NULL AND generation_end < 99) AS max_closed_end,
        MAX(generation_start) FILTER (WHERE generation_end IS NULL AND generation_start IS NOT NULL AND generation_start < 99) AS max_open_start
      FROM pokemon_form_types
      GROUP BY form_id
    )
    UPDATE pokemon_form_types t
    SET
      generation = CASE
        WHEN t.generation_start IS NOT NULL THEN t.generation_start
        WHEN t.generation_end IS NOT NULL THEN 0
        WHEN fb.max_closed_end IS NOT NULL
             AND (fb.max_open_start IS NULL OR fb.max_open_start <= fb.max_closed_end)
          THEN LEAST(fb.max_closed_end + 1, 98)
        ELSE 0
      END,
      game_version_code = ''
    FROM form_bounds fb
    WHERE fb.form_id = t.form_id;

    DELETE FROM pokemon_form_types
    WHERE id IN (
      SELECT id FROM (
        SELECT id,
               ROW_NUMBER() OVER (
                 PARTITION BY form_id, generation, game_version_code, slot
                 ORDER BY (CASE WHEN generation_end IS NULL THEN 0 ELSE 1 END) ASC, id DESC
               ) AS rn
        FROM pokemon_form_types
      ) ranked
      WHERE rn > 1
    );

    DROP INDEX IF EXISTS idx_form_types_current;
    FOR con_name IN
      SELECT c.conname
      FROM pg_constraint c
      JOIN pg_class t ON t.oid = c.conrelid
      JOIN pg_namespace n ON n.oid = t.relnamespace
      WHERE n.nspname = current_schema()
        AND t.relname = 'pokemon_form_types'
        AND c.contype = 'u'
    LOOP
      EXECUTE format('ALTER TABLE pokemon_form_types DROP CONSTRAINT IF EXISTS %I', con_name);
    END LOOP;

    ALTER TABLE pokemon_form_types
      DROP COLUMN IF EXISTS generation_start,
      DROP COLUMN IF EXISTS generation_end;

    ALTER TABLE pokemon_form_types
      ADD CONSTRAINT pokemon_form_types_form_id_generation_game_version_code_slo_key
      UNIQUE (form_id, generation, game_version_code, slot);
  END IF;
END $$;
CREATE INDEX IF NOT EXISTS idx_form_types_form_ver_gen ON pokemon_form_types(form_id, game_version_code, generation, slot);
CREATE INDEX IF NOT EXISTS idx_form_types_type_form ON pokemon_form_types(type_name, form_id);

-- ============================================================
-- 5. Migrate pokemon_form_abilities: (generation_start, generation_end) -> (generation, game_version_code)
-- ============================================================
DO $$
DECLARE
  con_name TEXT;
BEGIN
  IF EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = current_schema()
      AND table_name = 'pokemon_form_abilities'
      AND column_name = 'generation_start'
  ) THEN
    ALTER TABLE pokemon_form_abilities
      ADD COLUMN IF NOT EXISTS generation INTEGER NOT NULL DEFAULT 0,
      ADD COLUMN IF NOT EXISTS game_version_code TEXT NOT NULL DEFAULT '';

    -- Promote open-ended current rows (generation_start IS NULL AND generation_end IS NULL)
    -- to max_closed_end + 1 only when closed historical rows exist and no explicit newer open
    -- normal-ability row already supersedes them (preserving persistent hidden-ability rows).
    WITH form_bounds AS (
      SELECT
        form_id,
        MAX(generation_end) FILTER (WHERE generation_end IS NOT NULL AND generation_end < 99) AS max_closed_end,
        MAX(generation_start) FILTER (WHERE is_hidden = 0 AND generation_end IS NULL AND generation_start IS NOT NULL AND generation_start < 99) AS max_open_normal_start
      FROM pokemon_form_abilities
      GROUP BY form_id
    )
    UPDATE pokemon_form_abilities t
    SET
      generation = CASE
        WHEN t.generation_start IS NOT NULL THEN t.generation_start
        WHEN t.generation_end IS NOT NULL THEN 0
        WHEN fb.max_closed_end IS NOT NULL
             AND (fb.max_open_normal_start IS NULL OR fb.max_open_normal_start <= fb.max_closed_end)
          THEN LEAST(fb.max_closed_end + 1, 98)
        ELSE 0
      END,
      game_version_code = ''
    FROM form_bounds fb
    WHERE fb.form_id = t.form_id;

    -- Carry over persistent hidden abilities (generation_start IS NULL AND generation_end IS NULL)
    -- into any other mainline generation snapshot on the same form that lacks a hidden ability.
    INSERT INTO pokemon_form_abilities
      (form_id, ability_id, ability_name_zh, slot, is_hidden, generation, game_version_code)
    SELECT h.form_id,
           h.ability_id,
           h.ability_name_zh,
           COALESCE(g.max_slot, 0) + ROW_NUMBER() OVER (PARTITION BY h.form_id, g.gen ORDER BY h.slot, h.id),
           h.is_hidden,
           g.gen,
           ''
    FROM pokemon_form_abilities h
    JOIN (
      SELECT form_id, generation AS gen, MAX(slot) AS max_slot
      FROM pokemon_form_abilities
      WHERE game_version_code = ''
        AND generation < 99
      GROUP BY form_id, generation
    ) g ON g.form_id = h.form_id
    WHERE h.is_hidden = 1
      AND h.generation_start IS NULL
      AND h.generation_end IS NULL
      AND g.gen <> h.generation
      AND NOT EXISTS (
        SELECT 1 FROM pokemon_form_abilities existing
        WHERE existing.form_id = h.form_id
          AND existing.generation = g.gen
          AND existing.game_version_code = ''
          AND existing.is_hidden = 1
      );

    DELETE FROM pokemon_form_abilities
    WHERE id IN (
      SELECT id FROM (
        SELECT id,
               ROW_NUMBER() OVER (
                 PARTITION BY form_id, generation, game_version_code, slot
                 ORDER BY (CASE WHEN generation_end IS NULL THEN 0 ELSE 1 END) ASC, id DESC
               ) AS rn
        FROM pokemon_form_abilities
      ) ranked
      WHERE rn > 1
    );

    FOR con_name IN
      SELECT c.conname
      FROM pg_constraint c
      JOIN pg_class t ON t.oid = c.conrelid
      JOIN pg_namespace n ON n.oid = t.relnamespace
      WHERE n.nspname = current_schema()
        AND t.relname = 'pokemon_form_abilities'
        AND c.contype = 'u'
    LOOP
      EXECUTE format('ALTER TABLE pokemon_form_abilities DROP CONSTRAINT IF EXISTS %I', con_name);
    END LOOP;

    ALTER TABLE pokemon_form_abilities
      DROP COLUMN IF EXISTS generation_start,
      DROP COLUMN IF EXISTS generation_end;

    ALTER TABLE pokemon_form_abilities
      ADD CONSTRAINT pokemon_form_abilities_form_id_generation_game_version_co_key
      UNIQUE (form_id, generation, game_version_code, slot);
  END IF;
END $$;
CREATE INDEX IF NOT EXISTS idx_form_abilities_form_ver_gen ON pokemon_form_abilities(form_id, game_version_code, generation, slot);

-- ============================================================
-- 5.1 Add nullable structured_data JSONB to *_generation_records (idempotent)
-- ============================================================
ALTER TABLE move_generation_records
  ADD COLUMN IF NOT EXISTS structured_data JSONB;

ALTER TABLE ability_generation_records
  ADD COLUMN IF NOT EXISTS structured_data JSONB;

ALTER TABLE item_generation_records
  ADD COLUMN IF NOT EXISTS structured_data JSONB;

ALTER TABLE field_effect_generation_records
  ADD COLUMN IF NOT EXISTS structured_data JSONB;

-- ============================================================
-- 5.2 Add form-level metadata to pokemon_forms, repair legacy boundary
--     pokemon.introduced_generation (#1..#1025), and backfill forms (idempotent)
-- ============================================================
ALTER TABLE pokemon_forms
  ADD COLUMN IF NOT EXISTS category TEXT,
  ADD COLUMN IF NOT EXISTS height_m DOUBLE PRECISION,
  ADD COLUMN IF NOT EXISTS weight_kg DOUBLE PRECISION,
  ADD COLUMN IF NOT EXISTS introduced_generation INTEGER;

-- Repair legacy off-by-one boundary species introduced_generation (#1..#1025,
-- e.g. #903-#905 misclassified as Gen 9 by the retired Python crawler's +/-120 char window).
UPDATE pokemon
SET introduced_generation = CASE
  WHEN id <= 151 THEN 1
  WHEN id <= 251 THEN 2
  WHEN id <= 386 THEN 3
  WHEN id <= 493 THEN 4
  WHEN id <= 649 THEN 5
  WHEN id <= 721 THEN 6
  WHEN id <= 809 THEN 7
  WHEN id <= 905 THEN 8
  ELSE 9
END
WHERE id BETWEEN 1 AND 1025
  AND introduced_generation IS DISTINCT FROM (
    CASE
      WHEN id <= 151 THEN 1
      WHEN id <= 251 THEN 2
      WHEN id <= 386 THEN 3
      WHEN id <= 493 THEN 4
      WHEN id <= 649 THEN 5
      WHEN id <= 721 THEN 6
      WHEN id <= 809 THEN 7
      WHEN id <= 905 THEN 8
      ELSE 9
    END
  );

-- Backfill default forms from species-level pokemon metadata (always sync canonical introduced_generation).
UPDATE pokemon_forms pf
SET
  category              = COALESCE(pf.category, p.category),
  height_m              = COALESCE(pf.height_m, p.height_m),
  weight_kg             = COALESCE(pf.weight_kg, p.weight_kg),
  introduced_generation = COALESCE(p.introduced_generation, pf.introduced_generation)
FROM pokemon p
WHERE pf.pokemon_id = p.id
  AND pf.is_default = 1;

-- Backfill unambiguous form-level introduced_generation for regional/mechanic forms.
UPDATE pokemon_forms pf
SET introduced_generation = GREATEST(
  COALESCE(p.introduced_generation, 1),
  CASE pf.form_category
    WHEN 'primal'           THEN 6
    WHEN 'regional-alola'   THEN 7
    WHEN 'regional-galar'   THEN 8
    WHEN 'regional-hisui'   THEN 8
    WHEN 'gigantamax'       THEN 8
    WHEN 'regional-paldea'  THEN 9
    WHEN 'terastal'         THEN 9
    ELSE COALESCE(p.introduced_generation, 1)
  END
)
FROM pokemon p
WHERE pf.pokemon_id = p.id
  AND pf.is_default = 0
  AND pf.introduced_generation IS NULL
  AND pf.form_category IN (
    'primal', 'regional-alola', 'regional-galar', 'regional-hisui',
    'gigantamax', 'regional-paldea', 'terastal'
  );

-- ============================================================
-- 5.3 Canonicalize game_version_code on pokemon_form_{stats,types,abilities} and pokemon_moves
--     (former 005_normalize_game_version_codes.sql; runs unconditionally so instances that
--     already migrated off generation_start still canonicalize legacy aliases/casing)
-- ============================================================

-- pokemon_form_stats
DELETE FROM pokemon_form_stats
WHERE id IN (
  SELECT id FROM (
    SELECT id,
           ROW_NUMBER() OVER (
             PARTITION BY form_id, generation, pg_temp.normalize_game_version_code(game_version_code)
             ORDER BY (CASE WHEN game_version_code = pg_temp.normalize_game_version_code(game_version_code) THEN 0 ELSE 1 END) ASC, id DESC
           ) AS rn
    FROM pokemon_form_stats
  ) ranked
  WHERE rn > 1
);
UPDATE pokemon_form_stats
SET game_version_code = pg_temp.normalize_game_version_code(game_version_code)
WHERE game_version_code IS DISTINCT FROM pg_temp.normalize_game_version_code(game_version_code);

-- pokemon_form_types
DELETE FROM pokemon_form_types
WHERE id IN (
  SELECT id FROM (
    SELECT id,
           ROW_NUMBER() OVER (
             PARTITION BY form_id, generation, pg_temp.normalize_game_version_code(game_version_code), slot
             ORDER BY (CASE WHEN game_version_code = pg_temp.normalize_game_version_code(game_version_code) THEN 0 ELSE 1 END) ASC, id DESC
           ) AS rn
    FROM pokemon_form_types
  ) ranked
  WHERE rn > 1
);
UPDATE pokemon_form_types
SET game_version_code = pg_temp.normalize_game_version_code(game_version_code)
WHERE game_version_code IS DISTINCT FROM pg_temp.normalize_game_version_code(game_version_code);

-- pokemon_form_abilities
DELETE FROM pokemon_form_abilities
WHERE id IN (
  SELECT id FROM (
    SELECT id,
           ROW_NUMBER() OVER (
             PARTITION BY form_id, generation, pg_temp.normalize_game_version_code(game_version_code), slot
             ORDER BY (CASE WHEN game_version_code = pg_temp.normalize_game_version_code(game_version_code) THEN 0 ELSE 1 END) ASC, id DESC
           ) AS rn
    FROM pokemon_form_abilities
  ) ranked
  WHERE rn > 1
);
UPDATE pokemon_form_abilities
SET game_version_code = pg_temp.normalize_game_version_code(game_version_code)
WHERE game_version_code IS DISTINCT FROM pg_temp.normalize_game_version_code(game_version_code);

-- pokemon_moves (nullable game_version_code; keep NULL as NULL, canonicalize non-empty values)
DELETE FROM pokemon_moves
WHERE id IN (
  SELECT id FROM (
    SELECT id,
           ROW_NUMBER() OVER (
             PARTITION BY
               form_id,
               move_name_zh,
               generation,
               pg_temp.normalize_game_version_code(game_version_code),
               learn_method,
               COALESCE(level, -1),
               COALESCE(tm_number, '')
             ORDER BY (CASE WHEN COALESCE(game_version_code, '') = pg_temp.normalize_game_version_code(game_version_code) THEN 0 ELSE 1 END) ASC, id DESC
           ) AS rn
    FROM pokemon_moves
  ) ranked
  WHERE rn > 1
);
UPDATE pokemon_moves
SET game_version_code = NULLIF(pg_temp.normalize_game_version_code(game_version_code), '')
WHERE game_version_code IS NOT NULL
  AND game_version_code IS DISTINCT FROM NULLIF(pg_temp.normalize_game_version_code(game_version_code), '');

-- ============================================================
-- 5.4 Refactor evolution_chains into a canonical, deduplicated species-evolution edge table
--     (former 004_refactor_evolution_chains.sql / DATA-01)
-- ============================================================

-- 1. Drop synthetic form-change edges and legacy stage=0 root placeholder rows.
DELETE FROM evolution_chains
WHERE from_pokemon_id IS NULL
   OR from_pokemon_id = to_pokemon_id
   OR LOWER(COALESCE(evolution_method, '')) IN ('mega', 'gigantamax', 'primal', 'fusion', 'ultra-burst');

-- 2. Canonicalize default-form pointers to NULL so edges match service/frontend semantics.
UPDATE evolution_chains e
SET from_form_id = NULL
FROM pokemon_forms f
WHERE e.from_form_id = f.id
  AND f.is_default = 1;

UPDATE evolution_chains e
SET to_form_id = NULL
FROM pokemon_forms f
WHERE e.to_form_id = f.id
  AND f.is_default = 1;

-- 3. Deduplicate identical directed evolution edges across legacy per-species chains,
--    retaining the row with the richest condition/level/item/method metadata.
WITH ranked AS (
  SELECT
    id,
    ROW_NUMBER() OVER (
      PARTITION BY from_pokemon_id, COALESCE(from_form_id, 0), to_pokemon_id, COALESCE(to_form_id, 0)
      ORDER BY
        (CASE WHEN COALESCE(BTRIM(evolution_condition), '') <> '' THEN 1 ELSE 0 END) DESC,
        (CASE WHEN evolution_level IS NOT NULL THEN 1 ELSE 0 END) DESC,
        (CASE WHEN COALESCE(BTRIM(evolution_item), '') <> '' THEN 1 ELSE 0 END) DESC,
        (CASE WHEN COALESCE(BTRIM(evolution_method), '') NOT IN ('', 'other') THEN 1 ELSE 0 END) DESC,
        (CASE WHEN stage > 0 THEN 1 ELSE 0 END) DESC,
        id ASC
    ) AS rn
  FROM evolution_chains
)
DELETE FROM evolution_chains e
USING ranked r
WHERE e.id = r.id
  AND r.rn > 1;

-- 4. Reassign canonical chain_id = MIN(pokemon_id) per undirected connected component
--    and normalize deterministic sort_order within each family.
WITH RECURSIVE undirected(a, b) AS (
  SELECT from_pokemon_id, to_pokemon_id FROM evolution_chains
  UNION
  SELECT to_pokemon_id, from_pokemon_id FROM evolution_chains
),
reach(src, dst) AS (
  SELECT a, a FROM undirected
  UNION
  SELECT r.src, u.b
  FROM reach r
  JOIN undirected u ON u.a = r.dst
),
canonical_chain AS (
  SELECT src AS pokemon_id, MIN(dst) AS chain_id
  FROM reach
  GROUP BY src
)
UPDATE evolution_chains e
SET chain_id = c.chain_id
FROM canonical_chain c
WHERE e.from_pokemon_id = c.pokemon_id
  AND e.chain_id IS DISTINCT FROM c.chain_id;

WITH ordered AS (
  SELECT
    id,
    ROW_NUMBER() OVER (
      PARTITION BY chain_id
      ORDER BY
        stage ASC,
        from_pokemon_id ASC,
        COALESCE(from_form_id, 0) ASC,
        to_pokemon_id ASC,
        COALESCE(to_form_id, 0) ASC,
        id ASC
    ) AS new_sort_order
  FROM evolution_chains
)
UPDATE evolution_chains e
SET sort_order = o.new_sort_order
FROM ordered o
WHERE e.id = o.id
  AND e.sort_order IS DISTINCT FROM o.new_sort_order;

-- 5. Enforce schema constraints idempotently.
ALTER TABLE evolution_chains
  ALTER COLUMN from_pokemon_id SET NOT NULL;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint c
    JOIN pg_class t ON t.oid = c.conrelid
    JOIN pg_namespace n ON n.oid = t.relnamespace
    WHERE n.nspname = current_schema()
      AND t.relname = 'evolution_chains'
      AND c.conname = 'evolution_chains_no_self_loop'
  ) THEN
    ALTER TABLE evolution_chains
      ADD CONSTRAINT evolution_chains_no_self_loop
      CHECK (from_pokemon_id <> to_pokemon_id);
  END IF;

  IF NOT EXISTS (
    SELECT 1
    FROM pg_constraint c
    JOIN pg_class t ON t.oid = c.conrelid
    JOIN pg_namespace n ON n.oid = t.relnamespace
    WHERE n.nspname = current_schema()
      AND t.relname = 'evolution_chains'
      AND c.conname = 'evolution_chains_edge_uniq'
  ) THEN
    ALTER TABLE evolution_chains
      ADD CONSTRAINT evolution_chains_edge_uniq
      UNIQUE NULLS NOT DISTINCT (from_pokemon_id, from_form_id, to_pokemon_id, to_form_id);
  END IF;
END $$;

-- ============================================================
-- 6. Apply PostgreSQL COMMENT ON TABLE / COLUMN for all 34 tables (idempotent)
-- ============================================================

COMMENT ON TABLE pokemon IS '宝可梦物种主表（每物种 1 行，主键 id = 全国图鉴编号）';
COMMENT ON COLUMN pokemon.id IS '全国图鉴编号（显式写入，非自增，1..N）';
COMMENT ON COLUMN pokemon.name_zh IS '简体中文名称';
COMMENT ON COLUMN pokemon.name_ja IS '日文名称';
COMMENT ON COLUMN pokemon.name_en IS '英文名称';
COMMENT ON COLUMN pokemon.category IS '图鉴分类（如“鼠宝可梦”）';
COMMENT ON COLUMN pokemon.height_m IS '默认形态身高（单位：米）';
COMMENT ON COLUMN pokemon.weight_kg IS '默认形态体重（单位：千克）';
COMMENT ON COLUMN pokemon.introduced_generation IS '初登场世代（1..N，99=Champions）';
COMMENT ON COLUMN pokemon.source_url IS '来源 Wiki 页面 URL';
COMMENT ON COLUMN pokemon.source_title IS '来源 Wiki 页面标题';
COMMENT ON COLUMN pokemon.source_fetched_at IS '最近抓取时间（ISO8601 字符串）';

COMMENT ON TABLE moves IS '招式主表（主键 id = 官方招式编号；无编号招式 >= 10001；学习表占位招式 >= 900001）';
COMMENT ON COLUMN moves.id IS '招式主键（官方招式编号 1..N；超极巨等无编号招式 10001+；占位 900001+）';
COMMENT ON COLUMN moves.name_zh IS '简体中文招式名';
COMMENT ON COLUMN moves.name_ja IS '日文招式名';
COMMENT ON COLUMN moves.name_en IS '英文招式名（与 smogon-calc 对齐）';
COMMENT ON COLUMN moves.type_name IS '标准简体中文属性名（18 属性之一）';
COMMENT ON COLUMN moves.category IS '招式分类（物理 / 特殊 / 变化）';
COMMENT ON COLUMN moves.power IS '最新主系列基础威力（变化招式或不定威力为 NULL）';
COMMENT ON COLUMN moves.accuracy IS '最新主系列命中率（必中或变化自身为 NULL）';
COMMENT ON COLUMN moves.pp IS '最新主系列基础 PP';
COMMENT ON COLUMN moves.description IS '最新游戏内招式简述';
COMMENT ON COLUMN moves.effect_detail IS '招式附加效果详述（来自 Wiki 招式附加效果章节）';
COMMENT ON COLUMN moves.introduced_generation IS '初登场世代（1..N，99=Champions）';
COMMENT ON COLUMN moves.source_url IS '来源 Wiki 页面 URL';
COMMENT ON COLUMN moves.source_title IS '来源 Wiki 页面标题';
COMMENT ON COLUMN moves.source_fetched_at IS '最近抓取时间（ISO8601 字符串）';

COMMENT ON TABLE move_generation_records IS '招式跨世代/跨版本变更说明记录表';
COMMENT ON COLUMN move_generation_records.id IS '自增主键';
COMMENT ON COLUMN move_generation_records.move_id IS '关联招式 ID（逻辑 FK -> moves.id）';
COMMENT ON COLUMN move_generation_records.generation IS '变更所属世代（1..N，99=Champions）';
COMMENT ON COLUMN move_generation_records.game_version_code IS '游戏版本代码（空串表示整世代通用，如 SV/ZA/CHAMP）';
COMMENT ON COLUMN move_generation_records.description IS '该世代/版本的招式变更描述文本';
COMMENT ON COLUMN move_generation_records.notes IS '来源说明或补充备注';
COMMENT ON COLUMN move_generation_records.version_exclusive IS '是否仅限该版本生效（0=否，1=是）';
COMMENT ON COLUMN move_generation_records.structured_data IS '可选结构化变更内容块 JSON（表格/属性卡/折叠历史，纯文字记录为 NULL）';

COMMENT ON TABLE abilities IS '特性主表（主键 id = 官方特性编号；未公布编号的临时特性 >= 10001）';
COMMENT ON COLUMN abilities.id IS '特性主键（官方特性编号 1..N；临时未编号特性 >= 10001）';
COMMENT ON COLUMN abilities.name_zh IS '简体中文特性名';
COMMENT ON COLUMN abilities.name_ja IS '日文特性名';
COMMENT ON COLUMN abilities.name_en IS '英文特性名（与 smogon-calc 对齐）';
COMMENT ON COLUMN abilities.description IS '最新游戏内特性简述';
COMMENT ON COLUMN abilities.effect_detail IS '特性对战效果详述（来自 Wiki 特性效果章节）';
COMMENT ON COLUMN abilities.introduced_generation IS '初登场世代（3..N，99=Champions）';
COMMENT ON COLUMN abilities.source_url IS '来源 Wiki 页面 URL';
COMMENT ON COLUMN abilities.source_title IS '来源 Wiki 页面标题';
COMMENT ON COLUMN abilities.source_fetched_at IS '最近抓取时间（ISO8601 字符串）';

COMMENT ON TABLE ability_generation_records IS '特性跨世代/跨版本变更说明记录表';
COMMENT ON COLUMN ability_generation_records.id IS '自增主键';
COMMENT ON COLUMN ability_generation_records.ability_id IS '关联特性 ID（逻辑 FK -> abilities.id）';
COMMENT ON COLUMN ability_generation_records.generation IS '变更所属世代（3..N，99=Champions）';
COMMENT ON COLUMN ability_generation_records.game_version_code IS '游戏版本代码（空串表示整世代通用，如 SV/ZA/CHAMP）';
COMMENT ON COLUMN ability_generation_records.description IS '该世代/版本的特性变更描述文本';
COMMENT ON COLUMN ability_generation_records.notes IS '来源说明或补充备注';
COMMENT ON COLUMN ability_generation_records.version_exclusive IS '是否仅限该版本生效（0=否，1=是）';
COMMENT ON COLUMN ability_generation_records.structured_data IS '可选结构化变更内容块 JSON（表格/属性卡/折叠历史，纯文字记录为 NULL）';

COMMENT ON TABLE items IS '对战道具主表（携带物品、树果、超级石、Z纯晶等）';
COMMENT ON COLUMN items.id IS '自增主键';
COMMENT ON COLUMN items.name_zh IS '简体中文道具名（唯一自然键）';
COMMENT ON COLUMN items.name_ja IS '日文道具名';
COMMENT ON COLUMN items.name_en IS '英文道具名（与 smogon-calc 对齐）';
COMMENT ON COLUMN items.category IS '道具分类（携带物品 / 超级石 / 树果 / Z纯晶等）';
COMMENT ON COLUMN items.effect_summary IS '道具简要说明';
COMMENT ON COLUMN items.effect_detail IS '道具详细对战效果说明';
COMMENT ON COLUMN items.introduced_generation IS '初登场世代（1..N，99=Champions）';
COMMENT ON COLUMN items.image_url IS '道具图标原图 URL';
COMMENT ON COLUMN items.source_url IS '来源 Wiki 页面 URL';
COMMENT ON COLUMN items.source_title IS '来源 Wiki 页面标题';
COMMENT ON COLUMN items.source_fetched_at IS '最近抓取时间（ISO8601 字符串）';

COMMENT ON TABLE item_generation_records IS '道具跨世代/跨版本变更说明记录表';
COMMENT ON COLUMN item_generation_records.id IS '自增主键';
COMMENT ON COLUMN item_generation_records.item_id IS '关联道具 ID（逻辑 FK -> items.id）';
COMMENT ON COLUMN item_generation_records.generation IS '变更所属世代（1..N，99=Champions）';
COMMENT ON COLUMN item_generation_records.game_version_code IS '游戏版本代码（空串表示整世代通用，如 SV/ZA/CHAMP）';
COMMENT ON COLUMN item_generation_records.description IS '该世代/版本的道具变更描述文本';
COMMENT ON COLUMN item_generation_records.notes IS '来源说明或补充备注';
COMMENT ON COLUMN item_generation_records.version_exclusive IS '是否仅限该版本生效（0=否，1=是）';
COMMENT ON COLUMN item_generation_records.structured_data IS '可选结构化变更内容块 JSON（表格/属性卡/折叠历史，纯文字记录为 NULL）';

COMMENT ON TABLE pokemon_forms IS '宝可梦形态主表（形态优先核心锚点，每物种至少含 1 个 form_type=default 的默认形态）';
COMMENT ON COLUMN pokemon_forms.id IS '形态自增主键（全站 API/缓存首选形态标识 formId）';
COMMENT ON COLUMN pokemon_forms.pokemon_id IS '所属物种图鉴号（逻辑 FK -> pokemon.id）';
COMMENT ON COLUMN pokemon_forms.form_type IS '稳定形态标识符（如 default/mega/mega-x/alola/galar/hisui/paldea/gmax）';
COMMENT ON COLUMN pokemon_forms.form_category IS '形态大类（default/mega/gigantamax/primal/regional-alola/regional-galar/regional-hisui/regional-paldea/terastal/alternate）';
COMMENT ON COLUMN pokemon_forms.name_zh IS '规范简体中文全名（与 Champions 赛制名对齐）';
COMMENT ON COLUMN pokemon_forms.display_name_zh IS '前端详情展示短名';
COMMENT ON COLUMN pokemon_forms.name_en IS '英文形态名（与 @fakedplains/smogon-calc 物种键对齐）';
COMMENT ON COLUMN pokemon_forms.is_default IS '是否为该物种默认形态（1=是，0=否）';
COMMENT ON COLUMN pokemon_forms.sort_order IS '同物种内形态展示排序值（升序）';
COMMENT ON COLUMN pokemon_forms.required_item_id IS '触发该形态所需携带道具 ID（如超级石/朱红色宝珠，逻辑 FK -> items.id）';
COMMENT ON COLUMN pokemon_forms.category IS '形态分类（如火焰宝可梦；未单独区分时与默认形态一致）';
COMMENT ON COLUMN pokemon_forms.height_m IS '形态身高（单位：米）';
COMMENT ON COLUMN pokemon_forms.weight_kg IS '形态体重（单位：千克；超极巨化等未知体重为 NULL）';
COMMENT ON COLUMN pokemon_forms.introduced_generation IS '该形态初登场世代（1..N，99=Champions）';

COMMENT ON TABLE pokemon_form_stats IS '形态六维种族值快照表（生效起点 + 版本覆盖模型：同形态按 generation 升序生效，非空 game_version_code 或 generation=99 表示专属覆盖）';
COMMENT ON COLUMN pokemon_form_stats.id IS '自增主键';
COMMENT ON COLUMN pokemon_form_stats.form_id IS '关联形态 ID（逻辑 FK -> pokemon_forms.id）';
COMMENT ON COLUMN pokemon_form_stats.generation IS '生效起始世代（0=默认/初始基准，1..N=自第 N 世代起生效，99=Champions 专属覆盖）';
COMMENT ON COLUMN pokemon_form_stats.game_version_code IS '游戏版本覆盖代码（空串表示主系列跨版本通用，非空如 ZA/LA/CHAMP 表示仅该版本/规则覆盖）';
COMMENT ON COLUMN pokemon_form_stats.hp IS 'HP 种族值';
COMMENT ON COLUMN pokemon_form_stats.atk IS '攻击种族值';
COMMENT ON COLUMN pokemon_form_stats.def IS '防御种族值';
COMMENT ON COLUMN pokemon_form_stats.spa IS '特攻种族值';
COMMENT ON COLUMN pokemon_form_stats.spd IS '特防种族值';
COMMENT ON COLUMN pokemon_form_stats.spe IS '速度种族值';

COMMENT ON TABLE pokemon_form_types IS '形态属性快照表（生效起点 + 版本覆盖模型：每次变更按完整 slot 1..2 存储该世代/版本的属性组）';
COMMENT ON COLUMN pokemon_form_types.id IS '自增主键';
COMMENT ON COLUMN pokemon_form_types.form_id IS '关联形态 ID（逻辑 FK -> pokemon_forms.id）';
COMMENT ON COLUMN pokemon_form_types.type_name IS '标准简体中文属性名（18 属性之一）';
COMMENT ON COLUMN pokemon_form_types.slot IS '属性槽位（1=第一属性，2=第二属性）';
COMMENT ON COLUMN pokemon_form_types.generation IS '生效起始世代（0=默认/初始基准，1..N=自第 N 世代起生效，99=Champions 专属覆盖）';
COMMENT ON COLUMN pokemon_form_types.game_version_code IS '游戏版本覆盖代码（空串表示主系列跨版本通用，非空如 ZA/LA/CHAMP 表示仅该版本/规则覆盖）';

COMMENT ON TABLE pokemon_form_abilities IS '形态特性快照表（生效起点 + 版本覆盖模型：同世代/版本下按完整槽位存储普通与隐藏特性）';
COMMENT ON COLUMN pokemon_form_abilities.id IS '自增主键';
COMMENT ON COLUMN pokemon_form_abilities.form_id IS '关联形态 ID（逻辑 FK -> pokemon_forms.id）';
COMMENT ON COLUMN pokemon_form_abilities.ability_id IS '关联特性 ID（逻辑 FK -> abilities.id，未入库前可暂为空）';
COMMENT ON COLUMN pokemon_form_abilities.ability_name_zh IS '简体中文特性名（冗余保留，便于未匹配特性时回填）';
COMMENT ON COLUMN pokemon_form_abilities.slot IS '同世代/版本组内的特性槽位序号（从 1 递增）';
COMMENT ON COLUMN pokemon_form_abilities.is_hidden IS '是否为隐藏特性（0=普通特性，1=隐藏特性）';
COMMENT ON COLUMN pokemon_form_abilities.generation IS '生效起始世代（0=默认/初始基准，1..N=自第 N 世代起生效，99=Champions 专属覆盖）';
COMMENT ON COLUMN pokemon_form_abilities.game_version_code IS '游戏版本覆盖代码（空串表示主系列跨版本通用，非空如 ZA/LA/CHAMP 表示仅该版本/规则覆盖）';

COMMENT ON TABLE pokemon_form_images IS '形态图片资源表（每形态按 image_kind 存储原图 URL）';
COMMENT ON COLUMN pokemon_form_images.id IS '自增主键';
COMMENT ON COLUMN pokemon_form_images.form_id IS '关联形态 ID（逻辑 FK -> pokemon_forms.id）';
COMMENT ON COLUMN pokemon_form_images.image_kind IS '图片类型（official=官图 / shinyOfficial=异色官图 / sprite=点阵或小图 / shinySprite=异色小图）';
COMMENT ON COLUMN pokemon_form_images.url IS '规范化后的原图绝对 URL';
COMMENT ON COLUMN pokemon_form_images.alt IS '图片替代文本';

COMMENT ON TABLE evolution_chains IS '宝可梦纯物种进化链边表（每连通家族唯一规范 chain_id；形态变化查询时由 pokemon_forms 动态组装）';
COMMENT ON COLUMN evolution_chains.id IS '自增主键';
COMMENT ON COLUMN evolution_chains.chain_id IS '规范进化家族编号（该连通进化家族中最小的 pokemon_id）';
COMMENT ON COLUMN evolution_chains.from_pokemon_id IS '进化前物种 ID（逻辑 FK -> pokemon.id，非空且不等于 to_pokemon_id）';
COMMENT ON COLUMN evolution_chains.to_pokemon_id IS '进化后物种 ID（逻辑 FK -> pokemon.id）';
COMMENT ON COLUMN evolution_chains.from_form_id IS '进化前非默认形态 ID（逻辑 FK -> pokemon_forms.id，NULL 表示默认形态）';
COMMENT ON COLUMN evolution_chains.to_form_id IS '进化后非默认形态 ID（逻辑 FK -> pokemon_forms.id，NULL 表示默认形态）';
COMMENT ON COLUMN evolution_chains.stage IS '进化阶段（1=一阶进化，2=二阶进化；链首 stage=0 由查询层自动补齐）';
COMMENT ON COLUMN evolution_chains.sort_order IS '同家族展示排序值（升序）';
COMMENT ON COLUMN evolution_chains.evolution_method IS '进化方式分类（如 level-up/item/trade/friendship/other）';
COMMENT ON COLUMN evolution_chains.evolution_condition IS '进化条件描述文本';
COMMENT ON COLUMN evolution_chains.evolution_item IS '所需进化道具中文名';
COMMENT ON COLUMN evolution_chains.evolution_level IS '所需进化等级';
COMMENT ON COLUMN evolution_chains.notes IS '补充备注';

COMMENT ON TABLE pokemon_moves IS '宝可梦可学招式表（按形态 × 世代 × 版本 × 学习方式记录，非默认形态与默认形态一致时查询回退默认形态）';
COMMENT ON COLUMN pokemon_moves.id IS '自增主键';
COMMENT ON COLUMN pokemon_moves.pokemon_id IS '所属物种 ID（逻辑 FK -> pokemon.id）';
COMMENT ON COLUMN pokemon_moves.form_id IS '所属形态 ID（逻辑 FK -> pokemon_forms.id）';
COMMENT ON COLUMN pokemon_moves.move_id IS '关联招式 ID（逻辑 FK -> moves.id）';
COMMENT ON COLUMN pokemon_moves.move_name_zh IS '简体中文招式名（冗余保留用于去重与回退展示）';
COMMENT ON COLUMN pokemon_moves.generation IS '学习表所属世代（1..N，99=Champions）';
COMMENT ON COLUMN pokemon_moves.game_version_code IS '游戏版本代码（空或 NULL 表示该世代通用，如 SV/ZA/CHAMP）';
COMMENT ON COLUMN pokemon_moves.learn_method IS '学习方式（level-up/tm/hm/egg/tutor/evolution/pre-evolution/form-change/special-event）';
COMMENT ON COLUMN pokemon_moves.level IS '升级学习等级（0 或 1 表示进化/初始学会，非升级学习为 NULL）';
COMMENT ON COLUMN pokemon_moves.tm_number IS '招式学习器编号（如 TM024 / TR08）';
COMMENT ON COLUMN pokemon_moves.sort_order IS '同分组展示排序值（升序）';
COMMENT ON COLUMN pokemon_moves.notes IS '学习条件或备注说明';

COMMENT ON TABLE move_flags IS '招式机制标签表（接触/声音/拳类/啃咬/波动/切割/粉类等）';
COMMENT ON COLUMN move_flags.id IS '自增主键';
COMMENT ON COLUMN move_flags.move_id IS '关联招式 ID（逻辑 FK -> moves.id）';
COMMENT ON COLUMN move_flags.flag IS '标签整数枚举（对应 shared-types MOVE_FLAG）';

COMMENT ON TABLE ability_battle_effects IS '特性结构化对战效果与数值修正规则表（用于算伤拆解与后续规则引擎）';
COMMENT ON COLUMN ability_battle_effects.id IS '自增主键';
COMMENT ON COLUMN ability_battle_effects.ability_id IS '关联特性 ID（逻辑 FK -> abilities.id）';
COMMENT ON COLUMN ability_battle_effects.effect_type IS '效果类型整数枚举（对应 EFFECT_TYPE）';
COMMENT ON COLUMN ability_battle_effects.trigger IS '触发时机整数枚举（对应 TRIGGER）';
COMMENT ON COLUMN ability_battle_effects.target IS '作用目标整数枚举（对应 TARGET）';
COMMENT ON COLUMN ability_battle_effects.modifier_type IS '修正方式整数枚举（对应 MODIFIER_TYPE，1=倍率）';
COMMENT ON COLUMN ability_battle_effects.modifier_value IS '修正数值（如 1.3 / 1.5 / 0.5）';
COMMENT ON COLUMN ability_battle_effects.affected_stat IS '受影响能力项枚举（对应 BATTLE_STAT）';
COMMENT ON COLUMN ability_battle_effects.affected_type IS '受影响属性 ID（1..18）';
COMMENT ON COLUMN ability_battle_effects.affected_move_flag IS '受影响招式标签枚举（对应 MOVE_FLAG）';
COMMENT ON COLUMN ability_battle_effects.affected_move_category IS '受影响招式分类枚举（1=物理/2=特殊/3=变化）';
COMMENT ON COLUMN ability_battle_effects.params IS '扩展参数 JSON 字符串';
COMMENT ON COLUMN ability_battle_effects.generation_start IS '规则生效起始世代';
COMMENT ON COLUMN ability_battle_effects.generation_end IS '规则失效终止世代（NULL 表示至今有效）';
COMMENT ON COLUMN ability_battle_effects.priority IS '同特性多条规则排序优先级（升序优先）';
COMMENT ON COLUMN ability_battle_effects.note IS '人工/解析补充备注';

COMMENT ON TABLE item_battle_effects IS '道具结构化对战效果与数值修正规则表';
COMMENT ON COLUMN item_battle_effects.id IS '自增主键';
COMMENT ON COLUMN item_battle_effects.item_id IS '关联道具 ID（逻辑 FK -> items.id）';
COMMENT ON COLUMN item_battle_effects.effect_type IS '效果类型整数枚举（对应 EFFECT_TYPE）';
COMMENT ON COLUMN item_battle_effects.trigger IS '触发时机整数枚举（对应 TRIGGER）';
COMMENT ON COLUMN item_battle_effects.target IS '作用目标整数枚举（对应 TARGET）';
COMMENT ON COLUMN item_battle_effects.modifier_type IS '修正方式整数枚举（对应 MODIFIER_TYPE，1=倍率）';
COMMENT ON COLUMN item_battle_effects.modifier_value IS '修正数值（如 1.3 / 1.5 / 0.5）';
COMMENT ON COLUMN item_battle_effects.affected_stat IS '受影响能力项枚举（对应 BATTLE_STAT）';
COMMENT ON COLUMN item_battle_effects.affected_type IS '受影响属性 ID（1..18）';
COMMENT ON COLUMN item_battle_effects.affected_move_flag IS '受影响招式标签枚举（对应 MOVE_FLAG）';
COMMENT ON COLUMN item_battle_effects.affected_move_category IS '受影响招式分类枚举（1=物理/2=特殊/3=变化）';
COMMENT ON COLUMN item_battle_effects.params IS '扩展参数 JSON 字符串';
COMMENT ON COLUMN item_battle_effects.consumable IS '触发后是否消耗（0=否，1=是）';
COMMENT ON COLUMN item_battle_effects.species_restriction IS '限定生效宝可梦物种说明（无限制为 NULL）';
COMMENT ON COLUMN item_battle_effects.generation_start IS '规则生效起始世代';
COMMENT ON COLUMN item_battle_effects.generation_end IS '规则失效终止世代（NULL 表示至今有效）';
COMMENT ON COLUMN item_battle_effects.priority IS '同道具多条规则排序优先级（升序优先）';
COMMENT ON COLUMN item_battle_effects.note IS '人工/解析补充备注';

COMMENT ON TABLE move_battle_effects IS '招式结构化对战效果与追加效果规则表';
COMMENT ON COLUMN move_battle_effects.id IS '自增主键';
COMMENT ON COLUMN move_battle_effects.move_id IS '关联招式 ID（逻辑 FK -> moves.id）';
COMMENT ON COLUMN move_battle_effects.effect_type IS '效果类型整数枚举（对应 EFFECT_TYPE）';
COMMENT ON COLUMN move_battle_effects.trigger IS '触发时机整数枚举（默认 7=ON_ATTACK）';
COMMENT ON COLUMN move_battle_effects.target IS '作用目标整数枚举（默认 2=OPPONENT）';
COMMENT ON COLUMN move_battle_effects.modifier_type IS '修正方式整数枚举（对应 MODIFIER_TYPE）';
COMMENT ON COLUMN move_battle_effects.modifier_value IS '修正数值或概率';
COMMENT ON COLUMN move_battle_effects.affected_stat IS '受影响能力项枚举（对应 BATTLE_STAT）';
COMMENT ON COLUMN move_battle_effects.affected_type IS '受影响属性 ID（1..18）';
COMMENT ON COLUMN move_battle_effects.affected_move_flag IS '受影响招式标签枚举（对应 MOVE_FLAG）';
COMMENT ON COLUMN move_battle_effects.affected_move_category IS '受影响招式分类枚举（1=物理/2=特殊/3=变化）';
COMMENT ON COLUMN move_battle_effects.params IS '扩展参数 JSON 字符串';
COMMENT ON COLUMN move_battle_effects.generation_start IS '规则生效起始世代';
COMMENT ON COLUMN move_battle_effects.generation_end IS '规则失效终止世代（NULL 表示至今有效）';
COMMENT ON COLUMN move_battle_effects.priority IS '同招式多条规则排序优先级（升序优先）';
COMMENT ON COLUMN move_battle_effects.note IS '人工/解析补充备注';

COMMENT ON TABLE field_effects IS '场地与状态效果主表（天气、场地、异常状态、场侧状态、全场空间）';
COMMENT ON COLUMN field_effects.id IS '自增主键';
COMMENT ON COLUMN field_effects.kind IS '效果大类枚举（1=天气 / 2=场地 / 3=异常状态 / 4=场侧状态 / 5=全场状态）';
COMMENT ON COLUMN field_effects.key IS '稳定英文标识键（如 sun/rain/electric/stealth-rock/trick-room）';
COMMENT ON COLUMN field_effects.name_zh IS '简体中文名称';
COMMENT ON COLUMN field_effects.name_en IS '英文名称';
COMMENT ON COLUMN field_effects.name_ja IS '日文名称';
COMMENT ON COLUMN field_effects.description IS '效果概述';
COMMENT ON COLUMN field_effects.introduced_generation IS '初登场世代（1..N）';
COMMENT ON COLUMN field_effects.max_turns IS '默认持续回合数（无固定回合上限为 NULL）';
COMMENT ON COLUMN field_effects.max_layers IS '最大可叠加层数（如撒菱=3、毒菱=2，不可叠加为 NULL）';
COMMENT ON COLUMN field_effects.source_url IS '来源 Wiki 页面 URL';
COMMENT ON COLUMN field_effects.source_title IS '来源 Wiki 页面标题';
COMMENT ON COLUMN field_effects.source_fetched_at IS '最近抓取时间（ISO8601 字符串）';

COMMENT ON TABLE field_effect_modifiers IS '场地效果结构化数值修正明细表';
COMMENT ON COLUMN field_effect_modifiers.id IS '自增主键';
COMMENT ON COLUMN field_effect_modifiers.field_effect_id IS '关联场地效果 ID（逻辑 FK -> field_effects.id）';
COMMENT ON COLUMN field_effect_modifiers.effect_type IS '效果类型整数枚举（对应 EFFECT_TYPE）';
COMMENT ON COLUMN field_effect_modifiers.trigger IS '触发时机整数枚举（对应 TRIGGER）';
COMMENT ON COLUMN field_effect_modifiers.target IS '作用目标整数枚举（默认 7=FIELD）';
COMMENT ON COLUMN field_effect_modifiers.modifier_type IS '修正方式整数枚举（对应 MODIFIER_TYPE）';
COMMENT ON COLUMN field_effect_modifiers.modifier_value IS '修正数值（如 1.5 / 1.3 / 0.5）';
COMMENT ON COLUMN field_effect_modifiers.affected_stat IS '受影响能力项枚举（对应 BATTLE_STAT）';
COMMENT ON COLUMN field_effect_modifiers.affected_type IS '受影响属性 ID（1..18）';
COMMENT ON COLUMN field_effect_modifiers.affected_move_flag IS '受影响招式标签枚举（对应 MOVE_FLAG）';
COMMENT ON COLUMN field_effect_modifiers.affected_move_category IS '受影响招式分类枚举（1=物理/2=特殊/3=变化）';
COMMENT ON COLUMN field_effect_modifiers.condition_key IS '额外生效条件标识（如 grounded / ice_type）';
COMMENT ON COLUMN field_effect_modifiers.params IS '扩展参数 JSON 字符串';
COMMENT ON COLUMN field_effect_modifiers.generation_start IS '规则生效起始世代';
COMMENT ON COLUMN field_effect_modifiers.generation_end IS '规则失效终止世代（NULL 表示至今有效）';
COMMENT ON COLUMN field_effect_modifiers.priority IS '同效果多条修正的排序优先级（升序优先）';
COMMENT ON COLUMN field_effect_modifiers.note IS '补充备注';

COMMENT ON TABLE field_effect_generation_records IS '场地效果跨世代/跨版本变更说明记录表';
COMMENT ON COLUMN field_effect_generation_records.id IS '自增主键';
COMMENT ON COLUMN field_effect_generation_records.field_effect_id IS '关联场地效果 ID（逻辑 FK -> field_effects.id）';
COMMENT ON COLUMN field_effect_generation_records.generation IS '变更所属世代（1..N，99=Champions）';
COMMENT ON COLUMN field_effect_generation_records.game_version_code IS '游戏版本代码（空串表示整世代通用，如 SV/ZA/CHAMP）';
COMMENT ON COLUMN field_effect_generation_records.description IS '该世代/版本的变更描述文本';
COMMENT ON COLUMN field_effect_generation_records.notes IS '来源说明或补充备注';
COMMENT ON COLUMN field_effect_generation_records.version_exclusive IS '是否仅限该版本生效（0=否，1=是）';
COMMENT ON COLUMN field_effect_generation_records.structured_data IS '可选结构化变更内容块 JSON（表格/属性卡/折叠历史，纯文字记录为 NULL）';

COMMENT ON TABLE field_effect_sources IS '场地效果触发/维持/延长/移除来源关联表（多态关联特性/招式/道具）';
COMMENT ON COLUMN field_effect_sources.id IS '自增主键';
COMMENT ON COLUMN field_effect_sources.field_effect_id IS '关联场地效果 ID（逻辑 FK -> field_effects.id）';
COMMENT ON COLUMN field_effect_sources.source_type IS '来源实体类型枚举（1=特性 abilities / 2=招式 moves / 3=道具 items）';
COMMENT ON COLUMN field_effect_sources.source_id IS '来源实体主键 ID（按 source_type 逻辑 FK -> abilities/moves/items.id）';
COMMENT ON COLUMN field_effect_sources.trigger_method IS '作用方式枚举（如触发/延长/移除，对应 FIELD_EFFECT_SOURCE_TYPE）';
COMMENT ON COLUMN field_effect_sources.layers IS '一次施加的层数（不适用为 NULL）';
COMMENT ON COLUMN field_effect_sources.turns_override IS '覆盖默认持续回合数（如热岩延长至 8 回合）';
COMMENT ON COLUMN field_effect_sources.condition_key IS '额外触发条件标识';
COMMENT ON COLUMN field_effect_sources.probability IS '触发概率（0..1 或百分比，必触发为 NULL）';
COMMENT ON COLUMN field_effect_sources.generation_start IS '关联生效起始世代';
COMMENT ON COLUMN field_effect_sources.generation_end IS '关联失效终止世代（NULL 表示至今有效）';
COMMENT ON COLUMN field_effect_sources.note IS '补充备注';

COMMENT ON TABLE champions_regulations IS 'Pokémon Champions 赛制主表（如 M-A / M-B / M-C / M-D）';
COMMENT ON COLUMN champions_regulations.id IS '自增主键';
COMMENT ON COLUMN champions_regulations.regulation_code IS '赛制唯一代码（如 M-A / M-D）';
COMMENT ON COLUMN champions_regulations.name IS '赛制中文展示名（如“赛制M-D”）';
COMMENT ON COLUMN champions_regulations.start_at IS '赛制开始时间（TIMESTAMPTZ，Asia/Shanghai 默认 10:00:00）';
COMMENT ON COLUMN champions_regulations.end_at IS '赛制结束时间（TIMESTAMPTZ，Asia/Shanghai 默认 09:59:59 或 23:59:59）';
COMMENT ON COLUMN champions_regulations.special_feature IS '特别要素规则说明（如超级进化）';
COMMENT ON COLUMN champions_regulations.held_item_rule IS '持有物规则说明';
COMMENT ON COLUMN champions_regulations.battle_time IS '对战时间限制说明';
COMMENT ON COLUMN champions_regulations.source_url IS '来源 Wiki 页面 URL';
COMMENT ON COLUMN champions_regulations.source_title IS '来源 Wiki 页面标题';
COMMENT ON COLUMN champions_regulations.source_fetched_at IS '最近抓取时间（TIMESTAMPTZ）';

COMMENT ON TABLE champions_seasons IS 'Pokémon Champions 排位赛季主表（关联具体赛制与起止时间）';
COMMENT ON COLUMN champions_seasons.id IS '自增主键';
COMMENT ON COLUMN champions_seasons.season_code IS '赛季唯一代码（如 M-8 / M-9）';
COMMENT ON COLUMN champions_seasons.regulation_id IS '所属赛制 ID（逻辑 FK -> champions_regulations.id）';
COMMENT ON COLUMN champions_seasons.regulation_code IS '所属赛制代码冗余字段（便于快速展示）';
COMMENT ON COLUMN champions_seasons.start_at IS '赛季开始时间（TIMESTAMPTZ，Asia/Shanghai）';
COMMENT ON COLUMN champions_seasons.end_at IS '赛季结束时间（TIMESTAMPTZ，Asia/Shanghai）';
COMMENT ON COLUMN champions_seasons.source_url IS '来源 Wiki 页面 URL';
COMMENT ON COLUMN champions_seasons.source_title IS '来源 Wiki 页面标题';
COMMENT ON COLUMN champions_seasons.source_fetched_at IS '最近抓取时间（TIMESTAMPTZ）';

COMMENT ON TABLE champions_regulation_pokemon IS 'Champions 赛制可用宝可梦形态白名单表（纯 ID 关联）';
COMMENT ON COLUMN champions_regulation_pokemon.id IS '自增主键';
COMMENT ON COLUMN champions_regulation_pokemon.regulation_id IS '所属赛制 ID（逻辑 FK -> champions_regulations.id）';
COMMENT ON COLUMN champions_regulation_pokemon.pokemon_id IS '允许参赛物种 ID（逻辑 FK -> pokemon.id）';
COMMENT ON COLUMN champions_regulation_pokemon.form_id IS '允许参赛具体形态 ID（逻辑 FK -> pokemon_forms.id）';
COMMENT ON COLUMN champions_regulation_pokemon.sort_order IS '来源列表展示排序值（升序）';

COMMENT ON TABLE champions_regulation_items IS 'Champions 赛制可用对战道具白名单表（纯 ID 关联）';
COMMENT ON COLUMN champions_regulation_items.id IS '自增主键';
COMMENT ON COLUMN champions_regulation_items.regulation_id IS '所属赛制 ID（逻辑 FK -> champions_regulations.id）';
COMMENT ON COLUMN champions_regulation_items.item_id IS '允许携带道具 ID（逻辑 FK -> items.id）';
COMMENT ON COLUMN champions_regulation_items.sort_order IS '来源列表展示排序值（升序）';

COMMENT ON TABLE champions_usage_pokemon IS 'Champions 排位使用率主表（按赛季 × 单双打 × 赛事 × 形态记录最新排名，来源 pokechamdb.com）';
COMMENT ON COLUMN champions_usage_pokemon.id IS '自增主键（被每日排名及 6 张配招分布子表引用）';
COMMENT ON COLUMN champions_usage_pokemon.season_id IS '所属赛季 ID（逻辑 FK -> champions_seasons.id）';
COMMENT ON COLUMN champions_usage_pokemon.format IS '对战赛制（single=单打 / double=双打）';
COMMENT ON COLUMN champions_usage_pokemon.event_id IS '线上大赛标识（常规天梯为空串）';
COMMENT ON COLUMN champions_usage_pokemon.pokemon_id IS '物种 ID（逻辑 FK -> pokemon.id）';
COMMENT ON COLUMN champions_usage_pokemon.form_id IS '形态 ID（逻辑 FK -> pokemon_forms.id）';
COMMENT ON COLUMN champions_usage_pokemon.rank IS '当前使用率排名（1 起算）';
COMMENT ON COLUMN champions_usage_pokemon.fetched_at IS '最近同步时间（TIMESTAMPTZ）';

COMMENT ON TABLE champions_usage_rank_daily IS 'Champions 每日使用率排名历史窄表（支撑跨日/跨赛季排名趋势图）';
COMMENT ON COLUMN champions_usage_rank_daily.usage_pokemon_id IS '关联使用率主行 ID（逻辑 FK -> champions_usage_pokemon.id）';
COMMENT ON COLUMN champions_usage_rank_daily.snapshot_date IS '数据归属业务自然日（DATE，Asia/Shanghai，优先上游 updatedAt 日期，缺省 T-1）';
COMMENT ON COLUMN champions_usage_rank_daily.rank IS '当日使用率排名（1 起算）';
COMMENT ON COLUMN champions_usage_rank_daily.fetched_at IS '记录写入/更新时间（TIMESTAMPTZ）';

COMMENT ON TABLE champions_usage_moves IS 'Champions 使用率常用招式分布表（纯 ID）';
COMMENT ON COLUMN champions_usage_moves.id IS '自增主键';
COMMENT ON COLUMN champions_usage_moves.usage_pokemon_id IS '关联使用率主行 ID（逻辑 FK -> champions_usage_pokemon.id）';
COMMENT ON COLUMN champions_usage_moves.move_id IS '常用招式 ID（逻辑 FK -> moves.id）';
COMMENT ON COLUMN champions_usage_moves.rank IS '该宝可梦招式使用排名（1 起算）';
COMMENT ON COLUMN champions_usage_moves.percentage IS '招式采用率百分比（0..100）';

COMMENT ON TABLE champions_usage_items IS 'Champions 使用率常用携带道具分布表（纯 ID）';
COMMENT ON COLUMN champions_usage_items.id IS '自增主键';
COMMENT ON COLUMN champions_usage_items.usage_pokemon_id IS '关联使用率主行 ID（逻辑 FK -> champions_usage_pokemon.id）';
COMMENT ON COLUMN champions_usage_items.item_id IS '常用道具 ID（逻辑 FK -> items.id）';
COMMENT ON COLUMN champions_usage_items.rank IS '该宝可梦道具使用排名（1 起算）';
COMMENT ON COLUMN champions_usage_items.percentage IS '道具采用率百分比（0..100）';

COMMENT ON TABLE champions_usage_abilities IS 'Champions 使用率常用特性分布表（纯 ID）';
COMMENT ON COLUMN champions_usage_abilities.id IS '自增主键';
COMMENT ON COLUMN champions_usage_abilities.usage_pokemon_id IS '关联使用率主行 ID（逻辑 FK -> champions_usage_pokemon.id）';
COMMENT ON COLUMN champions_usage_abilities.ability_id IS '常用特性 ID（逻辑 FK -> abilities.id）';
COMMENT ON COLUMN champions_usage_abilities.rank IS '该宝可梦特性使用排名（1 起算）';
COMMENT ON COLUMN champions_usage_abilities.percentage IS '特性采用率百分比（0..100）';

COMMENT ON TABLE champions_usage_natures IS 'Champions 使用率常用性格分布表（纯 ID）';
COMMENT ON COLUMN champions_usage_natures.id IS '自增主键';
COMMENT ON COLUMN champions_usage_natures.usage_pokemon_id IS '关联使用率主行 ID（逻辑 FK -> champions_usage_pokemon.id）';
COMMENT ON COLUMN champions_usage_natures.nature_id IS '性格整数 ID（1..25，对应 NATURE_DEFS）';
COMMENT ON COLUMN champions_usage_natures.rank IS '该宝可梦性格使用排名（1 起算）';
COMMENT ON COLUMN champions_usage_natures.percentage IS '性格采用率百分比（0..100）';

COMMENT ON TABLE champions_usage_partners IS 'Champions 使用率常见队友形态排名表（纯 ID）';
COMMENT ON COLUMN champions_usage_partners.id IS '自增主键';
COMMENT ON COLUMN champions_usage_partners.usage_pokemon_id IS '关联使用率主行 ID（逻辑 FK -> champions_usage_pokemon.id）';
COMMENT ON COLUMN champions_usage_partners.partner_pokemon_id IS '队友物种 ID（逻辑 FK -> pokemon.id）';
COMMENT ON COLUMN champions_usage_partners.partner_form_id IS '队友形态 ID（逻辑 FK -> pokemon_forms.id）';
COMMENT ON COLUMN champions_usage_partners.rank IS '队友搭配排名（1 起算）';

COMMENT ON TABLE champions_usage_ev_spreads IS 'Champions 使用率常用能力点数（SP/EV）分配方案表';
COMMENT ON COLUMN champions_usage_ev_spreads.id IS '自增主键';
COMMENT ON COLUMN champions_usage_ev_spreads.usage_pokemon_id IS '关联使用率主行 ID（逻辑 FK -> champions_usage_pokemon.id）';
COMMENT ON COLUMN champions_usage_ev_spreads.rank IS '该分配方案使用排名（1 起算）';
COMMENT ON COLUMN champions_usage_ev_spreads.percentage IS '分配方案采用率百分比（0..100）';
COMMENT ON COLUMN champions_usage_ev_spreads.hp IS 'HP 投入值（Champions 为 SP 0..32）';
COMMENT ON COLUMN champions_usage_ev_spreads.atk IS '攻击投入值';
COMMENT ON COLUMN champions_usage_ev_spreads.def IS '防御投入值';
COMMENT ON COLUMN champions_usage_ev_spreads.sp_atk IS '特攻投入值';
COMMENT ON COLUMN champions_usage_ev_spreads.sp_def IS '特防投入值';
COMMENT ON COLUMN champions_usage_ev_spreads.speed IS '速度投入值';

COMMIT;
