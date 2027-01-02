# 待办事项与演进总览（AI Agent 任务调度表）

> **权威入口**：本文档将分散在审查记录、功能规划与爬虫演进中的所有有效待办去重汇总并统一编号。
> **待办闭环**：开始新需求前先核对本目录（与本次**一致**的 `[ ]` 条目一并完成并勾选，**相似或相关**的先询问用户）；每次需求或改造收尾时，凡有**遗留未完成项、约定后续进行的事项或顺带发现的新问题**，必须同步登记回本表（部分完成则更新原条目剩余项）并在回复中告知用户。主动认领时按优先级从上到下挑选 `[ ]` 条目。规则全文见 [`../../AGENTS.md`](../../AGENTS.md) 第三节第 7 条。

---

## 一、编号体系与优先级说明

- **前缀分类**：
  - `BUG-*`：已验证的正确性缺陷 / 查询一致性问题（优先修复）
  - `FEAT-*`：面向对战玩家的新功能与体验升级
  - `DATA-*`：数据库 Schema、历史数据补全与爬虫自动化演进
  - `ARCH-*`：架构治理、性能与工程基础设施优化
- **优先级**：`P1`（近期高优） > `P2`（中期规划） > `P3`（长期演进）

---

## 二、待办总表（按优先级与分类）

### 2.1 缺陷与正确性修复（`BUG-*`）

> 详细根因分析与实库证据见 [`review-db-and-logic.md`](./review-db-and-logic.md)。

| 状态 | ID | 优先级 | 任务描述 | 涉及路径 | 验证命令 |
| :---: | :---: | :---: | --- | --- | --- |
| `[x]` | **BUG-01** | P1 | `GetPokemonByAbility` 改为形态级反查（采用方案 A：排除 `gigantamax` 并折叠与默认形态同属性/同隐藏标记的纯外观 `alternate` 形态，保留 Mega/原始/地区/异属性等形态；备选方案 B 已记录），返回 `formId`/`formType`/`formName` 与对应形态图，Web 与小程序支持形态展示与跳入指定形态 | `backend/internal/{store,service}/`, `frontend/{shared-types,web,miniprogram}/` | `make test-go && make test-web` |
| `[x]` | **BUG-02** | P1 | 修复 `ListMoves` / `ListAbilities` 的 `generation` 筛选语义，改按主表 `introduced_generation` 过滤（替代仅覆盖有差异文本的 `*_generation_records`） | `backend/internal/store/catalog.go` | `cd backend && go test -v ./internal/store/... ./internal/api/...` |
| `[x]` | **BUG-03** | P1 | Store/Service 查询一致性全部修复：(1) `GetPokemonCardPosition` 分支对齐 `ListPokemon`（`sort=usage`/`speed`）；(2) `ListPokemon` & `GetPokemonEvolution` 属性/特性查询固定当前世代；(3) `FindChampionsUsagePokemon` 无 `formId` 时补 `ORDER BY rank ASC, form_id ASC` 稳定排序、`PokemonUsageData` 透出 `formId`，且 `GetPokemonUsage` 队友组装已直接按 `rank ASC` 顺序映射（消除旧 `teammateMap` ID 冲突） | `backend/internal/service/champions_usage.go`, `backend/internal/store/champions_usage.go` | `cd backend && go test -v ./internal/service/... ./internal/store/...` |
| `[x]` | **BUG-04** | P1 | 伤害计算包装层与 `smogon_bundle.js` 准确性改进：已同步 `FakedPlains/damage-calc` 至上游最新（`v0.12.1` / Champions Reg M-C & M-D，保留 `Last Respects` 5050 上限）并重编 `smogon_bundle.js`；适配 `#805` 超极巨化与 `DynamaxFlag`、修复 `defenderHp`/`abilityOn` 默认值/特性道具免疫 `typeEffectiveness`/固定多段/多鳞多段速算/前端性格 `natureId` 同步、`DamageCalcResult` 透出运行时 `moveType`/`moveCategory`/结构化 KO 字段并在前端消费 | `scripts/build-smogon-bundle.mjs`, `backend/internal/{battle,service,store}/`, `frontend/{shared-types,web}/` | `make build-smogon-bundle && make test-go && make test-web` |
| `[ ]` | **BUG-05** | P1 | 补齐 pokechamdb 使用率别名映射：~~已在 `internal/datasync/usage_resolver.go` 新增 `UsageCatalogZhAliases`（`诅咒之符→咒术之符`、`诅咒之躯→咒术之躯`、`引爆→诱爆`）并补齐单测~~（代码已完成）；剩余：在测试/生产库触发重跑 `usage-sync` 补全此前跳过的条目 | `backend/internal/datasync/usage_resolver.go` | `cd backend && go test -v ./internal/datasync/...` + 实库 `usage-sync` |
| `[ ]` | **BUG-06** | P2 | 修复微信小程序 `npm run build:weapp` 编译报错：`babel-loader` 解析 `frontend/shared-types/src/constants.ts` 第 12 行泛型箭头函数 `<V>(...)` 报 `SyntaxError: Unexpected token`（排查小程序 `SafeImage` 改动验证时顺带发现） | `frontend/miniprogram/`, `frontend/shared-types/src/constants.ts` | `cd frontend && npm run build:weapp` |

### 2.2 产品功能演进（`FEAT-*`）

> 详细用户场景与交互设计见 [`feature-roadmap.md`](./feature-roadmap.md)。

| 状态 | ID | 优先级 | 任务描述 | 涉及路径 | 验证命令 |
| :---: | :---: | :---: | --- | --- | --- |
| `[ ]` | **FEAT-01** | P1 | **KO 分析器重构为环境主流对局分析**（旧前端 KO 页面已下线，详页攻/守速算已收口至 `POST /api/battle/damage/quick`，原泛用 `/battle/damage/batch` 已移除）：待结合 `ARCH-07` 完成伤害计算与缓存专项重新设计后，重构环境主流对局分析体验（一键导入赛季 TOP N 主流配置、导入我方盒子/队伍、补全世代/单双打/天气/场地/双墙/太晶配置） | `backend/internal/{api,service,battle}/`, `frontend/web/src/` | `make test-go && make build-web && make test-web` |
| `[ ]` | **FEAT-02** | P1 | **交互式速度线对比器（Speed Tiers）**：~~宝可梦详情页环境速度线联动（新增 `GET /champions/seasons/:id/speed-meta` 聚合赛季真实热门性格/速度 SP/围巾/特性分布，前端 `SpeedTierPanel` + `speedTierModel.ts` + `useSpeedTierPool.ts` 按「热门配置/极速线/满速线/0速线」四视角聚焦展示紧追目标、分水岭已超越徽章网格、多维加成/戏法空间、多场景收益统计及一键最小 EV/SP 精准调速）~~（已完成）；剩余：独立 Speed Tiers 工具入口（支持手输任意速度实数或选盒子宝可梦独立对比） | `backend/internal/{api,service}/`, `frontend/shared-types/`, `frontend/web/src/{utils/speedTierModel.ts,hooks/useSpeedTierPool.ts,components/pokedex/SpeedTierPanel.tsx}` | `make test-go && make build-web && make test-web` |
| `[ ]` | **FEAT-03** | P1 | **高级组合筛选（“找拼图”多维检索）**：支持多招式 AND + 特性 + 防御抗性 + 种族值区间 + Champions 赛制可用池组合查询 | `backend/internal/store/pokemon_list.go`, `backend/internal/api/`, `frontend/web/src/pages/PokedexPage.tsx` | `make test-go && make build-web && make test-web` |
| `[ ]` | **FEAT-04** | P1 | **升级属性克制表**：双属性防御查询（含特性/太晶修正）+ 1–4 招式打击面与盲点宝可梦检索 | `frontend/web/src/components/TypeChartDropdown.tsx` | `make build-web && make test-web` |
| `[ ]` | **FEAT-05** | P2 | **EV / SP 反推与综合耐久优化器**：给定剩余总量求解最优 HP/Def/SpD 配比（含 16n-1 等阈值提示），及按目标确一/确耐反推最小投入 | `backend/internal/battle/`, `backend/internal/api/`, `frontend/web/src/` | `make test-go && make build-web && make test-web` |
| `[ ]` | **FEAT-06** | P2 | **伤害计算器进阶**：双打集火 / 连续两招联合击杀概率、固定关键对局（Pin Calcs）侧边栏实时联动 | `frontend/web/src/pages/DamagePage.tsx`, `frontend/web/src/components/damage/` | `make build-web && make test-web` |
| `[ ]` | **FEAT-07** | P2 | **实战选出辅助（Team Preview 6v6 速查面板）**：双方 12 只速度线同屏对比 + 对手赛季主流配置摘要 + 点击跳入伤害计算器 | `frontend/web/src/` | `make build-web && make test-web` |
| `[ ]` | **FEAT-08** | P2 | **环境 Meta 仪表盘与多赛季趋势**：热门双人/三人 Core 组合、全局道具/招式/特性热榜、跨赛季排名涨跌榜 | `backend/internal/store/champions.go`, `backend/internal/api/`, `frontend/web/src/` | `make test-go && make build-web && make test-web` |
| `[ ]` | **FEAT-09** | P2 | **微信小程序功能对齐**：优先同步 Champions 对战数据（BattleTab）、速度线列表、队伍属性联防概览，以及伤害计算页（补齐 Champions Gen 0/SP 模式、形态/特性/道具选择器与后端结构化 KO/运行时 `moveType` 展示） | `frontend/miniprogram/` | `cd frontend && npm run build:weapp` |
| `[x]` | **FEAT-10** | P2 | **详情页排名趋势支持跨赛季与规则维度**：已扩展 `GET /pokemon/:id/usage/history` 支持 `scope=season\|regulation\|all`（SQL `LIMIT` 窗口裁剪 + 单表 `GROUP BY` 真实全赛季摘要 `seasons`，逐点返回 `seasonId`/`seasonCode`/`regulationCode`），前端 `UsageRankPanel` 已接入本季/同规则/全部赛季切换、跨赛季分段底色与边界线、缺席空窗虚线桥接及各赛季完整表现摘要条 | `backend/internal/{store,service,api}/`, `frontend/shared-types/`, `frontend/web/src/components/pokedex/UsageRankPanel.tsx` | `make test-go && make build-web && make test-web` |
| `[ ]` | **FEAT-11** | P3 | **顶栏右侧工具区扩展主题与多语言切换**：基于顶栏重构预留的 `.top-nav-utilities` 右侧工具位，后续接入浅色/深色主题切换与中/英/日多语言切换功能 | `frontend/web/src/App.jsx`, `frontend/web/src/styles/{base.css,nav.css}` | `make build-web && make test-web` + 浏览器视觉回归 |
| `[ ]` | **FEAT-12** | P3 | **SEO 进阶：单宝可梦/单条目持久详情 URL、动态 Sitemap 与横版 OG 封面图**（来源：2026-12-27 Web SEO 挡位 A 改造约定后续项）：(1) 为宝可梦详情（如 `/pokedex/:id`）及招式/特性/道具提供持久可分享 URL 与实体级动态 TDK/Canonical，不再选中后抹回列表路径；(2) 补充生成覆盖全图鉴条目的动态 `sitemap.xml` 及按需边缘 meta 注入方案；(3) 制作 `1200×630` 专属横版社交分享封面图（`og-cover.png`）替代正方形 `site-icon.png` | `frontend/web/src/{utils/router.ts,pages/,seo/}`, `frontend/web/public/assets/` | `cd frontend && npm run check:web && npm run build:web` + 浏览器实测 |

### 2.3 数据模型与爬虫演进（`DATA-*`）

> 详见 [`review-db-and-logic.md`](./review-db-and-logic.md) 第三章与 [`effects-extraction-plan.md`](./effects-extraction-plan.md)。

| 状态 | ID | 优先级 | 任务描述 | 涉及路径 | 验证命令 |
| :---: | :---: | :---: | --- | --- | --- |
| `[ ]` | **DATA-01** | P1 | **重构 `evolution_chains`**：~~已完成 Schema（`from_pokemon_id NOT NULL`、`CHECK (from_pokemon_id <> to_pokemon_id)`、`UNIQUE NULLS NOT DISTINCT`）与幂等迁移脚本 `003_generation_version_and_comments.sql`；`ParseEvolutionChain` 支持多表地区进化小节与小节边界隔离；`EvolutionSyncService` 改为事务内非破坏性家族归并（保留既有兄弟/地区分支并基于完整合并家族重算规范 `chain_id = MIN(pokemon_id)`，修复空过滤误写全库、跨事务删边及定向/部分失败抹除兄弟分支）；`Service.GetPokemonEvolution` 改为查询时从 `pokemon_forms` + `items` 动态组装 Mega/超极巨/原始回归/合体/究极爆发（含多基础形态挂载与 `stage = baseStage + 1`），消除分支家族断链~~（代码与迁移脚本已完成）；剩余：在测试/生产 PostgreSQL 执行 `003_generation_version_and_comments.sql` 完成存量数据去重与约束落地 | `backend/schema/`, `backend/internal/{source/wiki52poke,store,datasync,service,worker}/` | `make test-go` + 实库执行 `003_generation_version_and_comments.sql` |
| `[ ]` | **DATA-02** | P2 | **战斗与场地效果 6 张表自动化提取**：历史 SQLite seed（`gen-seed-sql.py` 与 `scripts/seed-*.sql`）已删除，仓库不再保留手工数据副本。Phase 1 实现 `move_flags` 纯规则解析与事务写库；Phase 2 实现 OpenAI 兼容 Structured Output + Validator 与 Worker 原子任务，从 52Poké 页面回填这 6 张表 | `backend/internal/{source/wiki52poke,datasync,worker}/` | `cd backend && go test -v ./internal/source/... ./internal/datasync/... ./internal/worker/...` |
| `[ ]` | **DATA-03** | P2 | **形态与招式元数据深化**：~~`ability/item/field_effect_generation_records` 唯一约束纳入 `game_version_code`~~（已完成，见 `003_generation_version_and_comments.sql`）；~~形态级 `category`/`height_m`/`weight_kg`/`introduced_generation` 已下沉到 `pokemon_forms` 并接入解析/API/Web/小程序展示~~（已完成，见 `003_generation_version_and_comments.sql`，待实库执行迁移并按需触发 `pokemon-sync` 回填多形态数据）；剩余：`moves` 补充 `priority`/`target`/`crit_rate`（待未来算伤内置化时结合 `ARCH-07` 一并评估） | `backend/schema/`, `backend/internal/{source/wiki52poke,datasync,service,store}/`, `frontend/shared-types/` | `make test-go && make test-web` |
| `[ ]` | **DATA-04** | P2 | **补齐跨世代形态属性与特性变化**：~~宝可梦详情页跨世代属性变更（皮可西/小磁怪/洛托姆等 `ExtractTypeChanges` + `ReplacePokemonFormMainlineTypes`）与普通/隐藏特性替换变更（耿鬼/闪电鸟等 `ExtractAbilityChanges` + 多段 `buildMainlineFormAbilityRows`）已完成~~（待实库按需重跑 `pokemon-sync` 回填）；剩余可选子项：从特性详情页反采“后续世代新增第二普通特性”（如大嘴鸥 Gen 7 新增降雨、煤炭龟新增日照）的生效世代 | `backend/internal/source/wiki52poke/parser_pokemon_history.go`, `backend/internal/datasync/sync_pokemon.go` | `cd backend && go test -v ./internal/source/... ./internal/datasync/...` |
| `[ ]` | **DATA-05** | P2 | **Schema 约束与高频索引优化**：~~修复 `pokemon_form_{stats,types,abilities}` 可空 `generation_start` `UNIQUE` 陷阱（已统一为非空 `generation + game_version_code`）、补 `items.name_zh` UNIQUE 并补全全库 34 张表 `COMMENT`~~（已完成，见 `003_generation_version_and_comments.sql`）；~~Store 写库防御性归并 `game_version_code` 及幂等归并迁移（已合入 `003_generation_version_and_comments.sql`）~~（代码与迁移脚本已完成，待测试/生产库执行 `003_generation_version_and_comments.sql`）；剩余：治理 `moves`/`abilities` 的 `introduced_generation` 索引、优化 `champions_usage_pokemon` 与 `pokemon_moves`（归一化 `game_version_code`）复合索引 | `backend/schema/`, `backend/internal/store/` | `make test-go` + 实库执行 `003_generation_version_and_comments.sql` |
| `[x]` | **DATA-06** | P1 | **Champions 新规则与新世代（Gen 10+）统一增量同步体系 & 废弃 Crawler CLI**（来源：2026-12-31 规则更新与任务编排架构设计）：已完成全 4 阶段及架构分层加固——(1) **Phase 1A/1B**：统一 `(generation, game_version_code)` 快照键与全库 34 表注释，修复 Champions 形态回退/历史赛制道具覆盖、清除 Gen 9/`#1025` 硬编码、支持无编号新特性与无特性 Mega 形态；(2) **Phase 2**：`internal/scheduler` 新增无 Cron 手动任务与 `RunJobSync` 编排原语，`internal/store` 补齐 8 类实体单表 GORM 原子写库与占位/无编号招式及特性转正迁移，`internal/datasync` 独立承载 8 个单实体原子同步与 Champions/使用率同步（与 `internal/service` 在线读/算彻底物理隔离）；(3) **Phase 3**：`internal/worker` 注册全部 8 个原子 Job、新增 `dex-sync-pipeline` 依赖编排任务，升级 `champions-regulation-sync` 自动补齐缺失实体/Z-A 新特性/Mega 石/`gen=99` 招式表与 `dataGaps` 巡检；(4) **Phase 4**：零 DB 数据源迁至 `internal/source/{snapshot,wiki52poke,pokechamdb}` 并由 `TestBinaryDependencyBoundaries` 静态守护双二进制依赖边界，彻底移除 `cmd/crawler`、`internal/crawler`、`gocolly/colly` 依赖及 `Makefile` crawler 目标，同步更新全量架构文档与归档 `crawler-legacy.md` | `backend/internal/{store,datasync,service,scheduler,worker,source}/`, `Makefile`, `AGENTS.md`, `docs/` | `make test-go && make test-web` |

### 2.4 架构治理与工程优化（`ARCH-*`）

| 状态 | ID | 优先级 | 任务描述 | 涉及路径 | 验证命令 |
| :---: | :---: | :---: | --- | --- | --- |
| `[ ]` | **ARCH-01** | P2 | **消除跨语言重复常量**：参照 `form_name_rules.json` 抽出性格/世代/游戏版本共享 JSON 单源，由 Go `//go:embed` 与 `frontend/shared-types` 共用 | `backend/internal/`, `frontend/shared-types/` | `make test-go && make test-web` |
| `[x]` | **ARCH-02** | P2 | **Goja VM 池有界化、异常安全与超时保护**：已将 `sync.Pool` 替换为可配容量有界槽位池（默认 1，`BATTLE_VM_POOL_SIZE`）并启动预热；仅 `ctx.Done()` 超时中断、`panic` 或非 JS 运行时错误销毁污染 VM 并归还空槽位，普通无状态 JS 业务异常复用热 VM | `backend/internal/battle/engine.go`, `backend/cmd/api/main.go` | `cd backend && go test -v ./internal/battle/...` |
| `[ ]` | **ARCH-03** | P2 | **检索体验与写库性能增强**：~~API 轻量只读内存缓存（名称/修正/使用率/搜索/ResolveNames 索引）已完成~~；剩余：图鉴属性筛选明确 AND/OR 与异形态匹配、`GetPokemonByMove` 支持形态展示、`GlobalSearch` 精确>前缀>包含排序、`UpsertPokemonMoves` 事务内预缓存 | `backend/internal/{store,service,api}/` | `make test-go` |
| `[ ]` | **ARCH-04** | P3 | **数据库增量 Schema 迁移机制**：引入 `backend/schema/migrations/` 编号迁移（配合 `schema_migrations` 表），支撑生产 PostgreSQL 安全执行 `ALTER TABLE` | `backend/schema/`, `backend/cmd/migrate/` | 本地 PG 迁移演练 |
| `[ ]` | **ARCH-05** | P3 | **前端与 CI 工程优化**：~~`unifiedApi` 轻量请求缓存与并发去重~~（已完成：只读 GET 45s 有界 LRU 缓存、在途并发去重与独立 Abort 隔离）；剩余：评估 `helpers.ts` 与 `shared-types` 去重；在保持 Linux native binding 兼容的前提下评估 CI lockfile 锁定方案 | `frontend/web/src/utils/`, `.github/workflows/build-and-deploy.yml` | `make build-web && make test-web` |
| `[ ]` | **ARCH-06** | P2 | **治理 `nav.css` 全局裸标签样式污染**：将 `frontend/web/src/styles/nav.css` 中作用于全站的裸 `button` / `button.secondary` / `input` / `select` / `textarea` 规则逐步收敛到显式公共按钮与表单类（如 `shared-btn*`），消除新组件漏写 `padding: 0` 或 class 时隐式继承旧样式的隐患（由队伍空态按钮违和与侧栏三点按钮错位问题暴露） | `frontend/web/src/styles/{nav.css,shared.css}`, `frontend/web/src/` | `make build-web && make test-web` + 浏览器全页回归 |
| `[ ]` | **ARCH-07** | P1 | **伤害计算与多级缓存体系专项重新设计**（来源：1C1G 线上 OOM/530 事故与 KO 页面下线后的后续规划）：~~已完成 `/battle/damage*` 每 IP 限流（`42900`）与 Service 入口短超时（单算 5s / 速算 12s），以及目录/反查列表接口默认分页兜底（`limit=40`）并补齐前端遗漏调用点~~；剩余：(1) 评估伤害计算纯 Go 化或服务端/前端双层缓存、热点对局结果缓存；(2) 设计统一的分层缓存与同步后失效机制（API 内存缓存、HTTP/Cloudflare 边缘缓存、前端请求去重缓存） | `backend/internal/{battle,service,api}/`, `frontend/web/src/` | `make test-go && make build-web && make test-web` |
| `[x]` | **ARCH-08** | P1 | **全站统一 JSON 响应信封与全 200 状态码模式**：除 `/health` 与二进制 `/image-proxy` 外，所有 JSON 接口统一返回 HTTP `200` + `{ code, msg, data }`，所有列表包装为 `{ list, ... }`，查无数据返回 `code: 0` + `data: null` / `{ list: [] }`，500 错误统一脱敏；Web `unifiedApi`、微信小程序 `api.js` 及文档/单测已全量同步 | `backend/internal/api/`, `frontend/{shared-types,web,miniprogram}/`, `docs/architecture/api.md` | `make test-go && make build-web && make test-web` |
| `[ ]` | **ARCH-09** | P2 | **`UpsertAndPrune*` 显式空快照清空语义**（来源：2026-12-26 代码质量加固，本次按约定保持“仅非空时执行”并修正了 `champions_sync` 空池误报 `Changed`）：未来如业务需要支持“可信空快照清空旧子表”，再为 8 个 `UpsertAndPrune*` 引入显式 `PruneOptions{AllowEmptyDelete}` 参数区分可信空快照与异常空输入 | `backend/internal/store/{champions.go,champions_usage.go}`, `backend/internal/datasync/{champions_sync.go,usage_sync.go}` | `cd backend && go test -v ./internal/store/... ./internal/datasync/...` |
| `[ ]` | **ARCH-10** | P3 | **Web 端 TS 渐进收紧与 Hooks/组件交互测试补全**（来源：2026-12-26 代码质量加固，本次已接入 `eslint-plugin-react-hooks` 并补齐 `teamStorage` / `damageCalculation` 单测）：后续将存量 `.jsx/.js` 渐进迁移至 TypeScript，逐步开启 `strictNullChecks` / `strict`，并评估引入轻量 DOM 测试覆盖核心 React Hooks 交互 | `frontend/web/tsconfig.json`, `frontend/web/src/` | `cd frontend && npm run check:web && npm run build:web` |
| `[ ]` | **ARCH-11** | P3 | **CSS 样式文件名与内容对齐清理**（来源：2027-01-02 代码规模与规范核查顺带发现）：当前 `frontend/web/src/styles/responsive.css` 实际承载道具页 `.it-*` 样式、`items.css` 承载招式页 `.mv-*` 样式，后续在不改变 `index.css` 层叠顺序的前提下对齐文件名与模块职责 | `frontend/web/src/styles/{index.css,responsive.css,items.css,moves.css}` | `make build-web` + 浏览器全页视觉回归 |
| `[ ]` | **ARCH-12** | P2 | **Docker 运行时容器切换非 root 用户并移除镜像层默认凭据**（来源：2027-01-02 全栈安全审计，按用户确认暂缓）：在 `backend/Dockerfile` 与 `backend/Dockerfile.worker` 的 Alpine 运行阶段创建固定 UID/GID（如 `10001:10001`）非特权用户并切换 `USER`，移除镜像层硬编码的 `DATABASE_URL`/`ALLOWED_ORIGINS=*` 默认环境变量；同时配套线上已存在命名卷（`api_cache`/`worker_raw`）一次性 `chown` 升级指引与 `docs/architecture/deployment.md` 同步 | `backend/{Dockerfile,Dockerfile.worker}`, `docs/architecture/deployment.md` | Docker 镜像构建 + 非 root 挂载卷读写演练 |
| `[ ]` | **ARCH-13** | P3 | **超长核心源码文件按领域职责拆分**（来源：2027-01-02 全栈代码架构评估）：将超出 600 行上限的核心文件按高内聚职责逐步拆分——后端 `service/battle.go` (1014 行)、`service/battle_format.go` (833 行)、`store/champions_usage.go` (777 行)、`scheduler/scheduler.go` (759 行)；前端 `pages/TeamsPage.jsx` (801 行)、`pages/DamagePage.tsx` (690 行)、`components/Skeleton.tsx` (684 行)、`hooks/usePokemonEditorData.js` (681 行) | `backend/internal/{service,store,scheduler}/`, `frontend/web/src/{pages,components,hooks}/` | `make test-go && make build-web && make test-web` |

---

## 三、已完结近期里程碑（供上下文参考，勿重复实施）

- `[x]` **Go 独立后端与前后端拆分重构**：完成 Go Gin + GORM（PG 16 / SQLite）+ Goja 伤害引擎 + Colly Go 爬虫 + `localdex-migrate` + 前后端独立 Docker 镜像与 `docker-compose.yml` 编排，移除 Cloudflare/Hono/Drizzle/Python 爬虫。
- `[x]` **爬虫 DDL/DML 边界治理**：统一 `backend/schema/` 为唯一 DDL 来源，移除爬虫内建表/删表/清表逻辑，改为纯 DML 增量 upsert + 只读表校验。
- `[x]` **数据与计算 P0 Bug 清零**（2026-12-08 审查 8 项全部完成，详见 [`review-db-and-logic.md`](./review-db-and-logic.md)）：性格表修复、异形态单属性副属性污染修复、伤害计算星晶/冰雹/分类传参修复、异形态 `name_en` 与 92 个缺失种族值补全、`ShinyImage` 键名修复、learnset 翻页形态回退修复、`pushModifierFactor` 方向修复、脱壳忍者 HP=1 特例修复。
- `[x]` **对战闭环第一批功能**（详见 [`feature-roadmap.md`](./feature-roadmap.md)）：队伍综合分析面板（联防/打击面/速度轴/赛制校验）、Showdown/Pokepaste 导入导出与分享长图、使用率主流配置直通伤害计算器与盒子、伤害结果 16 乱数与 KO 概率展示。
- `[x]` **旧优化计划中已落地的通用项**：Web `React.lazy` 页面分包、`ALLOWED_ORIGINS` CORS 白名单、`DamagePage` 场地状态收拢（`useFieldState`）、`POST /battle/damage` 请求体验证。
