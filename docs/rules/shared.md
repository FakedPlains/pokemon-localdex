# 公共方法登记

> 实现代码前先查本表，并在对应包内搜索同名逻辑。能复用的直接调用。
> 新增或修改跨调用方复用的通用方法时，同一改动内补上或改掉对应行。只在单个函数内部使用的局部 helper 不必登记。
> 规则见 [`../../AGENTS.md`](../../AGENTS.md) 第三节第 8 条。

各模型的 `List*` / `Find*` / `Upsert*` 是单表查询，写在 `backend/internal/store/` 对应文件里，由 `service` 调用。它们不是跨包工具，不在本表逐条展开。

---

## 一、后端通用工具（`backend/internal/utils`）

全链路时间用上海时区。业务代码不要再 `time.Now()` 后自行 `In(shanghai)`，也不要自己拼 DSN 判断。

| 名称 | 路径 | 说明 |
| --- | --- | --- |
| `InitShanghaiLocal` | `timezone.go` | 进程启动时把 `time.Local` 设为 `Asia/Shanghai` |
| `NowShanghai` | `timezone.go` | 当前时刻，地点为上海 |
| `ShanghaiDate` | `timezone.go` | 把任意时刻截成上海日历日的 00:00 |
| `ShanghaiPrevDate` | `timezone.go` | 上海日历日的前一天 |
| `FormatShanghaiDate` | `timezone.go` | 格式化为 `YYYY-MM-DD` |
| `FormatShanghaiRFC3339` | `timezone.go` | 格式化为带上海偏移的 RFC3339 |
| `FormatShanghaiRFC3339Ptr` | `timezone.go` | 同上；`nil` 或零值返回空字符串 |
| `NormalizeTimePtrShanghai` | `timezone.go` | 指针时间归一到上海；空指针原样返回 |
| `ParseTimestampShanghai` | `timezone.go` | 解析日期或时间字符串，结果落在上海时区 |
| `IsPostgresDSN` | `dsn.go` | 判断字符串是否为 PostgreSQL URL 或 keyword DSN。`store.IsPostgresDSN` 转调它 |
| `RedactDSN` | `dsn.go` | 日志里打连接串前去掉密码 |
| `NormalizeGameVersionCode` | `game_version.go` | 将游戏版本代码归一为全站标准大写口径（兼容历史小写/别名如 `lgpe→LPLE`、`sv-dlc→SVT`、`pt→Pt`） |
| `GameVersionDisplayName` | `game_version.go` | 版本代码（如 `SV`/`LPLE`/`CHAMP`）→ 标准中文展示名；未知代码原样返回 |
| `ToFullwidthAlnum` | `game_version.go` | 半角 ASCII 字母数字转全角，供 `store`/`wiki52poke`/`datasync` 匹配 52Poké 标题与招式/道具名 |
| `NatureDefs` / `ResolveNatureID` | `game_version.go` | 25 种规范性格表（与 `frontend/shared-types` 1:1 对齐）及中/英/日性格名 → 规范 ID (`1..25`) 解析，供 `service` 与 `datasync` 共用 |

数据库入口：`store.Open` 统一供 API 与 Worker 使用。不要在业务包里直接 `sql.Open`。

---

## 二、Store 查询辅助（`backend/internal/store/store.go`）

新的单表查询放在对应模型文件，批量 `IN` 与定位走下面几个，避免各文件再写一份分批和 `ORDER BY id` 计数。

| 名称 | 说明 |
| --- | --- |
| `WithTx` | 开事务并把 `*Store` 传给回调；同步服务的写库都走它 |
| `findByIDOrName` | 正整数主键优先，否则精确匹配 `name_zh`。招式、特性、道具详情用它 |
| `positionByID` | 当前筛选、`ORDER BY id` 下的 **0 起算** 下标；不在结果集中返回 `nil` |
| `chunkInts` | 把 ID 切片按块切开，默认块大小 500，供 `IN (...)` |
| `uniqueInts` | ID 去重并保持首次出现顺序 |
| `escapeLike` / `likeContains` | 转义 SQL `LIKE` 通配符（`\`、`%`、`_`），配合 `ESCAPE '\'` 使用 |
| `listGenerationRecords` / `upsertGenerationRecords` | 按外键读/批量 upsert `*_generation_records`（自动按 `(generation, game_version_code)` 去重后 500 行分批写入），招式、特性、道具、场地效果共用 |
| `EnsureMovesByNameZh` / `BatchFindAbilityIDsByNameZh` | `move.go` / `ability.go`：批量按中文名解析 ID（`EnsureMovesByNameZh` 兼配全角并自动补齐 `>= 900001` 占位招式），消除同步链路 N+1 |

---

## 三、在线读/算服务（`backend/internal/service`）与数据同步服务（`backend/internal/datasync`）

跨表数据在 `service` 内存里组装，离线/定时数据同步收口在独立的 `datasync` 包（不引入 `internal/battle` / Goja）。已有的按 ID 批量映射不要在新接口里再查一遍。

### 3.1 在线读/算批量映射（`service/pokemon.go`、`service/service.go`、`service/champions*.go`）

| 名称 | 说明 |
| --- | --- |
| `GetPokemonIdentity` | 只需物种 `id` 与 `nameZh` 时用，接受数字 ID 或中文名 |
| `pokemonMapByID` | 物种基础行：图鉴号、中日英名、初登场世代 |
| `formMapByID` | 按形态 ID 取形态行 |
| `defaultFormMapByPokemon` | 每个物种的 `form_type = default` 形态 |
| `currentFormStatsMap` | 形态当前世代种族值（主系列优先），值为 `StatBlock` |
| `championsFormStatsMap` | 形态 Champions 口径种族值（优先 `gen=99` 覆写，无覆写时回退主系列最新），供 Champions 速度线等场景使用 |
| `currentFormTypesMap` | 形态当前世代属性，值为中文属性名切片 |
| `currentFormAbilitiesMap` | 形态当前世代特性名与隐藏特性（主系列优先） |
| `championsFormAbilitiesMap` | 形态 Champions 口径特性名与隐藏特性（优先 `gen=99` 覆写，无覆写时回退主系列最新） |
| `officialImagesMap` | 形态官图 `ImageAsset` |
| `abilityDescriptionsMap` | 特性 ID → 描述 |
| `itemMapByID` | 道具 ID → 名称与图片 |
| `gameVersionDisplayName` | 转调 `utils.GameVersionDisplayName`（版本代码 → 中文名） |
| `derefStr` | `*string` 转字符串，`nil` 为空串 |
| `buildSourceMetaPtr` | 三个来源字段都空时返回 `nil`，否则组装 `SourceMeta` |
| `mapGenerationRecords` | Store 世代行 → API 的 `GenerationRecord`，并填版本中文名 |
| `canonicalCatalogNumber` | 主键 `< 10000` 时作为图鉴编号；极巨招式等合成 ID 返回 `nil` |
| `paginateSlice` | 对已在内存中的切片做 `offset`/`limit`，产出 `HasMore` |
| `FormatChampionsPeriodText` | `champions.go`：由 `start_at`/`end_at` 生成中文赛季区间；10:00 与 23:59 显示到日，其余显示到分钟 |
| `ResolveNatureID` | `champions_usage.go`：转调 `utils.ResolveNatureID`（中/英/日性格名 → ID `1..25`） |

### 3.2 数据同步服务与解析工具（`backend/internal/datasync`）

| 名称 | 路径 | 说明 |
| --- | --- | --- |
| `ParseUsageFormats` | `usage_sync_helpers.go` | 宽松解析 `single`/`double`/`all`；未知片段会被丢掉 |
| `ValidateUsageFormats` | `usage_sync_helpers.go` | 同上，但未知片段返回错误。Worker 参数校验用这个 |
| `ParseUsageSeasons` | `usage_sync_helpers.go` | 解析逗号分隔的赛季代码列表（去重保序），空输入默认 `["latest"]` |
| `ValidateChampionsSyncScopes` | `champions_sync_helpers.go` | 校验 `seasons`/`regulations`/`items`/`all`；空字符串视为全部 |
| `AbilitySyncService` / `ItemSyncService` / `MoveSyncService` / `FieldEffectSyncService` / `PokemonSyncService` / `FormItemSyncService` / `EvolutionSyncService` / `LearnsetSyncService` | `sync_*.go` | 8 个单一职责原子增量同步服务（直接消费 `wiki52poke` 领域模型，支持占位/无编号招式与特性自动转正、规范家族进化链去重与空解析保护及多回退招式页签合并），供 Worker 独立任务与流水线按依赖拓扑编排调用 |
| `ChampionsSyncService` / `ChampionsSeasonSyncService` / `UsageSyncService` | `champions*_sync.go`、`usage_sync.go` | Champions 赛制/道具/赛季与 pokechamdb 使用率增量同步服务（`usage_resolver.go` 复用 `wiki52poke.EnKey`/`JaKey` 与 `utils.ToFullwidthAlnum`/`ResolveNatureID` 并内置中文别名表） |

---

## 四、外部数据源共用解析与快照（`backend/internal/source`）

数据源层严禁导入 `database/sql` / `gorm` / `internal/store`。Parser 之间共用 `wiki52poke` 文本、URL 和形态名规则，以及 `snapshot` 通用磁盘快照/限速客户端。新解析逻辑先调用这些，不要在单个 parser 里再写一套清洗。

### 4.1 文本（`wiki52poke/text.go`）

| 名称 | 说明 |
| --- | --- |
| `ToSimplified` | NFKC 之后用 OpenCC `t2s` 转简体 |
| `NormalizeNFKC` | 只做 Unicode NFKC |
| `CleanInlineText` | 压空白、去掉脚注和零宽字符，适合单元格 |
| `CleanBlockText` | 保留段落换行，压缩连续空行，适合条目正文 |
| `CleanWikiSummary` | 去掉「编辑」标记后再按行清洗 |
| `Slugify` | 非字母数字换成连字符，供缓存文件名 |
| `NormalizeTypeName` | 属性别名收成标准中文（如「格斗」） |
| `ParseNullableInt` / `ParseNullableFloat` | 从带单位的字符串里抽出数字；抽不到返回 `nil` |
| `ParseGenerationFromText` | 从「第×世代」或 `Gen N` 抽出世代数字 |
| `ExtractGameVersionCode` | 从版本标题抽出 `sv`、`swsh` 等代码 |
| `ToFullwidthAlnum` | 半角字母数字转全角，对齐 Wiki 标题 |
| `EnKey` / `JaKey` | 英文、日文名归一成比较用键（去空格、撇号、标点） |

### 4.2 页面 URL（`wiki52poke/urls.go`）

| 名称 | 说明 |
| --- | --- |
| `BuildWikiURL` | 条目标题 → 52Poké 页面 URL；传入绝对 URL 时仅放行 `wiki.52poke.com` |
| `ResolveWikiHref` | 相对链接补成绝对 Wiki URL；绝对外链仅放行 `wiki.52poke.com`（防 SSRF） |
| `BuildMovePageURL` / `BuildAbilityPageURL` / `BuildItemPageURL` | 三类条目页 |
| `BuildLearnsetPageURL` | 物种招式表页；`generation = 99` 走 Champions |
| `NormalizeMediaURL` | 协议相对或站内图片路径补成 `https` 绝对地址，并限制仅放行 `*.52poke.com` 域名 |
| `WithZhHansVariant` | 为 `52poke.com` 及子域 URL 加上 `variant=zh-hans` 简体变体参数 |

### 4.3 形态名（`wiki52poke/form_rules.go`，规则表 `wiki52poke/form_name_rules.json`）

| 名称 | 说明 |
| --- | --- |
| `NormalizeIdentifier` | 形态标识小写、去空白、NFKC |
| `NormalizeFormMatch` | 去掉物种名、「的样子」「形态」和标点，供模糊对齐 |
| `InferFormTypeFromLabel` | 中文形态标签 → 稳定 `form_type`（如 `mega-x`、`alola`、`gmax`） |
| `ResolveFormNameEn` | 生成形态英文名；已有非空 `name_en` 不被空值覆盖 |
| `DeriveFormType` | 由英文名与中文标签推导 `form_type`；默认形态固定 `default` |
| `DeriveFormCategory` | `form_type` → `form_category` |
| `CanonicalFormNameZh` | 默认形态用物种名，其余用展示名 |
| `ChampionsFormCodeToFormType` | Champions 形态代码 → 本地 `form_type` |
| `InferGenerationFromDex` | `wiki52poke/constants.go`：按图鉴号估计初登场世代（超出 `#1025` 动态推导下一世代） |

### 4.4 抓取与快照（`snapshot/client.go`、`wiki52poke/text.go`）

| 名称 | 说明 |
| --- | --- |
| `snapshot.Client` | 通用 HTTP 快照客户端：磁盘缓存（`LoadOrFetch` / `Fetch`）、跨实例短时新鲜度保护（`MinRefreshAge`）、临时文件原子落盘、限速与 404 识别（`ErrPageNotFound`），内置 `AllowedHosts` 域名白名单与重定向逐跳校验、非 2xx 排空限流及有界 `curl` 回退 |
| `snapshot.DecodeResponseBody` | 按 `Content-Encoding` 解 gzip / brotli / 明文 |
| `snapshot.Slugify` | 生成安全缓存文件名 slug |
| `wiki52poke.ExtractHTMLTitle` | 从 HTML 取 `<title>` |
| `wiki52poke.NewClient` / `NewChampionsClient` | 52Poké Wiki 零 DB 数据源客户端（目录/宝可梦/进化/招式表/形态道具/Champions 赛制，默认 `MinRefreshAge=3m`） |
| `pokechamdb.NewClient` | pokechamdb.com Champions 使用率快照客户端（实现 `datasync.UsageSource`） |

---

## 五、调度器与 Worker

| 名称 | 路径 | 说明 |
| --- | --- | --- |
| `scheduler.DecodeParams` | `internal/scheduler/params.go` | 把 JSON 对象盖到已填好默认值的结构体上；未知字段、非对象、尾随内容都报错。`jobs.json` 与 `POST /trigger` 共用 |
| `scheduler.TriggerFromContext` | `internal/scheduler/scheduler.go` | 读当前执行的触发源：`cron`、`startup`、`manual` |
| `scheduler.Register` | `internal/scheduler/scheduler.go` | 注册一个带类型参数的任务（`Schedule == ""` 时注册为仅手动/编排触发任务） |
| `scheduler.RunJobSync` | `internal/scheduler/scheduler.go` | 同步执行已注册任务并返回 `RunRecord`，复用目标任务单飞锁并联动取消上下文，供编排流水线按序调用原子任务 |
| `worker.RegisterModule` | `internal/worker/module.go` | 在 `init` 里登记任务插件 |
| `worker.ResolveJobParams` | `internal/worker/module.go` | 合并默认值、JSON、环境变量和 CLI flag |
| `worker.LoadJobsConfig` | `internal/worker/module.go` | 读取并合并 `jobs.json` 与 `WORKER_JOBS_JSON` |

伤害计算入口：业务组装与编排在 `service.CalculateDamage`（单条纯 ID）与 `service.CalculateQuickDamage`（Champions 攻/守速算）；底层纯 JS 引擎执行在 `battle.Eval`、`battle.EvalBatch`（≤64 条，复用单热 VM 槽位）、`battle.Warmup`（启动预热）与 `battle.ConfigurePool`（有界 VM 池容量配置）。不要绕过它们直接调 goja。

图片代理引擎入口（`backend/internal/imageproxy`）：`imageproxy.New`（构造代理实例）、`Proxy.Resolve` / `Proxy.ResolveWithMissGate`（URL 校验规范化 + 磁盘/负缓存 + 可选冷回源前置门控 + 单飞回源）、`Result.Open`（流式打开并校验前 512B 位图魔数）、`imageproxy.ValidateURL`（SSRF 白名单与规范化）。不要在 `internal/api` 或其他包重复实现 52Poké 图片拉取与磁盘缓存逻辑。

---

## 六、共享类型与常量（`frontend/shared-types/src`）

Web 与需要同名常量的小程序逻辑以这里为源。属性、性格、分类、天气、场地、克制和战斗效果枚举不要在页面里再写一份。

### 6.1 函数

| 名称 | 路径 | 说明 |
| --- | --- | --- |
| `buildDamagePokemonInput` | `battle.ts` | 将前端宝可梦配置归一化为 `/battle/damage` 纯 ID 与整数枚举契约的 `DamagePokemonInput`（`pokemonId`/`formId`/`natureId`/`abilityId`/`itemId` 及整数 `status`/`teraType`/`gender`/`boostedStat`；同文件导出 `QuickDamageRequest` / `QuickDamageResult` 等速算契约类型） |
| `normalizeTypeName` | `index.ts` | 属性字符串收成标准中文名 |
| `splitTypeNames` | `index.ts` | 「火/飞行」或连续属性名拆成数组 |
| `typeNameToId` / `typeIdToName` | `constants.ts` | 属性中文名与数字 ID 互转（`1..18` 及 `99=星晶`） |
| `statusToId` / `weatherToId` / `terrainToId` / `gameTypeToId` / `genderToId` / `boostedStatToId` | `constants.ts` | 对战异常状态/天气/场地/赛制/性别/强化能力归一化为后端整数枚举 ID |
| `makeTypeBgColors` / `makeTypeBgColorsById` | `constants.ts` | 按透明度生成属性底色；`TYPE_BG_COLORS`（0.10）和 `TYPE_BG_COLORS_CARD`（0.18）是预置结果 |
| `natureNameToId` / `natureIdToName` | `constants.ts` | 性格中文、英文、key 或数字 ↔ ID |
| `calcTypeEffectiveness` | `constants.ts` | 招式属性对防御方一或两个属性的克制倍率，查 `TYPE_CHART` |

### 6.2 常量表（按组使用，不要抄单值）

| 组 | 路径 | 说明 |
| --- | --- | --- |
| `TYPE_DEFS` 及 `TYPE_OPTIONS` / `TYPE_CHART` / `TYPE_CHART_BY_ID` / `TYPE_COLORS` / `TYPE_ZH_TO_EN` | `constants.ts` | 18 属性的 ID、中英名、颜色、克制行 |
| `STAT_DEFS` 及 `STAT_KEYS` / `STAT_LABELS` / `STAT_COLORS` | `constants.ts` | 六维 key、中文短名和颜色 |
| `NATURE_DEFS` 及 `NATURE_OPTIONS` / `NATURE_EFFECTS` | `constants.ts` | 25 性格及加减维 |
| `LATEST_MAINLINE_GENERATION` / `GENERATION_OPTIONS` / `GENERATIONS` / `GAME_VERSIONS` | `constants.ts` | 最新主系列世代单点常量、世代 1–9（+99 Champions）与版本代码对照 |
| `LEARN_METHOD_OPTIONS` | `constants.ts` | 升级、招式机、遗传等学习方式 |
| `CATEGORY_OPTIONS` | `constants.ts` | 物理 / 特殊 / 变化的 ID 与颜色 |
| `WEATHER_DEFS` / `TERRAIN_DEFS` 及对应 `*_UI_OPTIONS`、`*_PICKER_OPTIONS` | `constants.ts` | 天气（`1..8` 含冰雹）、场地（`1..4`）的整数 ID、英文名和界面选项 |
| `STELLAR_TYPE_ID` / `STATUS_DEFS` / `STATUS_TOX_ID` / `BATTLE_GAME_TYPE` / `GENDER_ID` / `BOOSTED_STAT_AUTO_ID` / `SWITCHING_STATE` | `constants.ts` | 伤害计算整数枚举常量（与 `backend/internal/service/battle.go` 1:1 对齐） |
| `EFFECT_TYPE` / `TRIGGER` / `TARGET` / `MODIFIER_TYPE` / `BATTLE_STAT` / `MOVE_FLAG` / `MOVE_CATEGORY` | `battle-effects.ts` | 战斗效果整数枚举和中文标签 |
| `FIELD_EFFECT_KIND` / `FIELD_EFFECT_SOURCE_TYPE` | `battle-effects.ts` | 场地效果大类与来源类型（特性 / 招式 / 道具） |
| `API_CODE` | `constants.ts` | 统一 API 业务码（`0`/`40000`/`40400`/`41300`/`42200`/`42900`/`50000`/`50300`，与后端 `response.go` 1:1 对齐） |

---

## 七、Web

数据请求只走 `unifiedApi`。页面用 `useApi` / `useInfiniteApi`，不要在组件里直接 `fetch`。

### 7.1 请求与图片

| 名称 | 路径 | 说明 |
| --- | --- | --- |
| `unifiedApi` / `getCachedApiData` / `clearApiCache` / `ApiError` / `API_CODE` | `utils/api.ts` | 拼 `/api`、仅在带 `body` 时默认加 `Content-Type: application/json`、统一解包 `{ code, msg, data }` 并拦截非 `0` 业务码抛 `ApiError`；对只读 GET 自动提供有界 LRU 内存缓存（默认 45s）与在途并发去重（独立取消保护），并支持同步读取/按前缀清理缓存。`api` 是同函数的旧名字 |
| `createLatestRequestGuard` / `createBidirectionalCoordinator` / `isAbortError` | `utils/latestRequest.ts` | 异步请求 latest-win 保护（递增序号 + `AbortController`）与双向无限滚动会话/方向独立协调器 |
| `useApi` | `hooks/useApi.ts` | 路径变化时请求一次（优先同步命中 `unifiedApi` 缓存，带 `AbortController` 取消旧请求），返回 `data` / `loading` / `refreshing` / `error` |
| `useInfiniteApi` | `hooks/useInfiniteApi.js` | `offset`/`limit` 双向无限滚动（上下方向并发互不阻塞、首屏同步命中缓存、默认 `keepPreviousData` 保留旧列表防塌陷并返回 `isRefreshing`）；`initialOffset == null` 时先不请求 |
| `useDelayedLoading` | `hooks/useDelayedLoading.ts` | 延迟暴露瞬时 loading/pending 标记（默认 `120ms`），避免快速缓存/接口响应触发闪屏 |
| `useIsNarrow` / `useCanDockBox` | `hooks/useIsNarrow.ts` | 视口断点：`useIsNarrow`（≤ 900px 窄屏折叠）与 `useCanDockBox`（≥ 1180px 允许队伍页三栏停靠盒子） |
| `useBoxStore` / `useRawBoxStore` / `useTeamsStore` | `hooks/useBoxStore.ts` | 读取本地盒子（自动批量水合，支持 `{ enabled?: boolean }` 按需延迟水合）与队伍并监听 `localdex-box-changed` / `localdex-teams-changed` / 迁移完成 |
| `usePokemonUsage` / `prefetchPokemonUsage` / `getCachedPokemonUsage` | `hooks/usePokemonUsage.ts` | 按赛季、赛制、形态读取/预取并同步读取缓存的 Champions 使用率（有界 LRU+TTL `BoundedUsageCache`、`AbortController` 取消保护、支持 `fallbackFormId` 无缝回退默认形态、后台静默校验、`settledKey` 竞态校验、`isProvisional` 乐观回退过渡标记与在途无形态预取复用） |
| `BoundedUsageCache` / `buildUsageKey` / `storePokemonUsageInCache` / `readCachedPokemonUsage` / `resolveCachedPokemonUsage` | `utils/usageCacheModel.ts` | 有界 LRU+TTL 使用率缓存类、缓存键构建、无 `formId` 预取按真实 `data.formId` 镜像双写、物种级空结果识别与同步缓存/临时回退解析纯函数 |
| `useSpeedTierPool` | `hooks/useSpeedTierPool.ts` | 按当前赛季调用 `/champions/seasons/:id/speed-meta` 加载真实热门速度画像（无赛季自动回退最新活跃赛季，或切换全图鉴前 100 兜底；复用 `unifiedApi` 缓存与取消保护） |
| `useMetaDamagePreview` | `hooks/useMetaDamagePreview.ts` | 通过收口接口 `POST /battle/damage/quick` 一次拉取并展示当前宝可梦对赛季主流对手的攻/守速算结果（含 `AbortController` 取消保护） |
| `usePokemonTheme` | `hooks/usePokemonTheme.ts` | 宝可梦详情页动态主题（属性色首屏 + 立绘 Canvas 取色渐进增强与缓存） |
| `useDialogA11y` | `hooks/useDialogA11y.ts` | 弹窗与遮罩抽屉共用可访问性 Hook：锁定 body 滚动、Tab 焦点陷阱、Esc 关闭与关闭后焦点恢复 |
| `getApiBaseUrl` | `utils/runtimeConfig.ts` | 运行时 `runtime-config.js`，否则构建期 `VITE_API_BASE_URL`，默认同源 |
| `proxyImageUrl` | `utils/imageProxy.ts` | 外链图片改写到 `/image-proxy` |
| `buildTypeThemePalette` / `extractColorsFromPixels` / `extractThemeFromImageElement` / `pokemonThemeToCssVars` / `isCorsSafeImageUrl` | `utils/pokemonTheme.ts` | 宝可梦主题色提取、WCAG AA 可读性归一化与详情 CSS 变量派生 |

### 7.2 展示、能力值与队伍

| 名称 | 路径 | 说明 |
| --- | --- | --- |
| `resolvePokemonDisplayVariant` | `utils/helpers.ts` | 按形态与世代/版本复合键（兼容纯数字如 `9`/`99` 与 `"8\|LA"`）选出属性、种族值、特性、图片与形态级分类/身高/体重。页面不要自己挑 variant |
| `parseGenerationSelection` / `buildFormGenerationSwitcher` | `utils/helpers.ts` | 解析纯数字或 `"gen\|gameVersionCode"` 复合世代选择值；汇总当前形态在属性/特性/种族值上的跨世代与版本覆写断点，生成唯一 `value` 选项供 Hero 卡片统一渲染切换条 |
| `computeStatVariantDiff` | `utils/helpers.ts` | 计算当前激活种族值变体的差值（主系列仅在主系列变体间对比、Champions/版本覆写相对最新主系列对比） |
| `buildPokemonFormOptions` / `buildPokemonGenerationOptions` | `utils/helpers.ts` | 详情页形态、世代下拉选项 |
| `getShortFormName` / `findFormByTopItem` | `components/pokedex/formUtils.ts` | 提取列表/详情形态短名；按赛季 #1 持有物匹配改变形态的绑定形态（Mega 石、原始宝珠、面具、朽剑/盾等） |
| `formatGenerationLabel` / `formatIntroducedGeneration` | `utils/helpers.ts` | 世代数字 →「第×世代」；99 为 Champions |
| `parseExpandParam` | `utils/helpers.ts` | 读当前路由 query string 中的 `expand` 参数（转调 `utils/router.ts`，兼容历史 `#/...`） |
| `navigate` / `handleSpaLinkClick` / `subscribeRouteChange` / `getCurrentLocationState` / `migrateLegacyUrl` / `parsePokemonTargetFromLocation` / `replaceLocationPath` / `clearLocationSearch` / `buildPokemonPath` / `buildExpandPath` / `applyRouteSeoMeta` | `utils/router.ts` | 轻量 History 路由、站内 `<a>` 无刷新拦截、旧 `#/...` 兼容重定向、query 清理与路由级动态 TDK/Canonical/robots 管理 |
| `HOME_SEO` / `SEO_ROUTES` / `getSeoEntry` / `buildCanonicalUrl` / `renderRouteHtml` / `buildSitemapXml` | `seo/{routes.js,prerenderHtml.js}` | 核心路由 SEO 元信息单源配置与构建期静态入口 HTML / `sitemap.xml` 生成纯函数 |
| `normalizeTypeName` / `splitTypeNames` / `getTypeChips` | `utils/helpers.ts` | 属性清洗与芯片列表。归一优先用 shared-types 的同名函数 |
| `getPokemonPreviewImage` | `utils/helpers.ts` | 列表或卡片用的官图 |
| `describeLearnsetEntry` | `utils/helpers.ts` | 招式学习方式的一行说明（等级、招式机编号） |
| `resolveMoveGenerationRecord` | `utils/helpers.ts` | 按世代取招式差异描述 |
| `createDefaultStats` / `createDraftMember` | `utils/helpers.ts` | 新建个体值、努力值或队伍成员草稿 |
| `calculateFinalStat` | `utils/statCalcModel.ts` | 按成员配置和种族值算一项最终能力 |
| `calcClassicStat` / `calcChampionsStat` | `utils/statCalcModel.ts` | 经典 EV 公式与 Champions SP 公式 |
| `calculateSpeedLine` | `utils/statCalcModel.ts` | 无投入、满速、极速三条速度 |
| `applySpeedModifiers` / `buildBenchmarksForTab` / `evaluateFocusedTab` / `evaluateBenchmarksForTab` / `computeAllTabCounts` / `computeTabCountsFromBenchmarks` / `computeScenarioMatrix` / `computeScenarioMatrixFromBenchmarks` / `solveMinSpeedInvestment` / `detectSpeedAbilities` / `detectSpeedAbilityModFromLoadout` / `detectSpeedItemMod` / `pickRecommendedSpeedNature` | `utils/speedTierModel.ts`（聚合导出 `speedTierMath.ts` + `speedTierBenchmarks.ts`） | 正作速度多维修正（顺风/围巾/铁球/特性含驱劲激活古代活性或夸克充能及飞毛腿免疫麻痹/等级/4096 链乘后独立麻痹折半/戏法空间）、基于真实热门配置的四视角对比与预构建基准复用、紧追目标与分水岭排序、多场景收益矩阵与最小 EV/SP 反推 |
| `convertEvsToSps` / `convertSpsToEvs` / `evToSp` / `spToEv` / `getPresetModeSwitchSkip` / `convertStatsForModeSwitch` | `utils/statCalcModel.ts` | EV 与 SP 互转及经典↔Champions 模式切换自动换算（含预设触发切模式时的单次字段跳过判定） |
| `getNatureMultiplier` | `utils/statCalcModel.ts` | 性格对某一维的 0.9 / 1 / 1.1 |
| `typeIconSrc` / `categoryIconSrc` | `utils/iconPaths.js` | 属性、分类图标路径 |
| `parseShowdownText` | `utils/showdownFormat.ts` | Showdown / Pokepaste 文本 → 配置数组 |
| `formatPokemonToShowdown` / `formatTeamToShowdown` | `utils/showdownFormat.ts` | 单只或整队导出 |
| `createLocalBackupPayload` / `parseLocalBackupPayload` | `utils/showdownFormat.ts` | 盒子与队伍的 JSON 备份 |
| `getBox` / `saveBoxConfig` / `getTeams` / `saveTeam` / `resolveTeamMembers` / `normalizeConfigForStorage` / `createTeamMemberSnapshot` / `syncMemberToBox` / `replaceAllLocalData` | `utils/teamStorage.js` | 浏览器 `localStorage` 中的纯 ID 盒子与独立快照队伍；写入后派发 `localdex-box-changed` / `localdex-teams-changed` |
| `hydrateConfigs` / `hydrateConfigSync` / `primeEntityCache` / `useHydratedConfigs` | `utils/entityHydration.ts` | 全局内存缓存 + 单次 `POST /api/resolve-names` 批量按 ID 水合宝可梦形态、道具、特性与招式元数据（`useHydratedConfigs` 支持 `{ enabled?: boolean }` 按需延迟水合） |
| `notifyBoxChanged` / `notifyTeamsChanged` / `flyPokemonToBox` / `flyPokemonToTarget` | `utils/boxFly.ts` | 通知盒子/队伍变更；支持双向抛物线飞入动画（飞向右下角盒子或目标队伍槽位） |
| `runMigrationIfNeeded` / `migrateRawLocalData` | `utils/migrateStorage.js` | 启动时与旧备份导入时单次批量解析并归一化为 v7 纯 ID 独立快照结构 |
| `analyzeTeamDefense` / `analyzeTeamOffense` / `analyzeTeamSpeed` | `utils/teamAnalysis.ts` | 队伍联防、打击面、速度轴 |
| `validateTeamCompliance` | `utils/teamAnalysis.ts` | 用赛季规则里的 ID 列表做合规检查 |
| `calcMemberDefenseMultiplier` | `utils/teamAnalysis.ts` | 单只成员对某属性的防御倍率 |
| `determineKO` / `describeKO` / `koLabel` | `utils/koCalculation.ts` | 由 16 档伤害判断 KO 档位和中文说明 |
| `calcOhkoPercent` / `calc2hkoPercent` / `calc3hkoPercent` | `utils/koCalculation.ts` | 各档击杀概率 |
| `checkImmunity` | `utils/koCalculation.ts` | 属性或特性免疫 |
| `groupAttackResults` / `groupDefenseResults` | `utils/koCalculation.ts` | KO 分析页的分组 |
| `batchExecute` | `utils/koCalculation.ts` | 限制并发地跑一批异步任务 |
| `buildMemberPatchFromUsage` / `loadChampionsSeasons` / `getCachedChampionsSeasons` / `pickDefaultChampionsSeason` / `buildConfigWithUsagePreset` | `utils/usagePreset.ts` | 使用率主流配置补丁（含 `natureId`/`moveIds`）、赛季列表内存缓存、默认最新活跃赛季选取与一步拉取主流完整配置 |
| `mergeLearnsetWithUsage` / `sortLearnsetByUsage` / `dedupeLearnsetByMove` / `pickDamagingUsageMoves` / `formatUsagePercent` | `utils/usageLearnset.ts` | 可学招式与使用率合并、按使用率排序、挑选攻击招式、格式化使用率 |
| `getUsageRankChartDomain` / `sliceUsageRankHistory` / `findNearestRankPointIndex` / `computeRankDayDelta` / `computeRankIntervalCompare` / `getUsageRankSummary` / `computeRankTooltipPosition` / `buildUsageRankSeasonBands` / `splitUsageRankSegments` | `utils/usageRankChart.ts` | 排名趋势图纯函数：纵轴留白范围、时间窗口裁切、指针坐标吸附、日环比与跨日区间对比、极值/均值统计、悬浮窗防溢出定位、跨赛季分段区间与缺席空窗虚线拆段 |
| `saveDamageTransfer` / `consumeDamageTransfer` | `utils/usagePreset.ts` | 把一套配置送到伤害计算器，读一次后清除 |
| `generateTeamShareImage` | `utils/teamCardImage.ts` | 队伍分享长图 |

### 7.3 公共组件

新页面先看这些，不要再做一个只换了 class 的选择器或属性芯片。

| 组件 | 路径 | 说明 |
| --- | --- | --- |
| `WikiLink` | `components/WikiLink.tsx` | 52Poké 外链 |
| `GenerationTimeline` | `components/GenerationTimeline.jsx` | 世代切换条 |
| `PokemonGrid` | `components/PokemonGrid.jsx` | 图鉴卡片网格 |
| `Modal` | `components/Modal.tsx` | 通用对话框 |
| `ViewToggle` | `components/ViewToggle.jsx` | 卡片 / 表格等视图切换 |
| `TypeChip` | `components/TypeChip.tsx` | 属性芯片，`iconOnly` 只显示图标 |
| `CategoryChip` | `components/CategoryChip.tsx` | 物理 / 特殊 / 变化芯片 |
| `ExternalImage` | `components/ExternalImage.tsx` | 外链图，自动走 `/image-proxy`、默认 `referrerPolicy="no-referrer"`、对受控代理默认启用 `crossOrigin="anonymous"`（与详情主图共享浏览器缓存，异常时自动无 CORS 降级重试）、默认 `loading="lazy" decoding="async"`、支持 `fetchPriority`（兼容 React 18 小写 DOM 属性）与失败占位 |
| `Loading` | `components/Loading.tsx` | 极简加载占位（保留用于追加分页/兜底，支持 `full`/`surface`/`inline`/`text` 变体、`minHeight` 防塌陷与延迟防闪） |
| `SkeletonBlock` / `PageRouteSkeleton` / `PokedexListSkeleton` / `PokedexDetailSkeleton` / `UsageRankSkeleton` / `SideMovesSkeleton` / `EvolutionSkeleton` / `CatalogListSkeleton` / `CatalogDetailSkeleton` / `PokemonGridSkeleton` / `CompactListSkeleton` | `components/Skeleton.tsx` | 玻璃拟态结构化骨架屏组件族（与真实页面/列表/详情栅格 1:1 对齐，含 `useDelayedLoading` 防闪与 `prefers-reduced-motion` 适配） |
| `Toast` | `components/Toast.jsx` | 短提示 |
| `PageSearchInput` | `components/PageSearchInput.tsx` | 资料库页内防抖搜索框，支持清除按钮与右侧筛选触发按钮 |
| `TypeChartDropdown` | `components/TypeChartDropdown.tsx` | 顶栏属性克制表悬浮下拉抽屉（桌面端悬停预览、点击固定，窄屏端带遮罩展开） |
| `CustomSelect` | `components/CustomSelect.jsx` | 自定义下拉选择器（Portal `position: fixed` 浮层，自动贴底翻折，防裁剪容器截断） |
| `SearchSelect` | `components/SearchSelect.tsx` | 可搜索下拉 |
| `PokemonConfigCard` | `components/PokemonConfigCard.jsx` | 单只配置摘要卡 |
| `PokemonEditor` | `components/PokemonEditor.jsx` | 形态、特性、道具（可清空）、2×2 招式（可清空）、能力值摘要与一键套用赛季主流配置编辑 |
| `PokemonPickerList` | `components/PokemonPickerList.jsx` | 选宝可梦横向数值表（默认按当前赛季使用率排行、支持单双打/属性/世代筛选与行尾一步添加主流配置） |
| `StatCalculator` | `components/StatCalculator.jsx` | 能力值计算器 |
| `BoxWorkspaceProvider` / `useBoxWorkspace` | `contexts/BoxWorkspaceContext.tsx` | 全局盒子抽屉、队伍页停靠联动、抗性补盲筛选与成员编辑抽屉状态中枢 |
| `BoxHost` / `BoxFab` / `BoxDrawer` / `BoxManagerModal` | `components/box/` | 全局三态情境盒子悬浮按钮、停靠/遮罩联动抽屉与全屏整理弹层 |
| `MemberEditorDrawer` / `TeamInlineMemberEditor` / `TeamSidebar` / `TeamHealthBar` / `TeamMemberSlot` | `components/teams/` | 队伍 Bento 工作台组件：盒子编辑抽屉、6 槽下方内联成员编辑器、左栏队伍列表、实时联防健康条与支持拖拽的 6 槽成员卡 |
| `SideDrawer` | `components/layout/SideDrawer.tsx` | 左右侧滑抽屉，支持 `overlay`（Esc/遮罩关闭）与 `docked`（无遮罩停靠）双模式 |
| `MobileDetailShell` | `components/layout/MobileDetailShell.tsx` | 窄屏整页详情壳，左上三条杠打开列表 |
| `HamburgerButton` | `components/layout/HamburgerButton.tsx` | 三条杠按钮 |
| `MoveDetailContent` / `AbilityDetailContent` / `ItemDetailContent` / `FieldEffectDetailContent` | `components/catalog/` | 资料库详情正文，桌面展开与窄屏整页共用 |

---

## 八、小程序（`frontend/miniprogram/src`）

小程序请求不走 Web 的 `unifiedApi`，走 `utils/api.js`。外部图片用 `SafeImage`，不要直接用 `<Image src={外链}>`。

| 名称 | 路径 | 说明 |
| --- | --- | --- |
| `fetchPokemonList` / `fetchPokemonCards` / `fetchPokemonDetail` / `fetchPokemonSummary` / `fetchPokemonEvolution` | `utils/api.js` | 图鉴列表、详情、摘要、进化链 |
| `fetchLearnsetMeta` / `fetchPokemonLearnset` | `utils/api.js` | 招式表元信息与明细；明细必须传 `formId` |
| `fetchMovesList` / `fetchMoveDetail` / `fetchPokemonByMove` | `utils/api.js` | 招式列表、详情、反查 |
| `fetchAbilitiesList` / `fetchAbilityDetail` / `fetchPokemonByAbility` | `utils/api.js` | 特性列表、详情、反查 |
| `fetchItemsList` / `fetchItemDetail` | `utils/api.js` | 道具列表与详情 |
| `calculateDamage` | `utils/api.js` | 伤害计算 `POST /battle/damage`（统一拦截 `{ code, msg, data }` 信封） |
| `apiBaseUrl` / `PAGE_SIZE` | `utils/config.js` | 编译期 API 基址；列表页大小 40 |
| `TYPE_BG_COLORS` / `TYPE_GRADIENT_COLORS` | `utils/constants.js` | 小程序属性底色与渐变。与 Web 色值对齐，改色时两边一起改 |
| `CHAMPIONS_GENERATION` | `utils/constants.js` | 固定 `99` |
| `formatGenerationLabel` / `formatIntroducedGeneration` | `utils/constants.js` | 世代文案，含 Champions |
| `getTeams` / `saveTeams` / `createTeam` / `deleteTeam` / `updateTeam` | `utils/teamStorage.js` | 小程序本地队伍 |
| `addMember` / `removeMember` / `updateMember` | `utils/teamStorage.js` | 队伍成员增删改 |
| `SafeImage` | `components/safe-image` | 外部图片经 `wsrv.nl` 代理，并处理加载失败 |
