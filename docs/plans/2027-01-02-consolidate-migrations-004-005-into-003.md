# 合并迁移脚本 004、005 至 003 技术方案

- **状态**：已实施
- **日期**：2027-01-02
- **分支**：`feat/db-generation-version-comments`

---

## 一、改动目标与范围

将尚未提交的两个独立增量迁移脚本合并进单一幂等迁移脚本 `003_generation_version_and_comments.sql`，并删除冗余的 `004`、`005` 文件及同步全仓文档/代码注释引用，延续 `d59542e` 的单脚本幂等升级约定：

- **合并来源**：
  - `backend/schema/migrations/004_refactor_evolution_chains.sql`（`DATA-01`：`evolution_chains` 清洗、规范 `chain_id`/排序、唯一与非自环约束及表/列注释）
  - `backend/schema/migrations/005_normalize_game_version_codes.sql`（`DATA-05`：8 张表 `game_version_code` 规范大写/别名归并）
- **合并目标**：
  - `backend/schema/migrations/003_generation_version_and_comments.sql`

> **现状核查结论**：
> - `003_generation_version_and_comments.sql` 当前工作区已提前合入 `005` 的前 4 张表（`pg_temp.normalize_game_version_code` 临时函数及 4 张 `*_generation_records` 表），**尚未合入** `005` 的后 4 张表（`pokemon_form_stats`、`pokemon_form_types`、`pokemon_form_abilities`、`pokemon_moves`）以及 `004` 的全部逻辑。
> - `003` 第 6 节的 `evolution_chains` 表/列 `COMMENT` 仍为 `DATA-01` 改造前旧文案，其余 33 张表注释已与 `backend/schema/schema.postgres.sql` 完全一致。

---

## 二、关键设计与合并顺序

合并后的 `003_generation_version_and_comments.sql` 保持在单个事务（`BEGIN; ... COMMIT;`）内全量幂等执行，按依赖顺序编排如下：

1. **顶部说明注释**：补充合并后的完整迁移清单（涵盖原 `004`、`005` 职责）。
2. **第 1 节（已有）**：定义 `pg_temp.normalize_game_version_code(TEXT)`，完成 4 张 `*_generation_records` 的 `game_version_code` 规范去重、`NOT NULL DEFAULT ''` 与组合 `UNIQUE` 约束。
3. **第 2 节（已有）**：`items.name_zh` 添加 `UNIQUE` 约束。
4. **第 3–5 节（已有）**：将 `pokemon_form_stats`、`pokemon_form_types`、`pokemon_form_abilities` 从旧 `(generation_start, generation_end)` 迁移至 `(generation, game_version_code)`（受 `IF EXISTS (column_name = 'generation_start')` 保护）。
5. **新增第 5.3 节（合入原 `005` 后半段，放在 `IF EXISTS (generation_start)` 块之外无条件执行）**：
   - 依次对 `pokemon_form_stats`、`pokemon_form_types`、`pokemon_form_abilities`、`pokemon_moves` 执行基于 `pg_temp.normalize_game_version_code` 的冲突去重（优先保留规范大小写行，同优先级保留 `id` 最大行）与 `UPDATE` 规范化。
   - **为什么必须无条件执行**：若目标库此前已执行过旧版 `003`（`generation_start` 列已删除），第 3–5 节的 `IF EXISTS` 会跳过；将其独立置于后方执行，可保证“旧库一步到位”与“已跑过旧版 003 的库重跑”两种路径均幂等归并 `game_version_code`。
   - `pokemon_moves` 保持可空 `game_version_code` 语义：`NULLIF(pg_temp.normalize_game_version_code(game_version_code), '')`，与 `uq_pokemon_moves` 表达式唯一索引键严格一致。
6. **新增第 5.4 节（合入原 `004` 第 1–5 步）**：
   - 删除遗留合成形态变化行（`mega`/`gigantamax`/`primal`/`fusion`/`ultra-burst`）、自环行（`from_pokemon_id = to_pokemon_id`）及 `from_pokemon_id IS NULL` 旧根节点行。
   - 将 `from_form_id` / `to_form_id` 指向默认形态（`pokemon_forms.is_default = 1`）的指针归一为 `NULL`。
   - 按 `(from_pokemon_id, COALESCE(from_form_id, 0), to_pokemon_id, COALESCE(to_form_id, 0))` 去重，保留元数据最完整的行。
   - 通过无向连通分量 `WITH RECURSIVE` 重算规范 `chain_id = MIN(pokemon_id)` 并重排同家族 `sort_order`。
   - 幂等施加 `from_pokemon_id SET NOT NULL`、`CHECK (from_pokemon_id <> to_pokemon_id)`（`evolution_chains_no_self_loop`）与 `UNIQUE NULLS NOT DISTINCT (from_pokemon_id, from_form_id, to_pokemon_id, to_form_id)`（`evolution_chains_edge_uniq`）。
7. **第 6 节（已有，替换 `evolution_chains` 注释）**：
   - 用原 `004` 第 6 步的最新 `COMMENT ON TABLE / COLUMN evolution_chains` 替换第 6 节内的旧注释，确保 34 张表注释与 `backend/schema/schema.postgres.sql` 100% 一致，且不产生重复/覆盖冲突。

---

## 三、涉及文件与影响面

| 文件 | 变更内容 |
| --- | --- |
| `backend/schema/migrations/003_generation_version_and_comments.sql` | 合并原 `004`、`005` 剩余迁移逻辑并更新顶部说明与第 6 节 `evolution_chains` 注释 |
| `backend/schema/migrations/004_refactor_evolution_chains.sql` | 删除 |
| `backend/schema/migrations/005_normalize_game_version_codes.sql` | 删除 |
| `backend/internal/service/evolution.go` | 第 45 行注释 `before migration 004 runs` 更新为 `before migration 003 runs` |
| `docs/backlog/INDEX.md` | 更新 `DATA-01`、`DATA-05` 中引用的迁移脚本路径为 `003_generation_version_and_comments.sql` |
| `docs/backlog/review-db-and-logic.md` | 更新 `DATA-01` 行引用的迁移脚本路径为 `003_generation_version_and_comments.sql` |

- **数据与接口兼容性**：无 Go 业务逻辑、API 协议或 `schema.postgres.sql` 结构变更；合并后的 `003` 脚本对“尚未执行 003 的旧库”与“已执行旧版 003 的库”均保持完全幂等。
- **公共方法与 backlog 核对**：不涉及新增/修改 Go/TS 公共方法；backlog 中 `DATA-01`、`DATA-05` 的剩余实库执行说明同步指向 `003_generation_version_and_comments.sql`。

---

## 四、验证方式

1. **注释一致性比对**：提取 `003_generation_version_and_comments.sql` 与 `backend/schema/schema.postgres.sql` 的全部 `COMMENT ON` 语句进行逐行集合比对，确认零差异。
2. **残留引用检查**：全仓检索 `004_` / `005_` / `migration 004` / `migration 005`，确认无失效路径或过时注释残留。
3. **Go 单元测试**：运行 `cd backend && go test ./...` 确认 `service/evolution.go` 注释微调无编译/测试回归。
4. **SQL 语法/幂等性验证**：如本地存在 PostgreSQL 实例（或 `psql`）则在测试库/临时库中连续执行两次 `003_generation_version_and_comments.sql` 验证幂等性；若本地无可用 PG 实例，在交付说明中明确标注未执行实库演练及对应验证命令。
