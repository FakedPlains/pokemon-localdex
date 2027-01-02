# 数据库设计

> **DDL 唯一真实来源（SSOT）**：
> - PostgreSQL 16 主库：`backend/schema/schema.postgres.sql`（增量升级见 `backend/schema/migrations/`）
>
> 共包含 **34 张表**，全链路锁定 `Asia/Shanghai` 时区（时间戳列采用 `TIMESTAMPTZ`，业务自然日采用 `DATE`）。爬虫运行期仅执行增量 DML，严禁执行任何建表、删表或清表 DDL。

---

## 一、存储引擎与迁移

| 环境 | 引擎 | GORM 驱动 | 说明 |
| --- | --- | --- | --- |
| **生产 / 远程测试 / 本地开发** | PostgreSQL 16 (`postgres:16-alpine`) | `gorm.io/driver/postgres` | 统一通过 `DATABASE_URL` 连接（本地开发通过 SSH 隧道连接 VPS 测试库 `127.0.0.1:5433`） |

---

## 二、34 张表分组总览

> 全库 34 张表及所有字段均在 `schema.postgres.sql` 与 `migrations/003_generation_version_and_comments.sql` 中补齐了标准 PostgreSQL `COMMENT ON TABLE / COLUMN` 注释。

### 2.1 主实体表（4 张）

| 表名 | 核心职责 | 关键字段与约束 |
| --- | --- | --- |
| `pokemon` | 宝可梦物种主表（每物种 1 行） | `id`（全国图鉴编号 `1..N`，显式主键）, `name_zh`, `name_ja`, `name_en`, `category`, `height_m`, `weight_kg`, `introduced_generation`, `source_*`；索引：`name_zh`, `introduced_generation` |
| `moves` | 招式主表 | `id`（官方招式编号 `1..N`；无编号招式 `10001..900000`；学习表占位 `>= 900001`；官方编号到达时原子转正迁移外键）, `name_zh`, `name_ja`, `name_en`, `type_name`, `category`, `power`, `accuracy`, `pp`, `description`, `effect_detail`, `introduced_generation`；索引：`name_zh`, `type_name` |
| `abilities` | 特性主表 | `id`（官方特性编号 `1..N`；临时无编号特性 `>= 10001`；官方编号到达时原子转正迁移外键）, `name_zh`, `name_ja`, `name_en`, `description`, `effect_detail`, `introduced_generation`；索引：`name_zh` |
| `items` | 道具主表 | `id`, `name_zh` (UNIQUE), `name_ja`, `name_en`, `category`, `effect_summary`, `effect_detail`, `introduced_generation`, `image_url` |

### 2.2 形态相关表（5 张，“形态优先”核心）

宝可梦的属性、种族值、特性和图片均挂在 `pokemon_forms` 下，而非 `pokemon` 主表：

| 表名 | 核心职责 | 关键字段与约束 |
| --- | --- | --- |
| `pokemon_forms` | 形态主表（每物种至少含 1 个 `default` 形态） | `id`, `pokemon_id` (FK), `form_type`（稳定标识，如 `default`/`mega-x`/`alola`/`gmax`）, `form_category`, `name_zh`（规范全名）, `display_name_zh`（详情展示名）, `name_en`（与 `@fakedplains/smogon-calc` 对齐）, `is_default`, `sort_order`, `required_item_id` (FK → `items.id`), `category`, `height_m`, `weight_kg`, `introduced_generation`；唯一约束 `(pokemon_id, form_type)` |
| `pokemon_form_stats` | 形态六维种族值（生效起点 + 版本覆盖模型） | `form_id` (FK), `generation` (`0`=基准, `1..N`=自第 N 世代起, `99`=Champions), `game_version_code` (非空默认 `''`), `hp/atk/def/spa/spd/spe`；唯一约束 `(form_id, generation, game_version_code)` |
| `pokemon_form_types` | 形态属性（生效起点 + 版本覆盖模型） | `form_id` (FK), `type_name`, `slot` (`1`/`2`), `generation`, `game_version_code`；唯一约束 `(form_id, generation, game_version_code, slot)` |
| `pokemon_form_abilities` | 形态特性（生效起点 + 版本覆盖模型） | `form_id` (FK), `ability_id` (FK 可空), `ability_name_zh`（冗余）, `slot`, `is_hidden`, `generation`, `game_version_code`；唯一约束 `(form_id, generation, game_version_code, slot)` |
| `pokemon_form_images` | 形态图片 | `form_id` (FK), `image_kind` (`official`/`shinyOfficial`/`sprite`/`shinySprite`), `url`, `alt`；唯一约束 `(form_id, image_kind)` |

### 2.3 世代差异记录表（4 张）

| 表名 | 关联实体 | 关键字段与唯一约束 |
| --- | --- | --- |
| `move_generation_records` | `moves.id` | `generation`, `game_version_code` (`NOT NULL DEFAULT ''`), `description`, `notes`, `version_exclusive`, `structured_data`（可空 `JSONB`，存表格/属性卡/折叠历史块）；`UNIQUE (move_id, generation, game_version_code)` |
| `ability_generation_records` | `abilities.id` | 同上；`UNIQUE (ability_id, generation, game_version_code)` |
| `item_generation_records` | `items.id` | 同上；`UNIQUE (item_id, generation, game_version_code)` |
| `field_effect_generation_records` | `field_effects.id` | 同上；`UNIQUE (field_effect_id, generation, game_version_code)` |

### 2.4 进化与招式学习关联表（2 张）

| 表名 | 核心职责 | 关键字段与约束 |
| --- | --- | --- |
| `evolution_chains` | 纯物种进化链有向边表（每连通家族唯一规范 `chain_id = MIN(pokemon_id)`） | `chain_id`, `from_pokemon_id` (`NOT NULL`), `to_pokemon_id` (`NOT NULL`), `from_form_id` (`NULL`=默认形态), `to_form_id` (`NULL`=默认形态), `stage`, `sort_order`, `evolution_method`, `evolution_condition`, `evolution_item`, `evolution_level`；约束 `CHECK (from_pokemon_id <> to_pokemon_id)` 与 `UNIQUE NULLS NOT DISTINCT (from_pokemon_id, from_form_id, to_pokemon_id, to_form_id)`；Mega/超极巨/原始回归/合体/究极爆发不在本表持久化，查询时由 `pokemon_forms` + `items` 动态组装 |
| `pokemon_moves` | 宝可梦可学招式表（按形态 × 世代 × 版本 × 学习方式） | `pokemon_id`, `form_id`, `move_id`, `move_name_zh`, `generation` (`1..9`, `99`=Champions), `game_version_code`, `learn_method`, `level`, `tm_number`；非默认形态与默认形态一致时仅存默认形态，查询时回退 |

### 2.5 对战机制与场地效果表（8 张）

枚举值均为整数，映射定义在 `frontend/shared-types/src/battle-effects.ts` 与 `backend/internal/store/battle_effect.go` / `backend/internal/service/battle.go`：

| 表名 | 核心职责 | 关键字段 |
| --- | --- | --- |
| `move_flags` | 招式标签（接触/声音/拳类/啃咬/波动/切割/粉类等） | `move_id`, `flag` (`MOVE_FLAG` 枚举)；唯一约束 `(move_id, flag)` |
| `ability_battle_effects` | 特性结构化战斗效果 | `ability_id`, `effect_type`, `trigger`, `target`, `modifier_type`, `modifier_value`, `affected_stat/type/move_flag/move_category`, `params`, `generation_start/end` |
| `item_battle_effects` | 道具结构化战斗效果 | 同上 + `consumable`, `species_restriction` |
| `move_battle_effects` | 招式结构化战斗效果 | 同上（默认 `trigger=ON_ATTACK`, `target=OPPONENT`） |
| `field_effects` | 场地效果主表（1=天气 / 2=场地 / 3=空间 / 4=障碍 / 5=壁障 / 6=阵营状态） | `kind`, `key`, `name_zh`, `name_en`, `name_ja`, `description`, `introduced_generation`, `max_turns`, `max_layers`；唯一约束 `(kind, key)` |
| `field_effect_modifiers` | 场地效果数值修正明细 | `field_effect_id`, 复用 `effect_type/modifier_type/modifier_value` 枚举 + `condition_key` |
| `field_effect_sources` | 触发/维持/延长/移除场地效果的来源 | `field_effect_id`, `source_type` (1=ability/2=move/3=item), `source_id`, `trigger_method`, `layers`, `turns_override`, `probability` |
| `field_effect_generation_records` | （见 2.3 世代差异记录表，不重复计） | — |

> 注：上述表合计：`move_flags` + `ability/item/move_battle_effects` (4) + `field_effects` + `field_effect_modifiers` + `field_effect_sources` (3) = 7 张；加上 2.3 中 4 张世代记录表、2.1 4 张、2.2 5 张、2.4 2 张、2.6 12 张 = **34 张表**。

### 2.6 Pokémon Champions 赛制与使用率表（12 张）

| 分组 | 表名 | 核心职责 |
| --- | --- | --- |
| **赛制与可用池（4 张，来自 52Poké）** | `champions_regulations` | 赛制主表（`regulation_code` UNIQUE、`start_at`/`end_at`/`source_fetched_at` 均为 `TIMESTAMPTZ` [Asia/Shanghai，默认起始 `10:00:00`、结束 `09:59:59`]、特别要素、持有物/时间规则；不存冗余 `period_text`） |
| | `champions_seasons` | 赛季主表（`season_code` UNIQUE；`regulation_id`、`start_at`、`end_at`、`source_url`、`source_fetched_at` 均 `NOT NULL`；`source_title` 可空；时间列为 `TIMESTAMPTZ` [Asia/Shanghai]；`periodText` 由 API service 层动态格式化输出） |
| | `champions_regulation_pokemon` | 赛制可用宝可梦/形态池（纯 ID：`pokemon_id`、`form_id` 均 `NOT NULL`，`UNIQUE (regulation_id, form_id)`；未匹配条目跳过并记入同步摘要与日志） |
| | `champions_regulation_items` | 赛制可用主系列道具池（纯 ID：`item_id NOT NULL`，`UNIQUE (regulation_id, item_id)`） |
| **排位使用率（8 张，来自 pokechamdb.com）** | `champions_usage_pokemon` | 使用率主表（纯 ID：`season_id`, `format` (`single`/`double`), `event_id`, `pokemon_id NOT NULL`, `form_id NOT NULL`, `rank`, `fetched_at` `TIMESTAMPTZ`；`UNIQUE (season_id, format, event_id, form_id)`） |
| | `champions_usage_rank_daily` | 每日排名变化窄表（`usage_pokemon_id` FK → `champions_usage_pokemon.id`, `snapshot_date` `DATE` [Asia/Shanghai], `rank` `SMALLINT`, `fetched_at` `TIMESTAMPTZ`；复合主键 `(usage_pokemon_id, snapshot_date)`，零字符串冗余） |
| | `champions_usage_moves` | 常用招式及占比（纯 ID：`move_id NOT NULL`, `rank`, `percentage`；`UNIQUE (usage_pokemon_id, move_id)`，读取时反查 `moves.name_zh`） |
| | `champions_usage_items` | 常用道具及占比（纯 ID：`item_id NOT NULL`, `rank`, `percentage`；`UNIQUE (usage_pokemon_id, item_id)`，读取时反查 `items.name_zh`） |
| | `champions_usage_abilities` | 常用特性及占比（纯 ID：`ability_id NOT NULL`, `rank`, `percentage`；`UNIQUE (usage_pokemon_id, ability_id)`，读取时反查 `abilities.name_zh`） |
| | `champions_usage_natures` | 常用性格及占比（纯 ID：`nature_id` 1–25, `rank`, `percentage`；`UNIQUE (usage_pokemon_id, nature_id)`） |
| | `champions_usage_partners` | 常见队友形态级排名（纯 ID：`partner_pokemon_id NOT NULL`, `partner_form_id NOT NULL`, `rank`；`UNIQUE (usage_pokemon_id, partner_form_id)`，读取时反查主表名称与立绘） |
| | `champions_usage_ev_spreads` | 常用 EV/SP 分配及占比（`hp/atk/def/sp_atk/sp_def/speed`, `rank`, `percentage`） |

---

## 三、核心 ER 关系

```mermaid
erDiagram
    pokemon ||--o{ pokemon_forms : "has forms"
    pokemon_forms ||--o{ pokemon_form_stats : "stats by gen"
    pokemon_forms ||--o{ pokemon_form_types : "types by gen"
    pokemon_forms ||--o{ pokemon_form_abilities : "abilities by gen"
    pokemon_forms ||--o{ pokemon_form_images : "images"
    items ||--o{ pokemon_forms : "required_item_id"
    pokemon ||--o{ evolution_chains : "evolves"
    pokemon_forms ||--o{ pokemon_moves : "learns"
    moves ||--o{ pokemon_moves : "learned by"
    moves ||--o{ move_flags : "flags"
    moves ||--o{ move_battle_effects : "effects"
    abilities ||--o{ ability_battle_effects : "effects"
    items ||--o{ item_battle_effects : "effects"
    field_effects ||--o{ field_effect_modifiers : "modifiers"
    field_effects ||--o{ field_effect_sources : "sources"
    champions_regulations ||--o{ champions_seasons : "seasons"
    champions_regulations ||--o{ champions_regulation_pokemon : "allowed pokemon"
    champions_regulations ||--o{ champions_regulation_items : "allowed items"
    champions_seasons ||--o{ champions_usage_pokemon : "usage ranks"
    champions_usage_pokemon ||--o{ champions_usage_moves : "moves"
    champions_usage_pokemon ||--o{ champions_usage_items : "items"
    champions_usage_pokemon ||--o{ champions_usage_abilities : "abilities"
    champions_usage_pokemon ||--o{ champions_usage_natures : "natures"
    champions_usage_pokemon ||--o{ champions_usage_partners : "partners"
    champions_usage_pokemon ||--o{ champions_usage_ev_spreads : "spreads"
```

---

## 四、核心设计要点

1. **形态优先模型**：种族值、属性、特性、图片与招式学习表均以 `pokemon_forms.id` 为核心锚点。`form_type` 在爬虫写库阶段由 `form_name_rules.json` 一次性推导，默认形态固定为 `"default"`。
2. **统一世代/版本快照模型（`generation` + `game_version_code`）**：
   - `pokemon_form_{stats,types,abilities}`、4 张 `*_generation_records` 与 `pokemon_moves` 统一采用 `(generation, game_version_code)` 非空组合键：`generation = 0` 表示通用基准，`1..N` 表示主系列自第 `N` 世代起生效，`99` 表示 Champions 规则口径，`game_version_code = ''` 为跨版本通用，非空（如 `SV`/`ZA`/`LA`/`CHAMP`）为版本专属覆盖。
   - 查询主系列最新状态固定取 `game_version_code = '' AND generation < 99` 中最大 `generation` 一组，彻底避免历史行与 Champions/外传覆盖行互相污染。
   - 战斗/场地多规则明细表（`*_battle_effects`、`field_effect_modifiers`、`field_effect_sources`）暂保留 `generation_start / generation_end` 区间模型：
     ```sql
     generation_start <= N AND (generation_end IS NULL OR generation_end >= N)
     ```
3. **单表查询与服务层组装**：`backend/internal/store/` 按模型边界提供纯单表 GORM 模型与分批 `IN (...)` / `positionByID` 查询（`pokemon` / `evolution` / `learnset` / `move` / `ability` / `item` / `field_effect` / `champions` / `champions_usage` / `battle_effect`），严控 SQL 复杂度；跨表映射、过滤、排序与 DTO 组装统一由 `backend/internal/service/` 在 Go 内存中完成，避免复杂 `JOIN` 与 N+1 查询。
4. **已知数据/结构演进项**：关于形态级身高体重、进化链去重、可空列唯一约束与索引优化等待办，见 [`../backlog/INDEX.md`](../backlog/INDEX.md) 与 [`../backlog/review-db-and-logic.md`](../backlog/review-db-and-logic.md)。
