# 开发规范与工程约束

> 本文档是 Pokemon LocalDex 的详细工程执行规范，配合根目录 [`AGENTS.md`](../../AGENTS.md) 中的硬性红线共同使用。
> 架构与表/接口参考见 [`../architecture/overview.md`](../architecture/overview.md)、[`../architecture/database.md`](../architecture/database.md)、[`../architecture/api.md`](../architecture/api.md)、[`../architecture/worker.md`](../architecture/worker.md)。
> 新增 API / 定时任务必须同步上述接口约定；新需求先核对 [`../backlog/`](../backlog/)；实现前先查 [`shared.md`](./shared.md)，新写的通用方法同一改动内登记。规则全文见 [`AGENTS.md`](../../AGENTS.md) 第三节第 7、8 条。

---

## 一、依赖版本约束（严格锁定）

| 依赖 | 锁定要求 | 原因 |
| --- | --- | --- |
| **Go** | `>= 1.25` | `backend/` 后端 API、伤害引擎与爬虫工具链 |
| **Node.js** | `>= 22` | `frontend/` 构建、单测（`node --test`）与辅助脚本 |
| **React / ReactDOM** | **固定 `18.3.1`，严禁升级到 19** | Taro 4.2.0 依赖 `react-reconciler@0.29.x`，React 19 会导致小程序运行时报错（`ReactCurrentBatchConfig` 未定义 / React Error #327） |
| **`@vitejs/plugin-react`** | **固定 `5.x`，严禁升级到 `6.x`** | v6.x 要求 React 19 作为 peer dependency |
| **Taro 相关包** | **固定 `4.2.0`** | 升级须在微信开发者工具中完整回归全部页面 |

触碰 `frontend/` 依赖时，禁止放宽 React 版本范围，禁止引入会把 React 提升至 19 的安装结果。CI 中删除 `frontend/package-lock.json` 再 `npm install` 是为了避免 Linux native binding（rolldown 等）不匹配，未经 CI 回归前不要移除。

---

## 二、职责边界与分层规范

| 模块 | 职责 | 严禁事项 |
| --- | --- | --- |
| `backend/schema/` | PostgreSQL 16 的 DDL 唯一真实来源（`schema.postgres.sql` + `migrations/`） | 不得把建表 DDL 复制到业务代码或同步任务 |
| `backend/internal/store/` | 纯单表 GORM 表模型与原子查询/写库（含分批 `IN`、`positionByID`、DML-only Upsert、临时 ID 转正迁移） | 不得跨模型调用、不含业务 DTO 或依赖 `internal/battle` / `internal/service` / `internal/datasync`；避免复杂 `JOIN` / `EXISTS` 子查询与 N+1 |
| `backend/internal/service/` | 在线读/算业务逻辑、跨表内存组装、DTO 映射、全局搜索与伤害计算编排 | 仅服务 `cmd/api`；不得依赖 `internal/api`、`internal/datasync`、`internal/source/*` 或直接操作 GORM DB |
| `backend/internal/datasync/` | 8 类单实体原子同步、Champions 赛季/赛制/道具同步与 pokechamdb 使用率同步 | 单向依赖 `internal/store`、`internal/source/*` 与 `internal/utils`；严禁导入 `internal/battle`、`internal/service` 或 `internal/api` |
| `backend/internal/battle/` | 纯 Goja JS 伤害计算执行引擎（`goja` + 嵌入式 `smogon_bundle.js` + 有界 VM 池） | 不得依赖 SQL、HTTP、磁盘 I/O，不含业务参数组装与实体名称解析 |
| `backend/internal/api/` | Gin HTTP 路由、参数校验、CORS/Gzip/限流与薄 Handler | 仅依赖 `internal/service` 及无领域/无 DB 独立基础设施包（如 `internal/imageproxy`）；不得导入 `internal/store`/`internal/battle`/`internal/datasync`、编写 SQL 或嵌入前端静态托管 |
| `backend/internal/source/` | 52Poké & pokechamdb 零 DB 抓取与纯 HTML/JSON 解析层（`snapshot` / `wiki52poke` / `pokechamdb`） | 严禁导入 `database/sql`、`gorm`、`internal/store`、`internal/service`、`internal/datasync` 或 `internal/battle` |
| `backend/internal/worker/` | 后台定时/手动同步任务装配、插件注册与 `RunJobSync` 编排 | 严禁导入 `internal/service` / `internal/battle` / Goja（由 `TestBinaryDependencyBoundaries` 静态守护 1C1G 内存预算） |
| `frontend/shared-types/` | Web 与小程序共享 TS 类型、常量、纯函数 | 不得含 I/O 或运行时专有 API |
| `frontend/web/` | React 18 SPA UI 展示 | 不得直连数据库；项目数据请求必须经 `unifiedApi` |
| `frontend/miniprogram/` | Taro 4.2.0 微信小程序 | 不得引入 Node.js 专有模块；外部图必须走 `SafeImage` |

---

## 三、数据模型、ID 优先与 Schema 变更流程

### 3.1 形态优先与世代/版本快照模型
- 宝可梦的属性、种族值、特性、图片挂在 `pokemon_forms` 及其子表，而非 `pokemon` 主表。
- 默认形态统一使用 `form_type = "default"`；`form_key` 仅作为旧 UI / localStorage 兼容别名保留。
- `form_type` 仅在数据源解析与同步阶段按 `backend/internal/source/wiki52poke/form_name_rules.json` 推导一次，运行时代码不做字符串模式匹配。
- 形态子表（`pokemon_form_{stats,types,abilities}`）与 `*_generation_records`、`pokemon_moves` 统一采用非空 `(generation, game_version_code)` 快照键（`0`=基准、`1..N`=自第 N 世代起生效、`99`=Champions 专属、`game_version_code=''` 为跨版本通用）；查主系列最新取 `game_version_code = '' AND generation < 99` 中最大 `generation`。战斗/场地多规则明细表暂保留 `generation_start <= gen AND (generation_end IS NULL OR generation_end >= gen)`。
- Web 展示层必须通过 `frontend/web/src/utils/helpers.ts` 中的 `resolvePokemonDisplayVariant()` 解析形态/世代展示数据，禁止在页面组件中重复实现形态选择逻辑。

### 3.2 ID 优先查询与存储规范
- **查询优先级**：
  - 宝可梦形态：`formId` → `pokemonId + formType` → `pokemonId` 默认形态 → 中文名 fallback。
  - 招式 / 特性 / 道具：`id` → 中文名 fallback。
- **前端 `localStorage` 纯 ID 存储与批量水合**：本地盒子（`localdex_box`）与队伍独立成员快照（`localdex_teams`）通过 `normalizeConfigForStorage()` 仅持久化数字 ID（`pokemonId`、`formId`、`itemId`、`abilityId`、`moveIds`、`natureId`、`champNatureId`、`teraTypeId`）与用户配置数值，剥离服务端名称、图片、属性与种族值冗余字段；页面展示统一经 `frontend/web/src/utils/entityHydration.ts` 合并去重后通过单次 `POST /api/resolve-names` 批量水合并内存缓存。
- **招式表接口规范**：前端消费 `learnset/meta` 返回的 `forms: LearnsetFormMeta[]`，请求招式表时必须使用 `formId` 参数（旧 `formKeys` / `formType` / `form` 参数已废弃移除）。
- **localStorage 迁移**：`frontend/web/src/main.jsx` 启动时异步执行迁移（当前版本 **v7**，标记 `localdex_migration_v7`），将旧名称/旧 `configId` 引用通过单次 `POST /api/resolve-names` 批量归一化为纯 ID 独立快照，完成后派发 `localdex-migration-done` 事件。

### 3.3 Schema 或 API 可见字段变更 5 步链路
1. 修改 `backend/schema/schema.postgres.sql`（若涉及存量表变更，同步补充 `backend/schema/migrations/` 幂等增量 SQL）。
2. 修改 `backend/internal/store/`（表模型与单表查询）及 `backend/internal/service/`（业务 DTO 与组装逻辑）对应领域文件。
3. 若前端需消费新字段，同步修改 `frontend/shared-types/src/`。
4. 若字段由同步任务写入，同步修改 `backend/internal/source/` 解析适配与 `backend/internal/datasync/` 同步服务。
5. 若响应结构或端点约定变化，同步更新 [`../architecture/api.md`](../architecture/api.md)、Web 调用与小程序调用。新增或修改定时任务约定时，同步更新 [`../architecture/worker.md`](../architecture/worker.md)。

### 3.4 Store & Service 层查询规范
- `backend/internal/store/` 优先编写**简单单表 SQL 查询**，配合分批 `IN (...)` 查询与 `positionByID` 定位优化，避免复杂 `JOIN`、`EXISTS (SELECT ...)` 及标量子查询。
- **优先合并批量查询**：查询数据库层面凡能合并为批量查询的（如按 ID/键集合一次 `IN (...)` 拉取），一律优先合并，严禁循环单查（N+1）或将同表可合并查询拆成多次数据库往返。
- 跨表关联、去重、过滤、排序与 DTO 映射统一在 `backend/internal/service/` 中复用内部批量映射辅助方法（`pokemonMapByID`、`formMapByID`、`defaultFormMapByPokemon`、`currentFormStatsMap`、`itemMapByID` 等）完成。
- 仅需定位宝可梦 ID 的路径优先使用 `GetPokemonIdentity()` / `FindPokemonIdentity()`。

---

## 四、代码规模、克制抽象与 Go 工程设计规范

> 本节是 [`AGENTS.md`](../../AGENTS.md) 第三节第 0、12 条的详细执行细则，在**设计方案阶段**与**编码实现阶段**均须遵守。

### 4.0 第一性原理审视与规范演进（拒绝死板教条）
- **先思考架构合理性，再对照文档**：面对新功能架构、模块拆分或重大重构时，先抛开既有规则文本的束缚，基于当前代码库的真实体量、依赖边界、职责内聚与长期可维护性做第一性原理判断，**严禁为了机械迎合一条已过时的规范而强行做出扭曲设计**（例如把零 DB/零领域的独立基础设施引擎硬塞进领域 `service` 或堆死在薄 `api` 层）。
- **区分「不可妥协的硬底线」与「可演进的工程约定」**：
  - **硬底线（始终坚守）**：密钥与环境隔离、防 SQL 注入/SSRF/XSS 安全要求、依赖版本锁定（React 18 / Taro 4.2.0）、爬虫 DML-only 写库、方案先行确认机制。
  - **可演进约定（须批判性审视）**：包边界划分、目录归属、文件拆分方式、缓存与中间件组织方式等架构约定会随项目演进而过时。
- **发现不合理即提出并同步更新**：当现有规范与更优架构冲突时，应在技术方案中明确指出旧规范的局限、对比备选方案并给出推荐理由；获得用户确认后，**在同一改动内同步修订 `AGENTS.md` 与 `docs/rules/`**，确保规范始终反映真实最佳架构，避免新旧脱节。

### 4.1 文件与函数规模控制（杜绝超级大文件）
- **单文件上限目标**：逻辑源码文件（`.go` / `.ts` / `.tsx` / `.js` / `.jsx`）尽量控制在 **500–600 行以内**；当预计超过 600 行或已承载两类以上独立子职责时，在方案设计阶段就应按自然业务边界拆分为同包/同目录下的高内聚文件（如 `*_types.go` / `*_format.go` / `*_quick.go`），不放任单文件膨胀至 1,000 行以上再事后返工。
- **函数粒度与浅层嵌套**：单个函数聚焦单一职责，优先通过早返回（guard clause）与子步骤拆解把缩进层级控制在 **2–3 层以内**；避免把数据加载、规则转换、结果拼装全部塞进同一个 200+ 行函数。
- **存量文件渐进治理**：触碰既有超大文件时，优先将新增逻辑拆入职责清晰的新文件或顺手抽出边界干净的子模块，不继续向超级大文件追加代码。

### 4.2 合并重复与「克制抽象」原则
- **何时该抽取**：同一规则或同构逻辑（如批量查库转 Map、缓存命中/未命中分流、字段多级回退、参数校验）在多处重复出现且容易同步漂移时，应合并抽取为内聚的纯函数或同包方法，确保单源真相。
- **何时严禁抽象（不要为了抽象而抽象）**：
  - 禁止为仅有单一实现的组件预建空壳 `interface` 或 `BaseXxx` / `AbstractXxx` 包装层；
  - 禁止用晦涩的泛型、反射或回调链把原本 10 行直白线性代码变成难以追踪的间接调用；
  - 禁止把紧密耦合的逻辑强行拆成大量 20–30 行的碎片文件导致阅读来回跳转；
  - 牢记 Go 工程谚语：**"Clear is better than clever"**、**"A little copying is better than a little dependency"**。

### 4.3 Google Go Style 与大厂后端架构实践
所有 Go 代码（`backend/`）须以 [Google Go Style Guide](https://google.github.io/styleguide/go/)、[Effective Go](https://go.dev/doc/effective_go) 与 Go Code Review Comments 为基准：
- **包与文件组织**：按业务领域与职责边界划分包和文件，严禁出现 `common/` / `util/` 垃圾桶包；同包内按子职责分文件（如 `*_types.go` / `*_format.go` / `*_quick.go`），对外导出面最小化。
- **接口设计（Accept interfaces, return structs）**：接口由**消费方**按需定义且保持小巧（1–3 个方法），具体类型直接返回结构体指针而非接口；无多态或解耦测试需求时直接使用具体类型。
- **命名与接收者**：遵循 Go 惯用短小清晰命名（避免 `Get` 前缀冗余、避免包名重复如 `battle.BattleEngine`）；同一类型的所有方法使用统一的 1–2 字母接收者名（如 `s *Service`），不混用值接收者与指针接收者。
- **错误处理与上下文**：
  - 绝不无故吞错；若某次非关键旁路查询允许降级忽略错误，须用简洁英文注释说明设计意图（Why）。
  - 包装错误统一使用 `fmt.Errorf("%w: ...", sentinelErr, err)` 附带操作上下文，便于上层 `errors.Is` / `errors.As` 精确分流（业务错误 vs 内部脱敏错误 vs 超时取消）。
  - 涉及 DB、HTTP、外部进程或重计算的链路必须显式透传 `ctx context.Context` 作为第一参数，严禁在结构体中持久化 `context.Context`。
- **并发与资源边界**：禁止无界 goroutine 派生与无界内存增长；池化/并发受控资源（如 `boundedVMPool`、图片代理信号量、TTL 缓存）必须显式设上限、防泄漏并支持 `ctx` 取消与优雅退出。
- **依赖方向与可测试性**：严格执行单向依赖与构造函数显式注入（`cmd → api → service → store & battle`），避免包级隐式可变全局状态影响并发与测试隔离；纯计算/格式化逻辑尽量保持无状态纯函数，便于脱离数据库快速单测。

---

## 五、Battle 引擎规范

- **职责分离**：
  - `backend/internal/battle`（[engine.go](../../backend/internal/battle/engine.go)）是纯 Goja JS 引擎交互层，只负责 `smogon_bundle.js` 嵌入编译、有界 VM 池（`boundedVMPool`）、`ctx` 超时中断/panic 恢复与 `__localdexCalc` 调用，对外入口为 `battle.Eval` / `battle.EvalBatch`。
  - `backend/internal/service`（`battle.go`、`battle_format.go`、`battle_quick_preset.go`、`battle_quick.go`）负责纯 ID 参数解析（实体 + 性格全 ID 化）、JS 载荷组装、中文拆解与描述生成，以及 Champions 攻/守主流速算（`POST /api/battle/damage/quick`）。
- 升级 `@fakedplains/smogon-calc` 后，必须运行 `make build-smogon-bundle` 重新生成 `backend/internal/battle/smogon_bundle.js`，并跑 `cd backend && go test -v ./internal/battle/... ./internal/service/...` 验证。

---

## 六、Web 端开发规范（`frontend/web`）

### 6.1 请求与状态 Hooks
- 所有项目数据请求必须走 `frontend/web/src/utils/api.ts` 中的 `unifiedApi` / `api`，路径以 `/...` 传入（自动拼 `/api` 与 `VITE_API_BASE_URL`）。
- 优先使用现有 hooks：`useApi(fetchFn, deps)`（单次请求）、`useInfiniteApi(fetchFn, deps)`（无限滚动分页）。

### 6.2 路由与性能
- 采用轻量 **History 路由**（`/pokedex`、`/moves`、`/teams`、`/damage` 等），路由跳转、query 参数与动态 TDK/Canonical 统一走 `frontend/web/src/utils/router.ts`（兼容历史 `#/...` 链接自动重定向）；`vite.config.js` 默认 `base` 为 `"/"`，`index.html` 中 `public/` 资源须使用根绝对路径（如 `/runtime-config.js`），构建期通过 `scripts/prerender-seo.mjs` 为核心路由生成静态 SEO 入口页。
- 页面级组件在 `App.jsx` 中保持 `React.lazy` + `Suspense` 按需分包加载。
- 能力值与 EV/SP 计算统一从 `frontend/web/src/utils/statCalcModel.ts` 导入（`convertEvsToSps`、`convertSpsToEvs`、`calculateFinalStat` 等），禁止在其他组件重复实现。

### 6.3 CSS 模块化与防坑规范
- 全部 CSS 放在 `frontend/web/src/styles/`，通过 `index.css` 汇总导入 Vite 打包，**禁止把应用 CSS 放进 `public/`**。
- 遵循模块前缀命名空间：`shared-`、`nav-`、`pokedex-`、`stat-calc-`、`move-`、`ability-`、`item-`、`team-`、`box-`、`modal-`、`editor-`、`btd-`、`dc-`、`ko-`、`type-chart-`。
- 跨页面复用样式优先使用 `shared.css` 中的 `shared-*` 类；公共变量定义在 `base.css`；全站公共布局断点放 `base.css` / `mobile.css`，**模块级响应式 `@media` 就近收口在对应模块 CSS 末尾**（避免跨文件割裂与层叠顺序污染）。
- **禁止新增裸 `<button>`、裸 `<select>` 或依赖旧全局 `.secondary`**：历史 `nav.css` 对裸 `button` / `input` / `select` 声明了大内边距（`12px 14px` / `12px 16px`）、厚渐变背景与 `14px` 圆角；新增任何按钮必须显式挂载模块前缀类并声明 `padding`、`font-size`、`border-radius`、`background` 与 `:hover` 态；所有下拉选择统一复用 `CustomSelect` / `SearchSelect`，禁止使用原生 `<select>`；内嵌于复合搜索胶囊内的 `<input>` 必须显式重置 `padding: 0; width: auto; border-radius: 0;` 避免文字错位溢出背景。
- **固定尺寸小图标按钮必须清零内边距并优先用 SVG**：所有固定宽高图标按钮（菜单、清除、关闭等）必须显式声明 `padding: 0; line-height: 1; display: grid; place-items: center;`（避免被全局 `button` 的 `padding` 挤偏），图标优先使用固定 `viewBox` 的内联 SVG（`display: block`），禁止依赖 `⋯` / `✕` 等 Unicode 字符排版居中。
- **滚动/裁剪容器内的浮层必须 Portal 固定定位**：位于 `overflow: hidden / auto / scroll` 容器（如侧栏列表、表格行、可滚卡片）内的下拉菜单或气泡，严禁直接用容器内 `position: absolute`（0–1 条数据或首尾项必被裁切并撑出滚动条）；必须使用 `createPortal(..., document.body)` + `position: fixed` 按触发按钮 `getBoundingClientRect()` 定位（含贴底自动向上翻折，以及点击外部 / `Esc` / 滚动关闭）。
- **UI 改动四态核验要求**：涉及页面/组件视觉改动时，须覆盖 **空态（0 条）**、**极少数据态（1 条）**、**常规满载态** 与 **窄屏态（≤900px）** 核验；重点检查按钮是否命中全局旧样式、图标是否居中、浮层是否被容器裁切。

### 6.4 必须复用的公共组件与工具

完整登记与新增要求见 [`shared.md`](./shared.md)。实现前先查该表。

- 跨页通用：`WikiLink`、`GenerationTimeline`、`PokemonGrid`、`Modal`、`ViewToggle`、`TypeChip`（支持 `iconOnly`）、`ExternalImage`（自动加 `referrerPolicy="no-referrer"` 与失败占位）。
- 业务组件：`CustomSelect`、`SearchSelect`、`PokemonConfigCard`、`PokemonEditor`、`PokemonPickerList`、`StatCalculator`。
- 共享工具：`parseExpandParam()`、`TYPE_BG_COLORS`、`TYPE_BG_COLORS_CARD`、`typeIconSrc()`、`categoryIconSrc()`。

### 6.5 复杂交互模块的特别约定
- **图鉴详情 Bento 工作台（`PokedexDetailPanel` + `DrawerContent`）**：
  - 选中宝可梦后桌面一次展开为「左紧凑列表（280px）+ 右单滚动 Bento 工作台」两栏结构，无 Tab 切换。
  - 工作台顶部 Hero 卡片承载基础资料、形态、可点选装配的特性及（选赛季时）右侧紧凑排名趋势卡；主体双列网格左列为 `StatsTab`（种族值/能力值计算、道具/性格/SP 快捷配装、当前配装条、存盒子/入队/攻守速算），右列为 `SideMovesPanel`（带属性与分类图标，选赛季时按使用率排序，支持点 `+` 装配到当前 4 招）；底部双列展示属性克制、进化链与（选赛季时）常见队友卡片网格。
  - 必须以形态级 `formId` 请求使用率与招式表；选赛季后首次自动预填 TOP1 主流配置，避免未配置直接算伤，并按 `(seasonId, format)` 前端缓存主流 TOP10 对手使用率配置。
- **伤害计算页（`DamagePage`）**：
  - 保留经典 EV ↔ Champions SP 自动转换与形态切换自动绑定必须道具/特性。
  - 天气与场地分段按钮保持 toggle 行为（再次点击当前选项即清空）。
  - 道具图片预览使用现有 flex 布局，禁止用绝对定位覆盖输入框。
  - 招式搜索保持按需搜索 + 防抖，禁止预加载全量招式列表。

---

## 七、微信小程序规范（`frontend/miniprogram`）

- 请求统一通过 `frontend/miniprogram/src/utils/api.js`（`Taro.request`），API 基址经 Taro `defineConstants` 注入 `API_BASE_URL`。
- 外部图片必须使用 `SafeImage` 组件（自动代理到 `https://wsrv.nl/?url=...` 以满足微信 `downloadFile` 合法域名白名单）。
- 新增共享常量时，同步维护 Web 端（`frontend/shared-types` / `frontend/web`）与 `frontend/miniprogram/src/utils/constants.js`。
- 严禁引入 Node.js 专有模块；构建产物 `frontend/miniprogram/dist/` 不得提交。
- UI 视觉与交互遵循 [`.claude/mvp/design-guide.md`](../../.claude/mvp/design-guide.md)。

---

## 八、数据源与同步安全规范

- 详细任务与同步规范见 [`../architecture/worker.md`](../architecture/worker.md)。
- 核心底线：仅限 52Poké Wiki 与 pokechamdb.com；快照缓存优先、保留限速与自定义 UA；简体 `variant=zh-hans` + OpenCC 兜底；NFKC 标准化；增量 upsert 且保护非空 `name_en`；严禁 DDL 或清表；开发先用 `dryRun: true`、`names`/`pokemon` 定向过滤或 `limit` 限流验证。
- 严禁提交任何私密 `.env` 文件（`frontend/web/.env.local`、`frontend/miniprogram/.env`、`deploy/*/.env` 等）及生成物/缓存目录（`frontend/dist/`、`backend/bin/`、`backend/data/raw/`、`data/cache/`）。

---

## 九、验证与发布前检查清单

按改动范围执行对应验证：

- [ ] **Go 后端 / Store / Battle / Worker / Source**：`make test-go`（或按子包 `cd backend && go test -v ./internal/<pkg>/...`）全部通过
- [ ] **Web 前端**：`make build-web && make test-web` 无报错；涉及视觉或交互改动已在浏览器实测核验
- [ ] **微信小程序**：`cd frontend && npm run build:weapp` 无报错（涉及 Taro/页面结构改动在微信开发者工具核验）
- [ ] **数据源与同步改动**：先小范围 `dryRun: true` 验证输出，再按需小范围写库，确认目标 `DATABASE_URL` 为测试库而非生产库
- [ ] **安全与文档**：未提交私密 `.env` 或临时产物；API 约定变更已写入 [`../architecture/api.md`](../architecture/api.md)，定时任务约定变更已写入 [`../architecture/worker.md`](../architecture/worker.md)
- [ ] **待办闭环**：改造前已阅读 [`../backlog/`](../backlog/) 并勾选本次一致的已完成条目、询问相似条目；收尾时已将遗留未完成项及约定后续进行的事项登记回 `INDEX.md`（及对应明细）
- [ ] **公共方法**：已查 [`shared.md`](./shared.md)；新写的跨调用方通用方法已登记，已删除的已从表中移除
- [ ] **复杂代码注释**：复杂逻辑已按 [`AGENTS.md`](../../AGENTS.md) 第三节第 9 条补充必要注释（英文为主、关键中文领域词括注），且已同步更新或清理过时注释
- [ ] **性能、安全、入参校验与响应信封**：前后端改动已按 [`AGENTS.md`](../../AGENTS.md) 第三节第 5、10 条兼顾性能与安全，后端接口入参已做必要校验，响应符合统一 `{"code", "msg", "data"}`（列表 `data.list` / 空结果返回成功）约定
- [ ] **代码规模、克制抽象与 Go 规范**：新增/重构源码文件尽量控制在 500–600 行以内，已合并实质重复且无为了抽象而抽象的冗余层，Go 代码符合 Google Go Style 与本规范第四节要求
- [ ] **技术方案留痕与编码后自查 Review**：本次技术方案已按 [`AGENTS.md`](../../AGENTS.md) 第三节第 0 条落盘至 `docs/plans/` 并更新状态；编码后已按第 13 条完成 BUG/边界、性能与安全、架构合理性及规范一致性自查 Review，发现的问题已当场修复并复测
