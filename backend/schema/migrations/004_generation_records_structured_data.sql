-- ============================================================
-- Migration 004:
--   Add nullable structured_data JSONB column to all four *_generation_records tables
--   (moves, abilities, items, field_effects) so table-based and collapsible generation
--   changes (e.g. Legends: Arceus agile/strong style tables, Champions stat cards &
--   adjustment history) can be rendered with native tables/cards on Web while keeping
--   clean multi-line description text as fallback.
--
-- Idempotent upgrade script for existing PostgreSQL 16+ instances.
-- Run with: psql "$DATABASE_URL" -f backend/schema/migrations/004_generation_records_structured_data.sql
-- ============================================================

BEGIN;

SET LOCAL TIME ZONE 'Asia/Shanghai';

ALTER TABLE move_generation_records
  ADD COLUMN IF NOT EXISTS structured_data JSONB;
COMMENT ON COLUMN move_generation_records.structured_data IS '可选结构化变更内容块 JSON（表格/属性卡/折叠历史，纯文字记录为 NULL）';

ALTER TABLE ability_generation_records
  ADD COLUMN IF NOT EXISTS structured_data JSONB;
COMMENT ON COLUMN ability_generation_records.structured_data IS '可选结构化变更内容块 JSON（表格/属性卡/折叠历史，纯文字记录为 NULL）';

ALTER TABLE item_generation_records
  ADD COLUMN IF NOT EXISTS structured_data JSONB;
COMMENT ON COLUMN item_generation_records.structured_data IS '可选结构化变更内容块 JSON（表格/属性卡/折叠历史，纯文字记录为 NULL）';

ALTER TABLE field_effect_generation_records
  ADD COLUMN IF NOT EXISTS structured_data JSONB;
COMMENT ON COLUMN field_effect_generation_records.structured_data IS '可选结构化变更内容块 JSON（表格/属性卡/折叠历史，纯文字记录为 NULL）';

COMMIT;
