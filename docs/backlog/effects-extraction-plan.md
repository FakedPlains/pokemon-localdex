# 演进方案：战斗与场地效果表的自动化提取（规则优先 + AI 结构化解析）

> **关联待办**：[`INDEX.md`](./INDEX.md) 中的 **`DATA-02`**（P2）。
> **状态**：规划中（后续迭代落地）。历史 SQLite seed（`scripts/gen-seed-sql.py`、`scripts/seed-battle-effects.sql`、`scripts/seed-field-effect-modifiers.sql`、`scripts/seed-field-effect-sources.sql`）已删除，仓库不再保留这 6 张表的手工数据副本。后续由本方案从 52Poké 页面提取并写库；若 PostgreSQL 中仍有旧种子数据，以提取结果替换。

---

## 一、背景与设计原则

以下 6 张表存储结构化的对战机制与数值修正，服务于伤害计算修正（`backend/internal/store/battle_lookup.go`）与场地效果查询接口：

- `move_flags`（招式标签：接触、声音、拳类、啃咬、波动、切割、粉类、守住受影响等）
- `ability_battle_effects`（特性战斗效果）
- `item_battle_effects`（道具战斗效果）
- `move_battle_effects`（招式战斗效果）
- `field_effect_modifiers`（天气/场地/异常状态/场侧/全场数值修正）
- `field_effect_sources`（触发/延长/消除场地效果的特性、招式、道具来源）

核心原则：

1. **数据库作为唯一可信数据源（SSOT）**：不在仓库中额外维护手工 JSON / SQL 种子副本，避免双份维护与自增 ID 漂移。
2. **复用已有数据源**：输入源仅依赖爬虫已采集的 52Poké 页面原文与世代变更记录（`moves`、`abilities`、`items`、`field_effects` 及其 `*_generation_records`），不引入第三方数据源。
3. **规则优先，AI 兜底**：确定性高的字段用纯规则解析；规则无法稳定覆盖的自然语言效果描述，再交给支持 Structured Output（JSON Schema）的大语言模型提取结构化数据，经 Go 强校验后幂等落库。

---

## 二、分表解析策略

| 目标表 | 推荐策略 | 解析输入与说明 |
| --- | --- | --- |
| `move_flags` | **纯规则解析** | 52Poké 招式详情页有固定结构与措辞（“接触类招式 / 受守住影响 / 声音类 / 拳类 / 啃咬类 / 波动类 / 切割类 / 粉类”等），可直接从 HTML/原文规则提取，不调用 AI |
| `ability_battle_effects` / `item_battle_effects` / `move_battle_effects` | **规则优先 + AI 兜底** | 固定句式（如“XX属性招式威力提高X%”、“免疫XX属性”）由规则引擎直接提取；复杂触发条件、多世代数值变化交给 AI 按枚举 Schema 提取 |
| `field_effect_modifiers` / `field_effect_sources` | **AI 结构化提取为主 + 实体名查库映射** | 从场地效果详情页与世代记录中提取倍率、生效条件及关联的特性/招式/道具名称，再由 Go 查询数据库映射真实主键 ID |

---

## 三、流水线架构

将提取过程做成独立 CLI 阶段（可单独运行，也可挂在 `localdex-crawler all` 末尾），避免在抓取 HTML 时同步阻塞等待外部模型响应：

```text
52Poké 爬虫入库（moves / abilities / items / field_effects 原文 + 世代记录）
        │
        ▼
localdex-crawler extract-effects [--target all|moves|abilities|items|field-effects]
                                 [--only-missing] [--dry-run] [--limit N] [--no-ai]
        │
        ├── 1. 规则解析器（RuleParser）：直接提取 move_flags 及常见固定倍率模式
        ├── 2. AI 解析器（OpenAI 兼容接口 + JSON Schema Structured Output）：处理规则未命中的自然语言描述
        ├── 3. Go 强校验层（Validator）：枚举白名单 + 数值范围校验 + 名称查库换真实 ID
        └── 4. 事务幂等写库（Upsert 到 PostgreSQL / SQLite，纯 DML）
```

---

## 四、数据质量与成本防线

1. **禁止 AI 输出数据库主键 ID**：AI 仅输出实体名称与类型（如 `source_type: "ability", source_name: "降雨"`），由 Go 代码查 `abilities` / `moves` / `items` / `field_effects` 表解析真实 `id`；查不到的记录直接丢弃并输出告警，防止外键错乱或幻觉。
2. **Structured Output + Go 端硬校验**：
   - 将 `effect_type`、`trigger`、`target`、`modifier_type`、`affected_stat`、`affected_type` 的完整枚举定义写入 Prompt 与 JSON Schema。
   - Go 端二次校验枚举合法性、合理数值区间（如倍率 `0 ~ 4.0`）、世代范围（`generation_start <= generation_end`），越界项拒绝写库。
3. **增量与缓存控制**：
   - 默认仅处理缺失效果记录或 `effect_detail` 内容哈希发生变更的条目（`--only-missing`），避免重复消耗 Token 与误覆盖已人工修订的记录。
   - 前置规则过滤掉纯剧情/非对战道具与无数值机制的条目，进一步降低调用量。
4. **审查先行（`--dry-run`）**：支持 `--dry-run --target <kind> --limit N` 将解析出的结构化 JSON 打印到终端人工抽检，确认准确率后再正式入库。
5. **模型厂商解耦**：采用标准 OpenAI Chat Completions 兼容协议，通过环境变量配置：
   - `LLM_BASE_URL`（如 OpenAI / DeepSeek / 通义千问 / 本地 Ollama 等兼容端点）
   - `LLM_API_KEY`
   - `LLM_MODEL`
   - 未配置或传入 `--no-ai` 时仅执行确定性规则解析，不影响常规爬虫运行。

---

## 五、预期代码落点与分阶段实施

拟新增模块（严格遵循 [`../architecture/crawler.md`](../architecture/crawler.md) 中的四层职责边界）：

```text
backend/internal/crawler/
├── parser_move_flags.go      # 招式标签确定性规则解析（52Poké HTML / 文本）
├── parser_battle_rules.go    # 常见固定句式战斗效果规则解析
├── ai_extractor.go           # OpenAI 兼容结构化提取客户端 + Prompt / JSON Schema
├── validator_effects.go      # 枚举白名单、数值区间与实体名称 -> DB ID 映射校验
├── upsert_effects.go         # 6 张效果表的 PostgreSQL 事务幂等写库
└── effects_extract_test.go   # 规则解析、Mock LLM 响应校验与写库单元测试
```

分阶段落地：

- **Phase 1**：实现 `move_flags` 纯规则解析与 `upsert_effects.go` 事务写库（零 AI 依赖）。
- **Phase 2**：接入 `ai_extractor.go` + `validator_effects.go`，落地 `localdex-crawler extract-effects` 子命令（先跑 `--dry-run`，再与库内已有行抽检后写库）。历史 seed 脚本已删除，不再作为对照文件。
