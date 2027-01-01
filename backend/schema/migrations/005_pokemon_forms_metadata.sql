-- ============================================================
-- Migration 005:
--   Add form-level metadata columns (category, height_m, weight_kg, introduced_generation)
--   to pokemon_forms while keeping pokemon.* columns intact for backward compatibility.
--   Backfills default forms from pokemon and unambiguous regional/mechanic forms'
--   introduced_generation from form_category.
--
-- Idempotent upgrade script for existing PostgreSQL 16+ instances.
-- Run with: psql "$DATABASE_URL" -f backend/schema/migrations/005_pokemon_forms_metadata.sql
-- ============================================================

BEGIN;

SET LOCAL TIME ZONE 'Asia/Shanghai';

ALTER TABLE pokemon_forms
  ADD COLUMN IF NOT EXISTS category TEXT,
  ADD COLUMN IF NOT EXISTS height_m DOUBLE PRECISION,
  ADD COLUMN IF NOT EXISTS weight_kg DOUBLE PRECISION,
  ADD COLUMN IF NOT EXISTS introduced_generation INTEGER;

COMMENT ON COLUMN pokemon_forms.category IS '形态分类（如火焰宝可梦；未单独区分时与默认形态一致）';
COMMENT ON COLUMN pokemon_forms.height_m IS '形态身高（单位：米）';
COMMENT ON COLUMN pokemon_forms.weight_kg IS '形态体重（单位：千克；超极巨化等未知体重为 NULL）';
COMMENT ON COLUMN pokemon_forms.introduced_generation IS '该形态初登场世代（1..N，99=Champions）';

-- 1. Backfill default forms from species-level pokemon metadata where currently NULL.
UPDATE pokemon_forms pf
SET
  category              = COALESCE(pf.category, p.category),
  height_m              = COALESCE(pf.height_m, p.height_m),
  weight_kg             = COALESCE(pf.weight_kg, p.weight_kg),
  introduced_generation = COALESCE(pf.introduced_generation, p.introduced_generation)
FROM pokemon p
WHERE pf.pokemon_id = p.id
  AND pf.is_default = 1;

-- 2. Backfill unambiguous form-level introduced_generation for regional/mechanic forms.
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

COMMIT;
