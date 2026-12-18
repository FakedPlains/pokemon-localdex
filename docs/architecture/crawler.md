# Go 爬虫架构与采集规范

> **实现位置**：`backend/cmd/crawler/main.go`（Cobra CLI 调度）与 `backend/internal/crawler/`（Colly + goquery 四层爬虫）。
> **DDL 与写库原则**：`backend/schema/schema.postgres.sql` 是唯一 DDL 来源；爬虫运行期**仅执行增量 DML（`INSERT` / `UPDATE`）与只读表校验**，严禁执行建表、删表或清表。

---

## 一、数据源

项目接入且仅允许使用以下两个数据源：

| 数据源 | 采集内容 | Fetcher 实现 | 默认间隔与缓存 |
| --- | --- | --- | --- |
| **[52Poké Wiki](https://wiki.52poke.com/)**（主数据源） | 宝可梦图鉴、形态、种族值、特性、图片、进化链、招式、道具、招式学习表、场地效果 | `PageFetcher`（Colly + curl 降级） | ≥ 1s，`../../backend/data/raw/{cache_key}.json` |
| **[52Poké Wiki](https://wiki.52poke.com/)**（Champions） | 赛季、赛制、可用宝可梦池、主系列道具池 | `source/wiki52poke.ChampionsClient`（`SnapshotClient`） | 默认 1.5s，`data/raw/wiki52poke/{cache_key}.json` |
| **[pokechamdb.com](https://pokechamdb.com/)**（使用率源） | Champions 排位对战排名及招式/道具/特性/性格/队友/EV 分布（JSON snapshot） | `source/pokechamdb.Client`（`SnapshotClient`，优先 curl / brotli） | 默认 4s，`data/raw/pokechamdb/{cache_key}.json` |

**数据库写入**：图鉴、招式、进化、学习表、场地效果仍通过 `backend/internal/crawler/pg_driver.go`（`pgx-rebind`）做增量 DML。Champions 赛制与使用率由 CLI 交给 `service.ChampionsSync` / `service.UsageSync`，经 `internal/store` 写入 PostgreSQL 16。

---

## 二、模块四层结构

```text
backend/
├── cmd/crawler/main.go                  [L4 CLI 调度层] Cobra 子命令与参数组装管道
└── internal/crawler/
    ├── constants.go / text.go / urls.go [L1 基础工具层] 常量、NFKC/OpenCC 简体转换、URL 构造（纯函数）
    ├── form_rules.go + form_name_rules.json [L1 形态规则] //go:embed 嵌入，形态英文名与 form_type 的唯一规则来源
    ├── fetcher.go                       [L1 网络与缓存] PageFetcher（52Poké 页面，缓存优先）
    ├── snapshot_client.go               [L1 网络与缓存] SnapshotClient（Champions / pokechamdb，缓存优先）
    ├── parser_pokemon.go                [L2 解析层] 宝可梦列表/详情/形态/属性/种族值/特性解析
    ├── parser_pokemon_images.go         [L2 解析层] 形态图片匹配（_form_hints）
    ├── parser_evolution.go              [L2 解析层] 进化链解析
    ├── parser_learnset.go               [L2 解析层] 世代招式学习表解析
    ├── parser_catalog.go                [L2 解析层] 招式/特性/道具/场地效果列表与详情解析
    ├── parser_champions.go              [L2 解析层] Champions 赛季/赛制/道具解析
    ├── parser_usage.go                  [L2 解析层] pokechamdb JSON snapshot 解析
    ├── db.go / pg_driver.go             [L3 写库层] OpenDB、VerifySchemaTables、双库事务辅助
    ├── upsert_pokemon.go                [L3 写库层] 宝可梦/形态/子表/进化链/招式学习表 upsert
    ├── upsert_catalog.go                [L3 写库层] 招式/特性/道具/场地效果 upsert
    ├── form_items.go                    [L3 写库层] 形态必需道具（Mega 石/原始回归等）绑定刷新
    └── source/
        ├── wiki52poke/champions_client.go Champions 页面抓取，实现 service.ChampionsSource
        └── pokechamdb/client.go           使用率 snapshot 抓取，实现 service.UsageSource
```

### 层间调用硬规则
1. **Parser 不写库**：`parser_*.go` 只做 HTML / JSON → Go struct 转换，不持有 `*sql.DB`。
2. **Upsert 不解析 HTML**：`upsert_*.go` 只接收结构体做事务 DML，不依赖 `goquery`。
3. **Fetcher 是网络唯一入口**：所有外部请求必须走缓存优先流程，不绕过缓存与限速。
4. **CLI 是唯一管道调度者**：开发测试优先使用 `--dry-run`、`--limit`、`--pokemon`、`--name`。

---

## 三、全部 12 个 CLI 子命令与常用参数

### 全局通用标志

| 参数 | 环境变量 | 说明 |
| --- | --- | --- |
| `--database-url URL` | `DATABASE_URL` | PostgreSQL 连接串（必填） |
| `--raw-dir PATH` | `RAW_DIR` | 页面缓存目录（默认 `../../backend/data/raw`） |
| `--refresh-raw` | — | 忽略本地缓存强制重新抓取 |
| `--dry-run` | — | 仅解析并输出摘要，不写数据库 |

### 子命令一览

| 子命令 | 作用 | 常用筛选参数 / 说明 |
| --- | --- | --- |
| `catalog` | 采集招式、特性、道具详情与世代变更 | `--moves`/`--abilities`/`--items`、`--move-limit`/`--ability-limit`/`--item-limit`、`--name` |
| `pokemon` | 采集宝可梦列表、详情、形态、种族值、属性、特性、图片（自动刷新 `form-items`） | `--start-dex`、`--end-dex`、`--limit`、`--pokemon` |
| `pokemon-abilities` | 仅基于已缓存页面刷新宝可梦特性关联 | 同 `pokemon` 筛选参数 |
| `evolution` | 采集并写入宝可梦进化链 | 同 `pokemon` 筛选参数 |
| `form-changes` | 根据已有形态推导 Mega / 超极巨化形态变化链 | 支持 `--dry-run` |
| `form-items` | 刷新 `pokemon_forms.required_item_id`（Mega 石/原始回归等） | 支持 `--dry-run` |
| `learnsets` | 采集各世代可学招式表（最耗时） | 同 `pokemon` + `--generations 1,9`（`99`=Champions） |
| `champions` | 采集 Champions 赛季与赛制。赛季走 `ChampionsSeasonSyncService`，赛制和道具走 `ChampionsSyncService`；同时指定时先写赛制再写赛季 | 支持 `--scopes`、`--force`、`--allow-shrink`、`--refresh-raw`、`--dry-run` |
| `field-effects` | 采集天气/场地/异常状态/场侧/全场效果与世代记录 | 支持 `--name`、`--dry-run` |
| `usage` | 从 pokechamdb 采集排位使用率（纯 ID 写库；未匹配条目跳过并按分类记入日志与各赛制 `results[].unmatched`） | `--season latest\|M-8,M-9`、`--format all\|single\|double`、`--limit`、`--pokemon`、`--interval` |
| `all` | 依次执行 52Poké 全量管道（不含 `usage`，勿随意运行） | 可配合 `--no-champions` 与各类 limit 参数 |

### 常用调试命令

```bash
cd backend

# 查看帮助
go run ./cmd/crawler --help

# 小范围干跑（不写库，需通过 DATABASE_URL 连接 PostgreSQL）
go run ./cmd/crawler --dry-run pokemon --pokemon 皮卡丘
go run ./cmd/crawler --dry-run learnsets --pokemon 喷火龙 --generations 9
go run ./cmd/crawler --dry-run usage --season M-2 --format double --limit 5

# 生产容器内定时采集使用率直写 PostgreSQL
docker compose exec api localdex-crawler usage --season M-2 --format double
```

---

## 四、关键采集与数据质量规范

1. **简体中文优先 + 文本清理**：
   - 52Poké 请求自动附加 `?variant=zh-hans` 获取语义级简体译名，再由 OpenCC（`github.com/longbridgeapp/opencc`）做字符级兜底。
   - 统一执行 NFKC 标准化（全角转半角）、压缩连续空白、去除 `[编辑]` 等维基标注。
2. **形态规则与 `name_en` 保护**：
   - `backend/internal/crawler/form_name_rules.json` 定义 `formTypeKeywords`（`megaPatterns`、`gmaxPatterns`、`keywordMap`）及英文形态名推导规则，由 Go 爬虫 `//go:embed` 读取，是形态英文名与 `form_type` 的唯一规则来源。
   - `upsertPokemonFormsTx` 对 `name_en` 有保护机制：若库中已有非空 `name_en` 而本次解析为空，保留库中现有值不覆盖。
3. **Upsert 幂等与外键容错**：
   - 严禁使用 `INSERT OR IGNORE` 跳过需更新的记录；使用 `COALESCE` 避免空值覆盖已有非空字段。
   - 招式学习表写入若遇未收录招式，自动创建占位记录；特性关联查不到 `ability_id` 时保留 `ability_name_zh` 冗余字段。
4. **pokechamdb 译名别名映射与未匹配记录**：
   - 站内少量简体/日文译名与 52Poké 不一致（如 `仆斩将军 → 仆刀将军`、`谜拟Ｑ → 谜拟丘`、`流氓熊猫 → 霸道熊猫`），统一在 `backend/internal/service/usage_resolver.go` 中的 `UsageNameZhAliases`、`UsageSlugFormOverrides` 与 `UsageJaAliases` 维护。
   - `champions_usage_*` 全部采用纯 ID 约束；无法匹配主表 ID 的条目不会写入数据库，而是按 `pokemon` / `partners` / `moves` / `items` / `abilities` / `natures` 分类去重记录在同步日志与对应赛制的 `results[].unmatched`（`/status` 可见）中，补齐别名后重跑 `usage` 同步即可自动补全。
5. **图片 URL 规范化**：
   - 还原 Wiki `/thumb/` 缩略图路径为原图；过滤站内通用图标；宝可梦每形态采集 `official`/`shinyOfficial`/`sprite`/`shinySprite` 四类，道具优先选择 `Bag_` 图标。

---

## 五、演进规划

关于将 `move_flags`、`*_battle_effects`、`field_effect_modifiers/sources` 这 6 张表从历史手工 seed 演进为「规则优先 + AI 结构化解析」自动提取的完整方案，已独立整理至 [`../backlog/effects-extraction-plan.md`](../backlog/effects-extraction-plan.md)。
