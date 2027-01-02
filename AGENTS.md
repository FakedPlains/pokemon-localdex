# Pokemon LocalDex — AI Agent 工作规则与总入口

> 本文件适用于整个仓库，是 AI Agent 开展任何工作的首要入口。
> 详细架构、工程细则与待办清单均已按主题拆分为独立文档，总索引见 [`docs/README.md`](docs/README.md)。
> 若子目录新增局部 `AGENTS.md`，编辑该子目录时优先遵守最近规则并叠加本文件不冲突部分。

---

## 一、任务路由（先查再改）

开始代码检索、开发或代码修改前，先按第五节检测 `gitnexus` MCP 连通性（未连接时须先提示并向用户确认是否继续），再按下方第三节第 7 条核对 backlog、按第 8 条查阅公共方法登记，并根据改动范围阅读对应权威文档（**禁止将 `docs/archive/` 下的旧文档当作当前架构依据**），完成调研后严格遵守**第三节第 0 条（方案先行红线）**，先输出技术方案经用户确认后再动手编码：

| 任务场景 | 必读文档 | 改动范围 | 必需验证 |
| --- | --- | --- | --- |
| **了解全局架构 / 部署与网络调整** | [`docs/architecture/overview.md`](docs/architecture/overview.md), [`docs/architecture/deployment.md`](docs/architecture/deployment.md) | `Makefile`, `docker-compose.yml`, `deploy/`, `.github/` | 按涉及服务验证并同步更新 `deployment.md` |
| **Schema / Store / Service 变更** | [`docs/architecture/database.md`](docs/architecture/database.md), [`docs/rules/dev-guidelines.md`](docs/rules/dev-guidelines.md) | `backend/schema/`, `backend/internal/store/`, `backend/internal/service/` | `make test-go` |
| **API 路由 / 中间件 / 图片代理** | [`docs/architecture/api.md`](docs/architecture/api.md) | `backend/internal/api/`, `backend/internal/imageproxy/`, `backend/cmd/api/` | `make test-go` |
| **Worker 定时任务 / 运维探针** | [`docs/architecture/worker.md`](docs/architecture/worker.md) | `backend/cmd/worker/`, `backend/internal/worker/`, `backend/internal/scheduler/`, `backend/internal/datasync/`, `backend/internal/source/` | `cd backend && go test -v ./internal/worker/... ./internal/scheduler/... ./internal/datasync/... ./internal/source/...` |
| **伤害计算引擎 / Smogon Bundle** | [`docs/architecture/overview.md`](docs/architecture/overview.md), [`docs/rules/dev-guidelines.md`](docs/rules/dev-guidelines.md) | `backend/internal/battle/`, `scripts/build-smogon-bundle.mjs` | `cd backend && go test -v ./internal/battle/...` |
| **数据源解析 / 形态规则 / 原子同步** | [`docs/architecture/worker.md`](docs/architecture/worker.md), [`docs/architecture/database.md`](docs/architecture/database.md) | `backend/internal/source/`, `backend/internal/datasync/`, `backend/internal/store/` | `cd backend && go test -v ./internal/source/... ./internal/datasync/... ./internal/worker/...` |
| **Web SPA 页面 / 组件 / 样式** | [`docs/rules/dev-guidelines.md`](docs/rules/dev-guidelines.md), [`docs/architecture/api.md`](docs/architecture/api.md) | `frontend/web/`, `frontend/shared-types/` | `make build-web && make test-web`（UI 改动需浏览器核验） |
| **微信小程序** | [`docs/rules/dev-guidelines.md`](docs/rules/dev-guidelines.md), [`.claude/mvp/design-guide.md`](.claude/mvp/design-guide.md) | `frontend/miniprogram/` | `cd frontend && npm run build:weapp` |
| **认领待办 / 修 Bug / 排期** | [`docs/backlog/INDEX.md`](docs/backlog/INDEX.md) | 按任务条目指定路径 | 按对应模块验证并更新 `docs/backlog/INDEX.md` |

---

## 二、仓库结构与模块边界

仓库采用**前后端独立目录结构**（`backend/` 为独立 Go 1.25+ 模块，`frontend/` 为独立 Node.js 22+ npm workspace）：

- `backend/`：纯 Go 后端与后台同步模块
  - `backend/cmd/api`：纯 Go HTTP API 入口（Cobra，通过 `DATABASE_URL` 连接 PostgreSQL 16；**不托管前端静态资源**）。
  - `backend/cmd/worker`：独立后台定时任务服务薄入口（Cobra，解析全局配置并调用 `internal/worker.New`）。
  - `backend/internal/api`：Gin 路由、HTTP 参数解析、CORS 白名单、Gzip、限流与 HTTP 入口转发（仅依赖 `internal/service` 及无领域/无 DB 的独立基础设施包如 `internal/imageproxy`，严禁导入 `internal/store` 或 `internal/battle`）。
  - `backend/internal/imageproxy`：独立的 52Poké 图片代理与缓存引擎（纯 Go 标准库，零 Gin/DB/领域依赖；提供 URL 规范化、位图魔数检测、单飞并发信号量、流式磁盘伪 LRU 缓存与有界内存负缓存）。
  - `backend/internal/worker`：定时任务应用装配与插件注册层（`worker.go`、`module.go`、`job_*.go`，支持 `jobs.json` 声明式配置，内置 8 个单实体原子同步任务、`dex-sync-pipeline`、`champions-season-sync`、`champions-regulation-sync`、`usage-sync` 共 12 个任务；单向依赖 `internal/scheduler`、`internal/datasync`、`internal/source`，严禁导入 `internal/service` 或 `internal/battle`）。
  - `backend/internal/scheduler`：通用多任务 Cron 调度器与运维探针 HTTP 层（`robfig/cron/v3`，支持无 Cron 手动任务、按任务独立单飞锁、`RunJobSync` 同步编排、`/healthz` `/status` `POST /trigger[/{job}]` 与优雅停机，零业务耦合）。
  - `backend/internal/datasync`：数据同步应用层（8 类单实体原子同步、Champions 赛季/赛制/道具同步及 pokechamdb 使用率同步与名称解析；单向依赖 `internal/store`、`internal/source/*` 与 `internal/utils`，严禁导入 `internal/battle` / `internal/service` / `internal/api`）。
  - `backend/internal/service`：在线读/算业务服务层（跨表内存组装、DTO 映射、全局搜索、Showdown 名称解析及伤害计算参数组装/攻守速算；单向依赖 `internal/store` 与 `internal/battle`，严禁导入 `internal/datasync` 或 `internal/source/*`）。
  - `backend/internal/store`：纯单表 GORM ORM 模型与原子查询/写库层（PostgreSQL 16，全链路锁定 `Asia/Shanghai` 时区，零跨模型调用、零 `internal/battle` 依赖）。
  - `backend/internal/battle`：纯 Goja JS 伤害计算执行引擎（内嵌 `goja` + `//go:embed smogon_bundle.js` + 有界 VM 池，零业务组装与存储依赖）。
  - `backend/internal/source`：零 DB 外部数据源抓取与纯 HTML/JSON 解析层（`snapshot` 通用磁盘快照/限速/解压客户端、`wiki52poke` 解析器与 `form_name_rules.json`、`pokechamdb` 使用率快照客户端；严禁导入 `database/sql`、`gorm`、`internal/store`、`internal/service`、`internal/datasync` 或 `internal/battle`）。
  - `backend/schema/`：DDL 唯一真实来源（`schema.postgres.sql` + `migrations/`，共 34 张表）。
- `frontend/`：前端 npm workspace
  - `frontend/web`：React 18 + Vite Web SPA（输出 `frontend/dist/`）。
  - `frontend/miniprogram`：Taro 4.2.0 + React 18 微信小程序（输出 `frontend/miniprogram/dist/`）。
  - `frontend/shared-types`：共享 TypeScript 类型与常量（`@pokemon-localdex/store-types`）。
- `deploy/`、`docker-compose.yml`、`Makefile`：多服务独立部署（VPS 后端 `db` + `api` + `worker`，Web 前端仅部署至 Cloudflare Pages）与快捷命令。

---

## 三、强约束红线（不可违反）

### 0. 方案先行红线（编码前必确认、方案必落盘）
- **先出方案、落盘确认、再动手**：每次需要进行功能开发、Bug 修复、重构或任何代码修改之前，必须先完成必要调研（含相关文档、backlog、公共方法登记与 GitNexus 影响面分析），针对要更改或实现的内容输出一份清晰的**技术方案**并同步落盘到 [`docs/plans/`](docs/plans/)（统一命名 `docs/plans/YYYY-MM-DD-<topic-slug>.md`，标明状态如 `草案`/`已确认`/`已实施`），附上文档链接向用户确认，获得明确同意后方可开始修改代码。
- **严禁直接改代码**：在用户确认技术方案之前，只允许编写/更新 `docs/plans/` 下的方案文档，**严禁直接编辑源码或执行实质性代码变更**。
- **技术方案要点与持续维护**：应涵盖改动目标与范围、涉及的文件/模块与关键设计、数据/接口兼容性与影响面，以及验证方式；如存在多种实现方案或权衡点，需同步说明并给出推荐选项。讨论定案或实施过程中若设计有调整，须同步回写对应方案文档并在完成后更新状态，方便后续自查与追溯。
- **第一性原理思考，拒绝教条套用旧规范**：制定架构与代码设计方案时，须**先跳出既有文档的惯性束缚，结合当前项目真实体量、依赖方向与工程合理性独立判断**，不得死板套用已过时或不适用于现状的约定。除安全、正确性与依赖锁定等硬底线（如密钥安全、参数化查询、同步任务 DML-only、React 18 锁定、先确认后改代码）不可突破外，若发现 `AGENTS.md` 或 `docs/rules/` 中的结构/分层约定已落后于架构演进，应在技术方案中**主动指出问题并给出更优方案**，经用户确认后在同一改动内同步更新规范文档，让规则随代码架构持续演进（细则见 [`docs/rules/dev-guidelines.md`](docs/rules/dev-guidelines.md) 第四节）。

### 1. 职责边界红线
- 后端严格遵守双入口物理隔离与单向分层：
  - **API 读/算链路**：`cmd/api` → `internal/api`（含独立无 DB `internal/imageproxy`）→ `internal/service` → `internal/store` & `internal/battle`（严禁引入 `internal/datasync`、`internal/source/*` 或 `internal/scheduler`）。
  - **Worker 同步链路**：`cmd/worker` → `internal/worker` → `internal/scheduler` + `internal/datasync` → `internal/store` & `internal/source/*`（物理零导入 `internal/battle` / Goja / `internal/service` / `internal/api`，由单测 `TestBinaryDependencyBoundaries` 静态守护，守住 1C1G 内存预算）。
  - 不得把 SQL 查询、`internal/store` 或 `internal/battle` 引入 `backend/internal/api`；不得在 `backend/internal/store` 中做跨模型组装或引入 `internal/battle` / `internal/service` / `internal/datasync`。
- 不得让 `backend/internal/battle` 直接依赖 SQL、HTTP 或磁盘 I/O；只负责与内嵌 JS 引擎交互，对外入口为 `battle.Eval` / `battle.EvalBatch`（参数组装与 ID 解析收口在 `internal/service/battle.go`）。
- 不得让前端直接访问数据库；Web 请求必须走 `frontend/web/src/utils/api.ts`（`unifiedApi`），小程序必须走 `frontend/miniprogram/src/utils/api.js`。
- 数据同步严格保持四层单向依赖：`backend/internal/source/*` 只做外部抓取与纯 HTML/JSON 解析（零 `database/sql`/`gorm`/`internal/store`/`internal/datasync`/`internal/service` 依赖），`backend/internal/store` 只做纯单表 GORM DML-only Upsert，`backend/internal/datasync` 负责单实体原子同步与 Champions/使用率同步编排，`backend/internal/worker` 负责任务装配与 `RunJobSync` 调度编排。

### 2. 依赖版本锁定红线
- **React 固定为 18.3.1**，严禁升级到 React 19（Taro 4.2.0 依赖 `react-reconciler@0.29.x`）。
- 严禁升级 `@vitejs/plugin-react` 到 `6.x`（依赖 React 19）。
- Taro 固定为 `4.2.0`；Go >= `1.25`，Node.js >= `22`。
- CI 中删除 `frontend/package-lock.json` 后 `npm install` 用于规避 Linux native binding 冲突，未经 CI 回归不得移除。

### 3. 数据模型与查询红线
- **形态优先**：宝可梦属性、种族值、特性、图片挂在 `pokemon_forms` 及其子表；默认形态 `form_type = "default"`（运行时不做字符串模式匹配）；Web 展示层必须通过 `resolvePokemonDisplayVariant()` 解析展示数据。
- **世代/版本快照查询**：形态子表（`pokemon_form_{stats,types,abilities}`）与 `*_generation_records` 统一使用 `(generation, game_version_code)` 非空组合键（`0`=默认/初始基准、`1..N`=自第 N 世代起生效、`99`=Champions 专属口径、`game_version_code=''` 为主系列跨版本通用；`pokemon_moves.game_version_code` 暂仍可空并按 `COALESCE(game_version_code, '')` 去重，归口 `DATA-05` 统一治理）；查主系列最新取 `game_version_code='' AND generation < 99` 中最大 `generation`，避免被历史行或 Champions/特定版本覆盖行污染。战斗/场地多规则明细表暂保留 `generation_start <= gen AND (generation_end IS NULL OR generation_end >= gen)`。
- **ID 优先**：持久引用与 API 请求优先使用数据库数字 ID（形态 `formId` -> `pokemonId` 默认形态 -> 中文名 fallback；实体 `id` -> 中文名 fallback）。招式表请求必须用 `formId` 参数。
- **单表 SQL、批量查询优先与内存组装规范**：`backend/internal/store` 按模型边界拆分纯单表 GORM 模型与原子查询（含分批 `IN (...)` 与 `positionByID` 优化），避免复杂 `JOIN` / `EXISTS` 子查询；**数据库查询层面凡能合并的查询一律优先合并为批量查询**（如按 ID/键集合分批 `IN (...)` 一次取回），严禁循环单查（N+1）或将可合并的同表查询拆成多次 DB 往返；跨表关联组装、排序、过滤与 DTO 映射统一在 `backend/internal/service` 完成。
- **Schema 修改 5 步同步**：`backend/schema/schema.postgres.sql`（及增量 `migrations/`）→ `backend/internal/store/`、`backend/internal/service/`（读/算）与 `backend/internal/datasync/`（同步）对应文件 → `frontend/shared-types/src/` → `backend/internal/source/` 解析适配（如有外部字段变更）→ 文档与多端调用。

### 4. 数据源与同步红线
- 仅使用两个已接入数据源：**52Poké Wiki**（主数据）与 **pokechamdb.com**（Champions 使用率），不引入未审批第三方数据源或手写权威数据。
- **DML-only 写库**：`backend/schema/` 是唯一 DDL 来源；同步写库层严禁 `CREATE/DROP/ALTER TABLE` 或清表，仅执行增量 upsert，严禁对需更新记录使用 `INSERT OR IGNORE`。
- `store.UpsertPokemonForms` 保留已有非空 `name_en` 不被空值覆盖；形态英文名与 `form_type` 规则以 `backend/internal/source/wiki52poke/form_name_rules.json` 为唯一来源，由 `//go:embed` 读取。
- 禁止随意对生产库触发无限制全量同步（如不带过滤的 `dex-sync-pipeline` 写库）；开发验证优先使用 `dryRun: true`、`names`/`pokemon` 定向过滤或 `limit` 限流。

### 5. API、Web 与小程序红线
- **统一 JSON 响应信封与全 200 状态码模式**：API 路由同时挂载 `/` 与 `/api`。除二进制流（`/image-proxy`）及健康探针（`/health`）外，所有接口（含未知路由、入参校验失败、业务异常与系统异常）统一返回 **HTTP `200`** 与固定三字段信封 `{"code": 0, "msg": "success", "data": ...}`：
  - **`code` 与前端行为约束**：`0` 表示成功，非 `0` 表示失败。后端统一维护自定义业务码常量并与前端约定对应行为（如 `0` 成功、`40000` 入参校验失败、`40400` 未知路由、`41300` 请求体过大、`42200` 业务异常、`50000` 系统异常、`50300` 依赖不可用），由 Web `unifiedApi` 与小程序 `api.js` 在请求层统一拦截非 `0` `code` 并触发提示/兜底行为，业务页面不重复写解包判断。
  - **`msg`**：成功时固定为 `"success"`；`code` 非 `0` 时返回面向前端可直接提示的清晰中文原因，严禁泄露内部 SQL、堆栈或敏感路径。
  - **`data` 结构与空结果语义（禁止裸数组）**：
    - **列表必须包装对象**：所有列表接口统一返回 `data: { list: [...] }`（**严禁 `data` 直接返回裸数组 `[]`**）；仅传入 `limit` 时将分页字段收口进 `data` 内部（`{ list, offset, limit, hasMore, total? }`），接口附加元字段（如 `pokemonId`）同样收口在 `data` 对象内。
    - **查无数据属于正常成功**：数据库查询为空或查不到记录时统一返回 `code: 0, msg: "success"`——列表返回 `data: { list: [] }`（Go 端须显式初始化非 `nil` 切片），单条记录返回 `data: null`。只有在内部真实发生入参校验失败、业务异常或系统异常时，才返回非 `0` `code` 与失败 `msg`。
  - *迁移过渡约束*：存量接口统一改造已登记为 [`docs/backlog/INDEX.md`](docs/backlog/INDEX.md) 中的 `ARCH-08`；完成迁移前不得让同一接口混出新旧格式，新增/改造接口需以本规范为准。
- Web 使用轻量 **History 路由**（`/pokedex`、`/damage`、`/teams` 等，经 `frontend/web/src/utils/router.ts` 统一管理并兼容历史 `#/...` 链接自动重定向；核心页面由 `scripts/prerender-seo.mjs` 在构建期生成静态 SEO 入口页），CSS 全部放在 `frontend/web/src/styles/` 并经 `index.css` 导入，禁止放 `public/`；复用现有 hooks（`useApi`、`useInfiniteApi`）和公共组件。
- 小程序外部图片必须使用 `SafeImage`（`wsrv.nl` 代理），严禁引入 Node.js 专有模块；共享常量需与 Web 端同步。

### 6. 文件与密钥安全红线
- 严禁提交私密环境变量：`frontend/web/.env.local`、`frontend/miniprogram/.env`、`deploy/*/.env` 及含密钥的未跟踪 `.env` 文件。
- 非明确要求，不得手改生成物与缓存：`frontend/dist/`、`frontend/miniprogram/dist/`、`frontend/node_modules/`、`backend/bin/`、`backend/data/raw/`、`data/cache/`。

### 7. 接口文档与待办同步红线
- **新增或修改 HTTP API**（路径、query/body、响应字段、状态码）时，同一改动内更新 [`docs/architecture/api.md`](docs/architecture/api.md) 的接口约定；新端点同时补 [`README.md`](README.md)「常用 API 端点」索引。只改内部实现、对外约定不变时不必扩写。
- **新增或修改定时任务**（任务名、Cron、`params`、`lastRun.result`）或 Worker 探针约定时，同一改动内更新 [`docs/architecture/worker.md`](docs/architecture/worker.md)。
- **新增或修改部署架构、网络拓扑、网关规则或 CI/CD 工作流**（`deploy/`、`.github/workflows/`、域名/缓存/端口/隔离策略）时，同一改动内更新 [`docs/architecture/deployment.md`](docs/architecture/deployment.md)（涉及全局总览时同步更新 [`docs/architecture/overview.md`](docs/architecture/overview.md) 与 [`README.md`](README.md)），确保文档持续准确、实时可信；同时遵守公开仓库脱敏红线，严禁在文档中写入源站公网 IP、VPS 服务商名、云账号/Zone/Tunnel ID、具体限流数值与豁免表达式或 WAF 内部开关细节。
- **待办全链路闭环（改造前拉取 + 改造后落盘）**：
  - **开始前拉取（入）**：开始功能、缺陷、数据或架构改动前，阅读 [`docs/backlog/`](docs/backlog/) 下的有效文档（至少 [`INDEX.md`](docs/backlog/INDEX.md)，并打开其中链接到的明细）。与本次需求**一致**的未完成条目纳入本次一并完成，并同步勾选 `INDEX.md` 与对应明细；只是**相似或相关**、范围并不相同的条目，先询问用户是否一并完成，确认前只做用户明确要求的部分。主动认领待办时按 `BUG-*` → `FEAT-*` → `DATA-*` → `ARCH-*` 取最高优先级未完成项。
  - **收尾时落盘（出）**：每次需求开发、缺陷修复或改造收尾时，凡存在以下情形之一，**必须在同一改动内登记回 `docs/backlog/INDEX.md`**（背景较复杂时同步补写对应明细文档）：① 因范围裁剪、分阶段交付或外部条件受限而**遗留未完成**的子项；② 方案讨论中与用户约定**延后/后续进行**的增强项或排期项；③ 改造过程中顺带发现、超出本次范围的新缺陷、技术债或待补验证项。
  - **登记规范**：沿用既有分类前缀（`BUG-*` / `FEAT-*` / `DATA-*` / `ARCH-*`）续编号；若属于已有条目的部分完成，则直接更新原条目的剩余未完成描述（参考 `BUG-03` 写法），不重复建项。每条需注明优先级（`P1`/`P2`/`P3`）、剩余事项与来源上下文、涉及路径与验证命令，并在最终回复中告知用户已登记的条目 ID，确保下次改造前拉取 backlog 时自动衔接，形成完整闭环。

### 8. 公共方法先查再写
- **实现前先查**：写业务代码前先查 [`docs/rules/shared.md`](docs/rules/shared.md)，并在对应包内搜索已有函数。能复用的直接调用，不另写一份相同逻辑。
- **新写即登记**：新增或修改跨调用方复用的通用方法（工具函数、批量映射、公共组件、共享常量）时，同一改动内在 `docs/rules/shared.md` 补上名称、路径和用途。只在单个函数内部使用的局部 helper 不必登记。
- 签名或行为变了，同步改登记表里的那一行。方法删除后从表里去掉。

### 9. 复杂代码注释规范
- **何时必写**：编写或修改复杂逻辑时必须添加必要注释，包括但不限于：非直观算法/公式、多分支状态流转、跨表内存组装与排序权重、并发控制与缓存失效策略、外部数据源解析兼容/降级兜底、以及针对历史缺陷的特例处理。自解释的简单代码不写冗余注释。
- **写什么（Why > What）**：优先说明**为什么这样写（设计意图、前置不变量、边界约束、副作用与踩坑背景）**，而非逐行复述代码字面含义。
- **语言规范（便于 Agent 索引与理解）**：**以简洁英文为主**，直接引用精确代码符号；涉及中文领域专词、52Poké 源站特例或中文业务规则时，括号附注关键中文词（如 `Tera (太晶)`、`Shedinja (脱壳忍者)`），兼顾词法索引命中与双语检索。
- **同步维护**：重构或修改逻辑时，必须同步更新或删除已失效的注释，严禁留下与实现矛盾的过时注释。

### 10. 性能、安全与入参校验红线
- **全栈性能意识**：
  - **后端**：**数据库查询能合并批量查询的优先合并批量查询**，严禁循环单查（N+1）与无上限全表扫描；列表接口强制钳制 `limit` 上限，批量接口限制单次条目上限；合理使用分批 `IN` 查询、内存缓存、HTTP `Cache-Control` 与 Gzip；外部 HTTP 请求（爬虫/图片代理）必须设置超时与并发上限，禁止无界 goroutine 或无界内存膨胀。
  - **前端**：避免冗余/竞态请求与高频无防抖触发；大列表按需分页或懒加载；避免无关状态变更导致整页重渲染；保持页面级 `React.lazy` 分包与资源复用。
- **全栈安全意识**：
  - **后端**：严禁拼接用户输入构造 SQL（一律参数化查询）；外链代理严格执行域名白名单、拦截内网地址（防 SSRF）并校验响应 MIME（防 XSS/SVG 脚本执行）；保持 CORS 白名单与请求体大小上限；错误响应与日志严禁泄露密钥、堆栈或底层数据库细节。
  - **前端**：禁止将不可信数据直接传入 `dangerouslySetInnerHTML` 等 HTML 注入点；URL 参数拼接统一使用 `encodeURIComponent`；外链图片走代理并加 `referrerPolicy="no-referrer"`；严禁向客户端暴露任何私密配置。
- **后端入参强校验（Handler 层统一收口、下游不重复校验）**：
  - 严禁信任任何前端传参（path / query / JSON body / header），所有前端请求入参的合法性校验与默认值归一化**统一收口在 `backend/internal/api`（Handler 层）**完成，在进入 `service` 与数据库前拦住非法输入。
  - 必须覆盖：必填项非空、类型与合法区间（正整数 ID、世代范围、`limit`/`offset`、批量数组长度上限）、枚举值白名单（`sort`/`view`/`format` 等）以及字符串长度与格式校验；校验失败统一返回规范错误信封（非 `0` `code` + 可读中文 `msg`）。
  - **下游免重复校验**：`service` / `store` 层默认信任 Handler 传入的已校验参数，**不再对同一请求入参做重复的格式/范围/枚举合法性判断**（仅保留业务规则与数据状态校验）。

### 11. Git 分支管理红线
- **新需求统一从 `main` 拉取**：开发新需求或新任务需要创建分支时，必须先确保基于最新 `main`（如 `git fetch origin main` 后从 `main` / `origin/main` 切出），严禁在未合并的其他 `feat/*`、`fix/*` 或 `dev` 分支上直接拉取新需求分支（除非用户明确指定基准分支）。

### 12. 文件规模、克制抽象与 Go 工程规范红线
- **严控单文件与函数规模（规划期即拆分）**：输出技术方案与编写代码时，须提前按领域职责规划文件边界，**单个源码文件尽量控制在 500–600 行以内**，避免写出 800–1000+ 行的超级大文件/超级大类；函数保持单一职责与浅层嵌套（优先使用 early return / guard clause），不写动辄数百行的巨型函数。
- **合并实质重复，拒绝过度抽象**：当 2–3 处以上存在相同业务规则或样板逻辑（如批量映射、缓存查漏、字段回退）时，主动合并抽取为清晰的内聚 helper；**严禁为了抽象而抽象**——不建只有单一实现的空壳接口，不堆砌无收益的泛型/高阶包装或过度切碎的微型文件，坚持可读性与直白表达优先（*Clear is better than clever*）。
- **遵守 Google Go Style 与大厂系统架构实践**：Go 后端开发须遵循 [Google Go Style Guide](https://google.github.io/styleguide/go/) 与 Effective Go（按职责高内聚组织文件与包、接收者命名一致、错误显式返回并用 `%w` 包装上下文且不无故吞错、消费方按需定义小接口、显式依赖注入、`context.Context` 贯穿 I/O 与计算链路、严控并发边界与资源生命周期），详细细则见 [`docs/rules/dev-guidelines.md`](docs/rules/dev-guidelines.md)。

### 13. 编码后强制自查 Review 红线
- **交付前必做完整自查**：代码编写完成并通过基础构建/测试后、向用户交付之前，必须对照已落盘的技术方案（`docs/plans/`）与实际 `git diff`（跨模块重构结合 `gitnexus.detect_changes`）逐项执行一轮自查 Review；发现问题当场修复并重新验证，严禁交付未经 Review 的代码：
  1. **正确性与 BUG 排查**：核对需求与方案要点是否完整落地，重点排查空值/空集合/零值、边界条件、错误分支、并发竞态、资源释放与历史数据兼容等潜在 BUG。
  2. **性能与安全审查**：核对是否存在循环单查（N+1）或可合并的多次 DB 往返、无上限扫描、无界并发/内存膨胀、冗余或竞态请求；核对 Handler 层统一入参校验、参数化 SQL、防 SSRF/XSS、错误信息脱敏与密钥安全。
  3. **架构合理性审查**：核对是否严格遵守双入口物理隔离与单向分层边界、单文件/函数规模是否合理、是否复用了已有公共方法且无实质重复或过度抽象。
  4. **规范与配套一致性**：核对响应信封、复杂代码注释（英文为主 + 关键中文词）、`docs/architecture/` 文档同步、`docs/rules/shared.md` 登记及 `docs/backlog/INDEX.md` 闭环更新。
- **简明汇报 Review 结论**：最终回复中需同步说明已完成自查 Review（若自查中发现并当场修复了问题，简述修复项）。

---

## 四、常用命令速查

```bash
# 依赖安装
cd backend && go mod download
cd frontend && npm install

# 本地开发（PostgreSQL 16）
make db-up            # 启动本地 postgres:16-alpine (:5432)
make dev-api          # 启动 Go API (:3030, 连接 DATABASE_URL)
make dev-worker       # 启动 Go Worker (:3031, 连接 DATABASE_URL)
make dev-web          # 启动 Web Vite (:5173, 代理 /api -> :3030)

# 编译与测试
make build-api && make build-worker
make build-web
make test-go          # cd backend && go test -v ./...
make test-web         # cd frontend && npm run check:web:type && npm run check:web:unit
cd frontend && npm run build:weapp

# 后台同步任务小范围干跑（启动 make dev-worker 后通过探针触发，dryRun 不写库）
curl -X POST http://127.0.0.1:3031/trigger/pokemon-sync -H "Content-Type: application/json" -d '{"names":["皮卡丘"],"dryRun":true}'

# Smogon 伤害计算库打包（仅在升级 @fakedplains/smogon-calc 时执行）
make build-smogon-bundle

# GitNexus 本地代码索引（新设备一键初始化含 MCP 与 Git Hooks；或手动刷新）
make setup-gitnexus
node scripts/gitnexus-refresh.mjs --reason manual
gitnexus status
```

---

## 五、代码知识图谱（GitNexus）协作指引

本仓库已接入本地 GitNexus 知识图谱索引（索引存于 `.gitnexus/`，已忽略不入库；排除规则见 `.gitnexusignore`；项目级 MCP 配置见 `.mcp.json`）。

- **前置连通性检查（必检）**：开始任何代码检索、影响面分析或开发任务前，**必须先检测当前会话是否已连接 `gitnexus` MCP 服务**（核对会话可用 MCP 列表，必要时通过轻量调用如 `list_repos` 或读取 `gitnexus://repo/pokemon-localdex/context` 确认连通）。**若未连接或调用不可用，必须先暂停后续检索与开发，明确向用户提示 `gitnexus` MCP 未连接（可提示检查 MCP 配置或运行 `make setup-gitnexus`），并请用户确认是否继续以常规方式推进**；未经确认不得静默跳过。
- **检索分工与 Token 控本原则**：按检索目标选择最准且最省 Token 的工具组合，避免盲目整文件读取或冗余全量图谱扫描：
  1. **关系与影响面查图谱**：查函数调用方、跨模块执行流与修改影响面，优先使用 `gitnexus` 的 `query` / `context`（默认保持 `include_content: false` 仅取坐标） / `impact` / `api_impact` / `trace`；
  2. **字面量与配置查精准文本**：查字符串字面量、JSX/HTML 属性、CSS 类名、路由片段及静态/配置文件，优先使用 `gitnexus.grep`（自动跳过忽略目录且无需启子进程），按需限定目录或文件范围；
  3. **按坐标局部读源码**：通过上述检索拿到精确文件路径与行号后，再调用 `read_file` 指定 `StartLine`/`EndLine` 局部阅读，避免整文件反复通读；
  4. **按需触发重型扫描**：`detect_changes` 与深层 `impact` 仅在跨层核心重构或提交前核验时调用，日常小范围改动不反复全量触发。
- **先查影响面再动手**：已连接 `gitnexus` MCP 时，优先结合图谱工具提升修改准确度；修改跨层函数、Store/Service 方法或 API 路由前，先调用 `context`（查看完整调用方与引用）与 `impact` / `api_impact`（评估上游影响面与响应结构契约）。
- **链路追踪与变更核验**：排查跨模块调用链用 `trace` / `route_map`；提交前用 `detect_changes` 核对当前 git diff 影响的执行流；跨文件符号重命名优先借助 `rename`。
- **保持索引新鲜度**：运行 `node scripts/setup-gitnexus.mjs` 后，Git Hooks（`post-commit` / `post-merge` / `post-checkout`）会在后台异步刷新索引；若 `gitnexus://repo/pokemon-localdex/context` 提示索引过时，可执行 `node scripts/gitnexus-refresh.mjs --reason manual` 或 `gitnexus analyze --skip-agents-md` 刷新（切勿省略 `--skip-agents-md`，避免改写本文件规范）。

---

## 六、后续工作与验证要求

- **方案留痕与编码后自查 Review**：遵守第三节第 0、13 条。技术方案须落盘至 `docs/plans/YYYY-MM-DD-<topic-slug>.md` 并在实施后同步状态；编码完成后交付前，必须围绕 BUG/边界、性能与安全、架构合理性、规范一致性完成一轮自查 Review，有问题当场修复并复测。
- **接口、待办、公共方法、注释与质量红线**：遵守第三节第 5、7、8、9、10、12 条。API / 定时任务的对外约定与文档同一改动落地，响应信封与入参校验、性能安全要求达标；控制单文件规模（尽量 ≤ 500–600 行）、消除实质重复且不为了抽象而抽象，Go 代码符合 Google Go Style；完成待办闭环（改造前拉取核对并勾选一致条目，相似条目先询问；收尾时将遗留未完成项、约定后续事项及新发现问题登记回 `docs/backlog/INDEX.md`）；实现前先查公共方法登记，新写的通用方法同一改动内登记；复杂逻辑已补充以英文为主、关键中文领域词括注的必要注释并清理过时注释。
- **验证底线**：修改后必须运行对应模块的测试/构建命令；若因本地数据库、密钥、网络或工具缺失无法执行某项验证，必须在最终回复中**明确说明未验证范围与剩余风险**。
