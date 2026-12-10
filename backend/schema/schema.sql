-- ============================================================
-- Pokemon LocalDex — SQLite Schema
-- 唯一 DDL 真实来源（Source of Truth）
-- 爬虫仅对已存在的表执行 DML（INSERT / UPDATE），不负责建表/删表/清表
-- 设计规范：
--   1. 采用逻辑外键（不在 DDL 中声明物理 FOREIGN KEY / ON DELETE 约束），
--      消除批量写入/导入开销与级联误删风险；所有关联列均保留索引并标注 `-- FK -> ...`，
--      引用完整性由 store 测试层 `TestLogicalForeignKeyIntegrity` 巡检保障。
--   2. SQLite 语法不支持在 CREATE TABLE 括号内声明普通索引或表达式唯一索引，
--      因此将每张表的 CREATE INDEX 紧贴其建表语句之后维护。
-- ============================================================

-- ============================================================
-- 基础主表（id 由官方编号显式写入，非自增）
-- ============================================================

-- 宝可梦主表（id = 全国图鉴号 1..N）
CREATE TABLE IF NOT EXISTS pokemon (
  id INTEGER PRIMARY KEY,
  name_zh TEXT NOT NULL,
  name_ja TEXT,
  name_en TEXT,
  category TEXT,
  height_m REAL,
  weight_kg REAL,
  introduced_generation INTEGER,
  source_url TEXT,
  source_title TEXT,
  source_fetched_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_pokemon_name ON pokemon(name_zh);
CREATE INDEX IF NOT EXISTS idx_pokemon_introduced_generation ON pokemon(introduced_generation);

-- 招式表（id = 官方招式编号 1..920；无编号超极巨招式固定号段 10001..10033；占位号段 >= 900001）
CREATE TABLE IF NOT EXISTS moves (
  id INTEGER PRIMARY KEY,
  name_zh TEXT NOT NULL,
  name_ja TEXT,
  name_en TEXT,
  type_name TEXT,
  category TEXT,
  power INTEGER,
  accuracy INTEGER,
  pp INTEGER,
  description TEXT,
  effect_detail TEXT,
  introduced_generation INTEGER,
  source_url TEXT,
  source_title TEXT,
  source_fetched_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_moves_name_zh ON moves(name_zh);
CREATE INDEX IF NOT EXISTS idx_moves_type ON moves(type_name);

CREATE TABLE IF NOT EXISTS move_generation_records (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  move_id INTEGER NOT NULL, -- FK -> moves(id)
  generation INTEGER NOT NULL,
  game_version_code TEXT NOT NULL DEFAULT '',
  description TEXT,
  notes TEXT,
  version_exclusive INTEGER NOT NULL DEFAULT 0,
  UNIQUE (move_id, generation, game_version_code)
);

-- 特性表（id = 官方特性编号 1..N；未公布编号临时号段 >= 10001）
CREATE TABLE IF NOT EXISTS abilities (
  id INTEGER PRIMARY KEY,
  name_zh TEXT NOT NULL,
  name_ja TEXT,
  name_en TEXT,
  description TEXT,
  effect_detail TEXT,
  introduced_generation INTEGER,
  source_url TEXT,
  source_title TEXT,
  source_fetched_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_abilities_name ON abilities(name_zh);

CREATE TABLE IF NOT EXISTS ability_generation_records (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ability_id INTEGER NOT NULL, -- FK -> abilities(id)
  generation INTEGER NOT NULL,
  game_version_code TEXT,
  description TEXT,
  notes TEXT,
  version_exclusive INTEGER NOT NULL DEFAULT 0,
  UNIQUE (ability_id, generation)
);

-- 道具表
CREATE TABLE IF NOT EXISTS items (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name_zh TEXT NOT NULL,
  name_ja TEXT,
  name_en TEXT,
  category TEXT,
  effect_summary TEXT,
  effect_detail TEXT,
  introduced_generation INTEGER,
  image_url TEXT,
  source_url TEXT,
  source_title TEXT,
  source_fetched_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_items_name_zh ON items(name_zh);
CREATE INDEX IF NOT EXISTS idx_items_category ON items(category);

CREATE TABLE IF NOT EXISTS item_generation_records (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  item_id INTEGER NOT NULL, -- FK -> items(id)
  generation INTEGER NOT NULL,
  game_version_code TEXT,
  description TEXT,
  notes TEXT,
  version_exclusive INTEGER NOT NULL DEFAULT 0,
  UNIQUE (item_id, generation)
);

-- ============================================================
-- 宝可梦形态（核心：形态优先架构）
-- ============================================================
CREATE TABLE IF NOT EXISTS pokemon_forms (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  pokemon_id INTEGER NOT NULL, -- FK -> pokemon(id)
  form_type TEXT NOT NULL,
  form_category TEXT NOT NULL DEFAULT 'default',
  name_zh TEXT NOT NULL,
  display_name_zh TEXT,
  name_en TEXT,
  is_default INTEGER NOT NULL DEFAULT 0,
  sort_order INTEGER NOT NULL DEFAULT 0,
  required_item_id INTEGER, -- FK -> items(id)
  UNIQUE (pokemon_id, form_type)
);
CREATE INDEX IF NOT EXISTS idx_forms_pokemon ON pokemon_forms(pokemon_id);
CREATE INDEX IF NOT EXISTS idx_forms_default ON pokemon_forms(pokemon_id, is_default);

CREATE TABLE IF NOT EXISTS pokemon_form_stats (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  form_id INTEGER NOT NULL, -- FK -> pokemon_forms(id)
  generation_start INTEGER,
  generation_end INTEGER,
  hp INTEGER NOT NULL,
  atk INTEGER NOT NULL,
  def INTEGER NOT NULL,
  spa INTEGER NOT NULL,
  spd INTEGER NOT NULL,
  spe INTEGER NOT NULL,
  UNIQUE (form_id, generation_start)
);
CREATE INDEX IF NOT EXISTS idx_form_stats_form ON pokemon_form_stats(form_id);

CREATE TABLE IF NOT EXISTS pokemon_form_types (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  form_id INTEGER NOT NULL, -- FK -> pokemon_forms(id)
  type_name TEXT NOT NULL,
  slot INTEGER NOT NULL,
  generation_start INTEGER,
  generation_end INTEGER,
  UNIQUE (form_id, slot, generation_start)
);
CREATE INDEX IF NOT EXISTS idx_form_types_form ON pokemon_form_types(form_id);
CREATE INDEX IF NOT EXISTS idx_form_types_current ON pokemon_form_types(form_id, generation_end, slot);

CREATE TABLE IF NOT EXISTS pokemon_form_abilities (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  form_id INTEGER NOT NULL, -- FK -> pokemon_forms(id)
  ability_id INTEGER, -- FK -> abilities(id)
  ability_name_zh TEXT NOT NULL,
  slot INTEGER NOT NULL,
  is_hidden INTEGER NOT NULL DEFAULT 0,
  generation_start INTEGER,
  generation_end INTEGER,
  UNIQUE (form_id, slot, generation_start)
);
CREATE INDEX IF NOT EXISTS idx_form_abilities_form ON pokemon_form_abilities(form_id);
CREATE INDEX IF NOT EXISTS idx_form_abilities_ability ON pokemon_form_abilities(ability_id, form_id);

CREATE TABLE IF NOT EXISTS pokemon_form_images (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  form_id INTEGER NOT NULL, -- FK -> pokemon_forms(id)
  image_kind TEXT NOT NULL,
  url TEXT NOT NULL,
  alt TEXT,
  UNIQUE (form_id, image_kind)
);
CREATE INDEX IF NOT EXISTS idx_form_images_form ON pokemon_form_images(form_id);
CREATE INDEX IF NOT EXISTS idx_form_images_kind ON pokemon_form_images(form_id, image_kind);

-- ============================================================
-- 进化链（含进化条件）
-- ============================================================
CREATE TABLE IF NOT EXISTS evolution_chains (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  chain_id INTEGER NOT NULL,
  from_pokemon_id INTEGER, -- FK -> pokemon(id)
  to_pokemon_id INTEGER NOT NULL, -- FK -> pokemon(id)
  from_form_id INTEGER, -- FK -> pokemon_forms(id)
  to_form_id INTEGER, -- FK -> pokemon_forms(id)
  stage INTEGER NOT NULL DEFAULT 0,
  sort_order INTEGER NOT NULL DEFAULT 0,
  evolution_method TEXT,
  evolution_condition TEXT,
  evolution_item TEXT,
  evolution_level INTEGER,
  notes TEXT
);
CREATE INDEX IF NOT EXISTS idx_evo_chain ON evolution_chains(chain_id);
CREATE INDEX IF NOT EXISTS idx_evo_to ON evolution_chains(to_pokemon_id);
CREATE INDEX IF NOT EXISTS idx_evo_from ON evolution_chains(from_pokemon_id);

-- ============================================================
-- 宝可梦可学招式
-- ============================================================
CREATE TABLE IF NOT EXISTS pokemon_moves (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  pokemon_id INTEGER NOT NULL, -- FK -> pokemon(id)
  form_id INTEGER NOT NULL, -- FK -> pokemon_forms(id)
  move_id INTEGER, -- FK -> moves(id)
  move_name_zh TEXT NOT NULL,
  generation INTEGER NOT NULL,
  game_version_code TEXT,
  learn_method TEXT NOT NULL,
  level INTEGER,
  tm_number TEXT,
  sort_order INTEGER NOT NULL DEFAULT 0,
  notes TEXT
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_pokemon_moves ON pokemon_moves(
  form_id,
  move_name_zh,
  generation,
  COALESCE(game_version_code, ''),
  learn_method,
  COALESCE(level, -1),
  COALESCE(tm_number, '')
);
CREATE INDEX IF NOT EXISTS idx_pokemon_moves_lookup ON pokemon_moves(pokemon_id, generation, form_id, game_version_code, learn_method, sort_order);
CREATE INDEX IF NOT EXISTS idx_pokemon_moves_form_gen ON pokemon_moves(form_id, generation);
CREATE INDEX IF NOT EXISTS idx_pokemon_moves_move ON pokemon_moves(move_id);

-- ============================================================
-- 战斗效果结构化数据
-- 所有枚举字段存储整数，映射见 frontend/shared-types/src/battle-effects.ts
-- ============================================================
CREATE TABLE IF NOT EXISTS move_flags (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  move_id INTEGER NOT NULL, -- FK -> moves(id)
  flag INTEGER NOT NULL,
  UNIQUE (move_id, flag)
);
CREATE INDEX IF NOT EXISTS idx_move_flags_move ON move_flags(move_id);
CREATE INDEX IF NOT EXISTS idx_move_flags_flag ON move_flags(flag);

CREATE TABLE IF NOT EXISTS ability_battle_effects (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ability_id INTEGER NOT NULL, -- FK -> abilities(id)
  effect_type INTEGER NOT NULL,
  trigger INTEGER NOT NULL DEFAULT 1,
  target INTEGER NOT NULL DEFAULT 1,
  modifier_type INTEGER NOT NULL,
  modifier_value REAL,
  affected_stat INTEGER,
  affected_type INTEGER,
  affected_move_flag INTEGER,
  affected_move_category INTEGER,
  params TEXT,
  generation_start INTEGER NOT NULL DEFAULT 1,
  generation_end INTEGER,
  priority INTEGER NOT NULL DEFAULT 0,
  note TEXT
);
CREATE INDEX IF NOT EXISTS idx_abe_ability ON ability_battle_effects(ability_id);
CREATE INDEX IF NOT EXISTS idx_abe_effect_type ON ability_battle_effects(effect_type);
CREATE INDEX IF NOT EXISTS idx_abe_trigger ON ability_battle_effects(trigger);

CREATE TABLE IF NOT EXISTS item_battle_effects (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  item_id INTEGER NOT NULL, -- FK -> items(id)
  effect_type INTEGER NOT NULL,
  trigger INTEGER NOT NULL DEFAULT 1,
  target INTEGER NOT NULL DEFAULT 1,
  modifier_type INTEGER NOT NULL,
  modifier_value REAL,
  affected_stat INTEGER,
  affected_type INTEGER,
  affected_move_flag INTEGER,
  affected_move_category INTEGER,
  params TEXT,
  consumable INTEGER NOT NULL DEFAULT 0,
  species_restriction TEXT,
  generation_start INTEGER NOT NULL DEFAULT 1,
  generation_end INTEGER,
  priority INTEGER NOT NULL DEFAULT 0,
  note TEXT
);
CREATE INDEX IF NOT EXISTS idx_ibe_item ON item_battle_effects(item_id);
CREATE INDEX IF NOT EXISTS idx_ibe_effect_type ON item_battle_effects(effect_type);

CREATE TABLE IF NOT EXISTS move_battle_effects (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  move_id INTEGER NOT NULL, -- FK -> moves(id)
  effect_type INTEGER NOT NULL,
  trigger INTEGER NOT NULL DEFAULT 7,
  target INTEGER NOT NULL DEFAULT 2,
  modifier_type INTEGER NOT NULL,
  modifier_value REAL,
  affected_stat INTEGER,
  affected_type INTEGER,
  affected_move_flag INTEGER,
  affected_move_category INTEGER,
  params TEXT,
  generation_start INTEGER NOT NULL DEFAULT 1,
  generation_end INTEGER,
  priority INTEGER NOT NULL DEFAULT 0,
  note TEXT
);
CREATE INDEX IF NOT EXISTS idx_mbe_move ON move_battle_effects(move_id);
CREATE INDEX IF NOT EXISTS idx_mbe_effect_type ON move_battle_effects(effect_type);

-- ============================================================
-- 场地效果（天气、场地、异常状态等）
-- field_effect_kind: 1=weather, 2=terrain, 3=status, 4=side, 5=field
-- ============================================================
CREATE TABLE IF NOT EXISTS field_effects (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind INTEGER NOT NULL,
  key TEXT NOT NULL,
  name_zh TEXT NOT NULL,
  name_en TEXT,
  name_ja TEXT,
  description TEXT,
  introduced_generation INTEGER,
  max_turns INTEGER,
  max_layers INTEGER,
  source_url TEXT,
  source_title TEXT,
  source_fetched_at TEXT,
  UNIQUE (kind, key)
);
CREATE INDEX IF NOT EXISTS idx_fe_kind ON field_effects(kind);
CREATE INDEX IF NOT EXISTS idx_fe_key ON field_effects(key);
CREATE INDEX IF NOT EXISTS idx_fe_name_zh ON field_effects(name_zh);

CREATE TABLE IF NOT EXISTS field_effect_modifiers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  field_effect_id INTEGER NOT NULL, -- FK -> field_effects(id)
  effect_type INTEGER NOT NULL,
  trigger INTEGER NOT NULL DEFAULT 1,
  target INTEGER NOT NULL DEFAULT 7,
  modifier_type INTEGER NOT NULL,
  modifier_value REAL,
  affected_stat INTEGER,
  affected_type INTEGER,
  affected_move_flag INTEGER,
  affected_move_category INTEGER,
  condition_key TEXT,
  params TEXT,
  generation_start INTEGER NOT NULL DEFAULT 1,
  generation_end INTEGER,
  priority INTEGER NOT NULL DEFAULT 0,
  note TEXT
);
CREATE INDEX IF NOT EXISTS idx_fem_field_effect ON field_effect_modifiers(field_effect_id);
CREATE INDEX IF NOT EXISTS idx_fem_effect_type ON field_effect_modifiers(effect_type);

CREATE TABLE IF NOT EXISTS field_effect_generation_records (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  field_effect_id INTEGER NOT NULL, -- FK -> field_effects(id)
  generation INTEGER NOT NULL,
  game_version_code TEXT,
  description TEXT,
  notes TEXT,
  version_exclusive INTEGER NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_fegr_effect_gen_ver ON field_effect_generation_records(
  field_effect_id,
  generation,
  COALESCE(game_version_code, '')
);
CREATE INDEX IF NOT EXISTS idx_fegr_field_effect ON field_effect_generation_records(field_effect_id);

CREATE TABLE IF NOT EXISTS field_effect_sources (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  field_effect_id INTEGER NOT NULL, -- FK -> field_effects(id)
  source_type INTEGER NOT NULL, -- 1=ability, 2=move, 3=item
  source_id INTEGER NOT NULL, -- FK -> abilities(id) | moves(id) | items(id)
  trigger_method INTEGER NOT NULL DEFAULT 2,
  layers INTEGER,
  turns_override INTEGER,
  condition_key TEXT,
  probability REAL,
  generation_start INTEGER NOT NULL DEFAULT 1,
  generation_end INTEGER,
  note TEXT
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_fes_effect_source ON field_effect_sources(
  field_effect_id,
  source_type,
  source_id,
  trigger_method,
  COALESCE(condition_key, '')
);
CREATE INDEX IF NOT EXISTS idx_fes_field_effect ON field_effect_sources(field_effect_id);
CREATE INDEX IF NOT EXISTS idx_fes_source ON field_effect_sources(source_type, source_id);
CREATE INDEX IF NOT EXISTS idx_fes_source_type ON field_effect_sources(source_type);

-- ============================================================
-- Pokémon Champions 赛季 / 赛制 / 可用池
-- ============================================================
CREATE TABLE IF NOT EXISTS champions_regulations (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  regulation_code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  start_at TEXT,
  end_at TEXT,
  period_text TEXT,
  special_feature TEXT,
  held_item_rule TEXT,
  battle_time TEXT,
  source_url TEXT,
  source_title TEXT,
  source_fetched_at TEXT
);

CREATE TABLE IF NOT EXISTS champions_seasons (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  season_code TEXT NOT NULL UNIQUE,
  regulation_id INTEGER, -- FK -> champions_regulations(id)
  regulation_code TEXT NOT NULL,
  start_at TEXT,
  end_at TEXT,
  period_text TEXT,
  source_url TEXT,
  source_title TEXT,
  source_fetched_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_champions_seasons_regulation ON champions_seasons(regulation_id);

CREATE TABLE IF NOT EXISTS champions_regulation_pokemon (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  regulation_id INTEGER NOT NULL, -- FK -> champions_regulations(id)
  pokemon_id INTEGER, -- FK -> pokemon(id)
  form_id INTEGER, -- FK -> pokemon_forms(id)
  msp_code TEXT NOT NULL,
  form_code TEXT,
  name_zh TEXT NOT NULL,
  sort_order INTEGER NOT NULL DEFAULT 0,
  UNIQUE (regulation_id, msp_code, name_zh)
);
CREATE INDEX IF NOT EXISTS idx_champions_regulation_pokemon_regulation ON champions_regulation_pokemon(regulation_id);
CREATE INDEX IF NOT EXISTS idx_champions_regulation_pokemon_pokemon ON champions_regulation_pokemon(pokemon_id);

CREATE TABLE IF NOT EXISTS champions_regulation_items (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  regulation_id INTEGER NOT NULL, -- FK -> champions_regulations(id)
  item_id INTEGER NOT NULL, -- FK -> items(id)
  sort_order INTEGER NOT NULL DEFAULT 0,
  UNIQUE (regulation_id, item_id)
);
CREATE INDEX IF NOT EXISTS idx_champions_regulation_items_regulation ON champions_regulation_items(regulation_id);

-- ============================================================
-- Champions 使用率统计（数据源: pokechamdb.com）
-- ============================================================
CREATE TABLE IF NOT EXISTS champions_usage_pokemon (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  season_id INTEGER NOT NULL, -- FK -> champions_seasons(id)
  format TEXT NOT NULL,
  event_id TEXT NOT NULL DEFAULT '',
  pokemon_id INTEGER, -- FK -> pokemon(id)
  form_id INTEGER, -- FK -> pokemon_forms(id)
  pokemon_slug TEXT NOT NULL,
  rank INTEGER NOT NULL,
  fetched_at TEXT NOT NULL,
  UNIQUE (season_id, format, event_id, pokemon_slug)
);
CREATE INDEX IF NOT EXISTS idx_usage_pokemon_season ON champions_usage_pokemon(season_id, format);
CREATE INDEX IF NOT EXISTS idx_usage_pokemon_pid ON champions_usage_pokemon(pokemon_id);

CREATE TABLE IF NOT EXISTS champions_usage_moves (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  usage_pokemon_id INTEGER NOT NULL, -- FK -> champions_usage_pokemon(id)
  move_id INTEGER, -- FK -> moves(id)
  move_name_zh TEXT NOT NULL,
  rank INTEGER NOT NULL,
  percentage REAL NOT NULL,
  UNIQUE (usage_pokemon_id, move_name_zh)
);
CREATE INDEX IF NOT EXISTS idx_usage_moves_parent ON champions_usage_moves(usage_pokemon_id);
CREATE INDEX IF NOT EXISTS idx_usage_moves_mid ON champions_usage_moves(move_id);

CREATE TABLE IF NOT EXISTS champions_usage_items (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  usage_pokemon_id INTEGER NOT NULL, -- FK -> champions_usage_pokemon(id)
  item_id INTEGER, -- FK -> items(id)
  item_name_zh TEXT NOT NULL,
  rank INTEGER NOT NULL,
  percentage REAL NOT NULL,
  UNIQUE (usage_pokemon_id, item_name_zh)
);
CREATE INDEX IF NOT EXISTS idx_usage_items_parent ON champions_usage_items(usage_pokemon_id);
CREATE INDEX IF NOT EXISTS idx_usage_items_iid ON champions_usage_items(item_id);

CREATE TABLE IF NOT EXISTS champions_usage_abilities (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  usage_pokemon_id INTEGER NOT NULL, -- FK -> champions_usage_pokemon(id)
  ability_id INTEGER, -- FK -> abilities(id)
  ability_name_zh TEXT NOT NULL,
  rank INTEGER NOT NULL,
  percentage REAL NOT NULL,
  UNIQUE (usage_pokemon_id, ability_name_zh)
);
CREATE INDEX IF NOT EXISTS idx_usage_abilities_parent ON champions_usage_abilities(usage_pokemon_id);
CREATE INDEX IF NOT EXISTS idx_usage_abilities_aid ON champions_usage_abilities(ability_id);

CREATE TABLE IF NOT EXISTS champions_usage_natures (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  usage_pokemon_id INTEGER NOT NULL, -- FK -> champions_usage_pokemon(id)
  nature_id INTEGER NOT NULL,
  rank INTEGER NOT NULL,
  percentage REAL NOT NULL,
  UNIQUE (usage_pokemon_id, nature_id)
);
CREATE INDEX IF NOT EXISTS idx_usage_natures_parent ON champions_usage_natures(usage_pokemon_id);

CREATE TABLE IF NOT EXISTS champions_usage_partners (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  usage_pokemon_id INTEGER NOT NULL, -- FK -> champions_usage_pokemon(id)
  partner_pokemon_id INTEGER, -- FK -> pokemon(id)
  partner_form_id INTEGER, -- FK -> pokemon_forms(id)
  partner_slug TEXT NOT NULL,
  rank INTEGER NOT NULL,
  UNIQUE (usage_pokemon_id, partner_slug)
);
CREATE INDEX IF NOT EXISTS idx_usage_partners_parent ON champions_usage_partners(usage_pokemon_id);

CREATE TABLE IF NOT EXISTS champions_usage_ev_spreads (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  usage_pokemon_id INTEGER NOT NULL, -- FK -> champions_usage_pokemon(id)
  rank INTEGER NOT NULL,
  percentage REAL NOT NULL,
  hp INTEGER NOT NULL DEFAULT 0,
  atk INTEGER NOT NULL DEFAULT 0,
  def INTEGER NOT NULL DEFAULT 0,
  sp_atk INTEGER NOT NULL DEFAULT 0,
  sp_def INTEGER NOT NULL DEFAULT 0,
  speed INTEGER NOT NULL DEFAULT 0,
  UNIQUE (usage_pokemon_id, hp, atk, def, sp_atk, sp_def, speed)
);
CREATE INDEX IF NOT EXISTS idx_usage_ev_spreads_parent ON champions_usage_ev_spreads(usage_pokemon_id);
