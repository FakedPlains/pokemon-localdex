# Worker 接口约定

> **权威来源**：探针 HTTP 以 `backend/internal/scheduler/scheduler.go` 为准；任务名、参数与执行结果以 `backend/internal/worker/job_*.go` 及 `backend/internal/datasync/*.go` 的 JSON tag 为准。
> 数据源抓取与纯 HTML/JSON 解析位于 `backend/internal/source/{snapshot,wiki52poke,pokechamdb}`（零 DB/零同步层依赖），历史一次性爬虫 CLI 已废弃归档至 [`crawler-legacy.md`](../archive/crawler-legacy.md)。部署与 `jobs.json` 落盘见 [`overview.md`](./overview.md) 与 `deploy/worker/`。

Worker 是后台定时任务进程，不是面向浏览器的业务 API。它对外只暴露运维探针：健康检查、任务状态、手动触发。业务数据仍由 [HTTP API](./api.md) 读取。

---

## 一、进程与配置

默认监听 `:3031`（`WORKER_HTTP_ADDR`）。组合根：`backend/cmd/worker` → `internal/worker.New` → `internal/scheduler`。

| 配置 | 环境变量（前者优先） | 默认 | 说明 |
| --- | --- | --- | --- |
| 数据库 | `DATABASE_URL` | 空 | PostgreSQL 连接串 |
| 原始快照目录 | `WORKER_RAW_DIR` / `RAW_DIR` | `data/raw` | 其下按数据源分子目录 |
| 时区 | `WORKER_TZ` / `CRAWLER_TZ` / `TZ` | `Asia/Shanghai` | Cron 与时间窗口都用此时区 |
| 监听地址 | `WORKER_HTTP_ADDR` / `CRAWLER_HTTP_ADDR` | `:3031` | 空字符串则不启 HTTP |
| 触发令牌 | `WORKER_TRIGGER_TOKEN` / `CRAWLER_TRIGGER_TOKEN` | 空 | 非空时 `GET /status` 与 `POST /trigger` 必须带令牌 |
| 任务文件 | `WORKER_JOBS_CONFIG` | 空 | `jobs.json` 路径 |
| 内联任务 | `WORKER_JOBS_JSON` | 空 | 与文件合并，同名任务以内联覆盖 |

全局 `--dry-run` 会把已启用任务的 `dryRun` 设为 `true`（只解析与对比，不写库）。

本地启动：`make dev-worker`。

### 1.1 `jobs.json`

根对象只允许 `jobs`。未知字段、未知任务名都会让进程启动失败。

```json
{
  "jobs": {
    "<jobName>": {
      "enabled": true,
      "schedule": "0 4 * * *",
      "runOnStart": false,
      "params": {}
    }
  }
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `enabled` | boolean? | 省略则用任务内置默认。`false` 时该任务不注册，探针里也看不到 |
| `schedule` | string? | 5 段 Cron（时区为 Worker 时区），或空字符串 `""` 表示仅手动/流水线编排触发（不挂 Cron，`/status` 中 `nextRun` 为空） |
| `runOnStart` | boolean? | 进程启动后立即跑一次，触发源为 `startup` |
| `params` | object? | 任务参数，字段见各任务；未知字段启动失败 |

文件与 `WORKER_JOBS_JSON` 同时存在时，按任务合并：`enabled` / `schedule` / `runOnStart` 以内联为准；`params` 先套文件再套内联（只覆盖出现的字段）。

正式配置：`deploy/worker/jobs.json`（不含密钥，直接纳管并随部署下发至 VPS）。

### 1.2 参数优先级

调度字段与 `params` 都按同一顺序覆盖，后者胜出：

1. 任务内置默认
2. `jobs.json` / `WORKER_JOBS_JSON`
3. 显式设置的环境变量
4. 显式传入的 CLI flag

手动 `POST /trigger` 的 JSON 再盖在**已经解析好的默认值**上：只覆盖请求里出现的字段，空 body 表示沿用默认。未知字段、类型不匹配、非对象 JSON 返回 `400`，任务不会启动。

---

## 二、运维 HTTP

无 `/api` 前缀，无 `{ "data": ... }` 信封。`GET`/`HEAD` 以外的方法在 `/healthz` 上、以及非 `GET` 的 `/status`、非 `POST` 的 `/trigger`，返回纯文本 `method not allowed`（`405`），不是 JSON。

### 2.1 `GET` / `HEAD /healthz`

探测进程与数据库。数据库 `Ping` 失败时 `503`：

```json
{ "ok": false, "service": "pokemon-localdex-worker", "error": "..." }
```

成功 `200`：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `ok` | boolean | `true` |
| `service` | string | `pokemon-localdex-worker` |
| `timezone` | string | 当前时区名 |
| `running` | boolean | 是否有任务正在执行 |
| `jobCount` | number | 已注册任务数 |

### 2.2 `GET /status`

**鉴权**（仅当配置了触发令牌）：与 `POST /trigger` 一致，须携带 `Authorization: Bearer <token>` 或 `X-Trigger-Token: <token>`，失败返回 `401` `{ "error": "unauthorized" }`（`/healthz` 保持匿名供容器健康探针调用）。

成功 `200`：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `service` | string | |
| `timezone` | string | |
| `running` | boolean | 任一任务正在跑 |
| `jobs` | JobStatus[] | 仅已启用并成功注册的任务 |

**JobStatus**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `name` | string | 任务名 |
| `description` | string? | |
| `schedule` | string | 生效中的 Cron |
| `running` | boolean | 该任务是否在跑 |
| `totalRuns` | number | 本次进程内已开始的次数 |
| `nextRun` | string? | RFC3339，下一次 Cron 时刻 |
| `lastRun` | RunRecord? | 最近一次执行；进程重启后清空 |

**RunRecord**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `job` | string | |
| `trigger` | string | `cron` / `startup` / `manual` |
| `params` | object? | 本次实际参数 |
| `startedAt` / `finishedAt` | string | RFC3339 |
| `duration` | string | Go duration，如 `1m2s` |
| `success` | boolean | |
| `result` | object? | 成功时的任务摘要，结构见各任务 |
| `error` | string? | 失败原因 |

触发是异步的。要看本次写库结果，轮询 `GET /status`，读对应任务的 `lastRun`。

### 2.3 `POST /trigger`、`POST /trigger/{job}`、`POST /trigger?job=`

立即异步启动一次任务，触发源为 `manual`。

**鉴权**（仅当配置了触发令牌）：`Authorization: Bearer <token>` 或头 `X-Trigger-Token: <token>`。失败 `401` `{ "error": "unauthorized" }`。

**目标任务**

| 写法 | 行为 |
| --- | --- |
| 路径或 `?job=` 指定名称 | 触发该任务 |
| 都省略且当前只注册了 1 个任务 | 触发那一个 |
| 都省略且注册了多个 | `400`，`error` 提示指定任务，并带 `jobs: string[]` |
| 没有已注册任务 | `404` `{ "error": "no jobs registered" }` |
| 名称不存在 | `404` `{ "error": "unknown job \"...\"" }` |

**参数**：body 为 JSON 对象，或 body 为空时用 `?params=`（值为 JSON 对象字符串）。body 优先。空表示全部沿用已解析默认值。body 上限 1 MiB。

**成功 `202`**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `accepted` | boolean | `true` |
| `job` | string | |
| `message` | string | `job "<name>" started` |
| `params` | object? | 仅当本次请求带了参数 |

| 状态 | Body |
| --- | --- |
| `400` | `{ "error": "..." }`；校验失败时另有 `job` |
| `409` | `{ "error": "job \"...\" is already running", "job": "..." }` |
| `500` | `{ "error": "..." }` |

同一任务单飞：上一次未结束时再次触发得到 `409`，不会排队。

---

## 三、任务约定

任务分为三类（共 12 个模块，全部通过 `JobModule` 注册）：

1. **周期性业务任务**：`champions-season-sync`、`champions-regulation-sync`、`usage-sync`（`deploy/worker/jobs.json` 默认启用 `champions-season-sync` 与 `usage-sync`，`champions-regulation-sync` 默认 `enabled: false`）。
2. **8 个单一职责原子图鉴同步任务**（默认 `enabled: true`、`schedule: ""` 仅手动或编排触发，零日常开销）：
   - Layer 0 基础词典：`ability-sync`、`item-sync`、`move-sync`、`field-effect-sync`
   - Layer 1 物种与形态：`pokemon-sync`
   - Layer 2 衍生关联：`form-item-sync`、`evolution-sync`、`learnset-sync`
3. **顺序编排流水线任务**：`dex-sync-pipeline`（默认 `enabled: true`、`schedule: ""`），通过 `scheduler.RunJobSync` 按外键依赖拓扑依次调度上述原子任务，复用各自单飞锁并实时刷新各自 `lastRun`。

两个 Champions 任务共用基础窗口 params（`leadDays`/`ignoreWindow`/`force`/`dryRun`/`refreshRaw`/`interval`），范围由任务名固定。`ignoreWindow` 省略时：`manual` 触发视为 `true`，`cron` / `startup` 视为 `false`。原始快照目录都是 `<WORKER_RAW_DIR>/wiki52poke`。

| 字段 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `leadDays` | number | `3` | 距最近 `end_at` 不足该天数时，Cron 才执行。取值 `1..60` |
| `ignoreWindow` | boolean? | 见上 | `true` 时忽略时间窗口 |
| `force` | boolean | `false` | 对比结果无变化也写库 |
| `allowShrink` | boolean | `false` | 仅 regulation 任务使用：允许可用池或道具池收缩超过 50% |
| `dryRun` | boolean | `false` | 不写库 |
| `refreshRaw` | boolean | `true` | 是否重新抓 Wiki 快照 |
| `interval` | number | `1.5` | 请求间隔秒数，必须 `> 0` |

赛季任务和赛制任务各自返回自己的 `lastRun.result`，不再共用一份带 `scopes` 的汇总。

### 3.1 `champions-season-sync`

只同步 Champions 赛季。默认 Cron `30 3 * * *`（每天 03:30）。默认启用，默认不在启动时跑。不会因为赛季引用了库里没有的赛制而去抓 regulation。

缺少关联赛制，或 `start_at`、`end_at`、`source_url`、`source_fetched_at` 缺失的赛季都不入库，统一记在 `lastRun.result.unresolvedSeasons`。`reason` 是逗号分隔的缺失字段名。补齐后重跑本任务即可写入。

**`lastRun.result`：ChampionsSeasonSyncSummary**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `changed` | boolean | 是否发生写入 |
| `skippedOutsideWindow` | boolean? | 在赛季窗口外 |
| `skippedUnchanged` | boolean? | 数据无变化且未 `force` |
| `dryRun` | boolean? | |
| `window` | object | `leadDays`、`ignoreWindow`、`latestSeasonEndAt?`、`seasonWindowStart?`、`seasonsDue` |
| `fetched` | number? | 上游赛季条数 |
| `added` | string[]? | 新写入的赛季代码 |
| `updated` | string[]? | 有变化的赛季代码 |
| `unresolvedSeasons` | object[]? | 未入库的赛季。每项含 `seasonCode`、`regulationCode`、`reason`（`regulation_id`、`start_at`、`end_at`、`source_url`、`source_fetched_at`，可逗号组合） |

| 项 | 环境变量 | CLI | 默认 |
| --- | --- | --- | --- |
| 启用 | `CHAMPIONS_SEASON_SYNC_ENABLED` | `--champions-season-enabled` | `true` |
| Cron | `CHAMPIONS_SEASON_SYNC_SCHEDULE` | `--champions-season-schedule` | `30 3 * * *` |
| 启动即跑 | `CHAMPIONS_SEASON_SYNC_RUN_ON_START` | `--champions-season-run-on-start` | `false` |
| 窗口提前天数 | `CHAMPIONS_SEASON_SYNC_LEAD_DAYS` | `--champions-season-lead-days` | `3` |
| 请求间隔（秒） | `CHAMPIONS_SEASON_SYNC_INTERVAL` | `--champions-season-interval` | `1.5` |
| 刷新原始快照 | `CHAMPIONS_SEASON_SYNC_REFRESH_RAW` | `--champions-season-refresh-raw` | `true` |

### 3.2 `champions-regulation-sync`

同步赛制、可用宝可梦和主系列对战道具，并支持在写入赛制池前自动按依赖顺序编排补齐缺失实体与新特性。默认 Cron `0 3 * * *`（每天 03:00，早于赛季任务）。默认关闭，`jobs.json` 里保持 `"enabled": false`，需要时再打开。这个任务不会读取或写入赛季。

额外 params（在通用 Champions 参数之上）：

| 字段 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `autoBackfill` | boolean? | `true` | 开启时先预检缺失道具、缺失/无特性形态（如 Z-A Mega）与新入池物种，按序编排 `ability-sync` → `item-sync` → `pokemon-sync`（含 `unknownAbilities` 二次闭环）→ `form-item-sync` → `learnset-sync(gen=99)` 后再落库赛制池 |
| `syncLearnsets` | boolean? | `true` | `autoBackfill` 开启时是否为新入池物种同步 `gen=99` Champions 招式表 |
| `refreshChanges` | boolean | `false` | `autoBackfill` 开启时是否顺带按 `refreshGen=99` 刷新 Champions 招式与特性变更说明 |

**`lastRun.result`：ChampionsRegulationJobResult**（顶层兼容 `ChampionsSyncSummary` 全部字段，并新增编排与巡检字段）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `changed` | boolean | 是否发生写入 |
| `skippedOutsideWindow` | boolean? | 在赛制窗口外 |
| `skippedUnchanged` | boolean? | 数据无变化且未 `force` |
| `dryRun` | boolean? | |
| `requestedScopes` | string[] | 固定为 `regulations` 与 `items` |
| `executedScopes` | string[]? | 实际抓取的范围 |
| `window` | object | `leadDays`、`ignoreWindow`、`latestRegulationEndAt?`、`regulationWindowStart?`、`regulationsDue` |
| `regulations` | object? | `fetched`、`added?`、`updated?`、`pokemonDiff?` |
| `items` | object? | `fetched`、`linked`、`unmatched?` |
| `unmatchedPokemon` | string[]? | 未能对上本地图鉴的宝可梦名 |
| `backfillPlan` | object? | 预检发现的最小回填集合（`missingItems`、`refreshPokemonDex`、`learnsetDex`、`abilitylessFormIds` 等） |
| `backfillSteps` | PipelineStepResult[]? | 按序执行的原子任务步骤汇总（`job`/`success`/`duration`/`result`/`error`） |
| `dataGaps` | object? | 活跃赛制池内面向算伤的结构性数据缺口巡检（`formsMissingNameEn`、`formsMissingAbilities`、`itemsMissingNameEn`、`abilitiesMissingNameEn`，零 Goja 内存开销） |

| 项 | 环境变量 | CLI | 默认 |
| --- | --- | --- | --- |
| 启用 | `CHAMPIONS_REGULATION_SYNC_ENABLED` | `--champions-regulation-enabled` | `false` |
| Cron | `CHAMPIONS_REGULATION_SYNC_SCHEDULE` | `--champions-regulation-schedule` | `0 3 * * *` |
| 启动即跑 | `CHAMPIONS_REGULATION_SYNC_RUN_ON_START` | `--champions-regulation-run-on-start` | `false` |
| 窗口提前天数 | `CHAMPIONS_REGULATION_SYNC_LEAD_DAYS` | `--champions-regulation-lead-days` | `3` |
| 请求间隔（秒） | `CHAMPIONS_REGULATION_SYNC_INTERVAL` | `--champions-regulation-interval` | `1.5` |
| 刷新原始快照 | `CHAMPIONS_REGULATION_SYNC_REFRESH_RAW` | `--champions-regulation-refresh-raw` | `true` |

### 3.3 `usage-sync`

从 pokechamdb.com 同步 Champions 使用率排名与配置。默认 Cron `0 4 * * *`（每天 04:00）。默认启用，默认不在启动时跑。

| 项 | 环境变量（含旧名） | CLI | 默认 |
| --- | --- | --- | --- |
| 启用 | `USAGE_SYNC_ENABLED` | `--usage-enabled` | `true` |
| Cron | `USAGE_SYNC_SCHEDULE` / `CRAWLER_SCHEDULE` | `--usage-schedule` | `0 4 * * *` |
| 启动即跑 | `USAGE_SYNC_RUN_ON_START` / `CRAWLER_RUN_ON_START` | `--usage-run-on-start` | `false` |
| 赛季 | `USAGE_SYNC_SEASON` / `CRAWLER_SEASON` | `--usage-season` | `latest` |
| 赛制 | `USAGE_SYNC_FORMATS` / `CRAWLER_USAGE_FORMATS` | `--usage-formats` | `single,double` |
| 间隔（秒） | `USAGE_SYNC_INTERVAL` / `CRAWLER_INTERVAL` | `--usage-interval` | `4` |
| 刷新快照 | `USAGE_SYNC_REFRESH_RAW` / `CRAWLER_REFRESH_RAW` | `--usage-refresh-raw` | `true` |

**params**

| 字段 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `season` | string | `latest` | `latest`，或逗号分隔赛季代码如 `M-8,M-9`。`seasons` 非空时被忽略 |
| `seasons` | string[]? | | 显式赛季列表，优先于 `season` |
| `formats` | string | `single,double` | `single`、`double`、`all`（=`single,double`），可逗号组合 |
| `limit` | number | `0` | `>= 0`。`0` 表示不截断宝可梦数量 |
| `pokemon` | string[] | `[]` | 只同步这些 slug 或日文名；空表示全部 |
| `dryRun` | boolean | `false` | |
| `refreshRaw` | boolean | `true` | |
| `interval` | number | `4` | 必须 `> 0` |

**`lastRun.result`：`UsageSeasonSummary[]`**

每个元素是一个赛季。字段：`seasonId`、`seasonCode`、`snapshotDate?`、`updatedAt?`、`results`。

`snapshotDate` 和 `updatedAt` 取该赛季第一个赛制的值。各赛制自己的时间在 `results` 里。

**UsageFormatStat**：`format`、`snapshotDate?`、`updatedAt?`、`pokemonCount`、`skippedPokemon?`、`detailOk`、`detailErrors`、`unmatched?`。

原始快照目录：`<WORKER_RAW_DIR>/pokechamdb`。

### 3.4 原子图鉴任务（`ability-sync` / `item-sync` / `move-sync` / `field-effect-sync` / `pokemon-sync` / `form-item-sync` / `evolution-sync` / `learnset-sync`）

全部默认 `enabled: true`、`schedule: ""`（仅手动或流水线触发），原始快照目录 `<WORKER_RAW_DIR>/wiki52poke`：

- **词典类（`ability-sync` / `item-sync` / `move-sync` / `field-effect-sync`）**：params 为 `mode`（`missing`/`targeted`/`all`）、`names`、`refreshGen`（`item-sync` 因 52Poké 道具列表页无初登场世代列，显式拒绝 `refreshGen > 0`，`dex-sync-pipeline` 在仅传 `refreshGen` 的 `targeted` 模式下会自动跳过 `item-sync`）、`limit`、`dryRun`、`refreshRaw`、`interval`；返回 `EntitySyncSummary`。
- **`pokemon-sync`**：params 为 `mode`、`dexNumbers`（正整数）、`names`、`startDex`、`endDex`、`limit`、`dryRun`、`refreshRaw`、`interval`（`missing` 模式同时传过滤条件时按「库中缺失 ∩ 显式过滤」筛选）；返回 `PokemonSyncSummary`（含 `formsUpserted`、`syncedDexNumbers`、`unknownAbilities` 与 `unknownAbilityDexNumbers`）。
- **`form-item-sync`**：params 为 `includeDerived`（默认 `true`）、`dryRun`、`refreshRaw`、`interval`；返回 `FormItemSyncSummary`。
- **`evolution-sync`**：params 为 `dexNumbers`（正整数）、`names`、`startDex`、`endDex`、`limit`、`dryRun`、`refreshRaw`、`interval`；返回 `EvolutionSyncSummary`（含 `skippedEmpty`；空过滤命中 0 条时直接早返回零写库，上游解析为空时保护库内已有进化链不被清空，同连通进化家族在单事务 `WithTx` 内先读取库中重叠家族行做非破坏性归并——保留未触及的兄弟/地区分支、刷新命中边并重算规范 `chain_id = MIN(pokemon_id)` 后原子写回；Mega/超极巨等形态变化不再落库，改为查询时由 `pokemon_forms` 动态组装）。
- **`learnset-sync`**：params 为 `dexNumbers`（正整数）、`names`、`startDex`、`endDex`、`generations`（默认 `[99]`）、`limit`、`dryRun`、`refreshRaw`、`interval`；返回 `LearnsetSyncSummary`。

### 3.5 `dex-sync-pipeline`（通用顺序编排任务）

面向新世代发布（如 Gen 10）或按需多步补全。默认 `enabled: true`、`schedule: ""`。

**执行顺序**（即使 `steps` 传入乱序也会强制按依赖拓扑排序）：`ability-sync` → `item-sync` → `move-sync` →（可选 `field-effect-sync`）→ `pokemon-sync`（若产出 `unknownAbilities` 自动触发 `ability-sync(mode=targeted, names)`，再以 `mode=targeted` + `refreshRaw=false` 仅针对 `unknownAbilityDexNumbers` 二次回填 `pokemon-sync`）→ `form-item-sync` → `evolution-sync` → `learnset-sync`。

**定向过滤与防跨实体误抓**：
- 跨实体步骤组合下必须使用实体专属定向字段：`pokemonNames`（作用于 `pokemon-sync`/`evolution-sync`/`learnset-sync`）、`abilityNames`、`itemNames`、`moveNames`、`fieldEffectNames`；通用简写 `names` 仅允许在 `steps` 全部属于单一实体类别时使用，跨多类实体传入 `names` 会在校验阶段直接拒绝。
- `mode: "targeted"` 下，无对应过滤条件的步骤（含未显式列入 `steps` 的全局 `form-item-sync`）自动跳过并记录 `skipped: true`。

**Layer 2（`evolution-sync` / `learnset-sync`）范围推导与防呆**：
- `dexNumbers` 强制校验全部元素为正整数（`> 0`）；`names` / `pokemonNames` 等名称列表统一 `TrimSpace` 并忽略纯空白项，避免非法过滤值绕过防呆退化为全库抓取。
- `mode: "missing"`（默认）：若本轮包含 `pokemon-sync`，Layer 2 自动收敛为本轮 `pokemon-sync` 实际同步的 `syncedDexNumbers`（新增 0 只时直接跳过，记 `skipped: true`，不扫描全库）；若 `steps` 跳过 `pokemon-sync` 且未提供任何有效过滤条件（正整数 `dexNumbers`/非空 `pokemonNames`/`names`/`startDex`/`endDex`），启动前参数校验直接拒绝。
- `mode: "targeted"`：未提供任何有效过滤条件时跳过 Layer 2（与 Layer 0/1 行为一致），防止无过滤退化为全库抓取。
- `mode: "all"`：透传过滤条件（无过滤即全量）。

**params**：`mode`（默认 `missing`）、`steps`（可选步骤白名单子集）、`includeFieldEffects`、`dexNumbers`、`names`（仅单实体 `steps` 简写）、`pokemonNames`、`abilityNames`、`itemNames`、`moveNames`、`fieldEffectNames`、`startDex`、`endDex`、`refreshGen`、`generations`（默认 `[99]`）、`limit`、`stopOnError`（默认 `true`）、`dryRun`、`refreshRaw`、`interval`。

**`lastRun.result`**：`DexSyncPipelineSummary`（`dryRun?`、`mode`、`steps: PipelineStepResult[]`）。

---

## 四、调用示例

查看状态：

```bash
curl -s http://127.0.0.1:3031/status
```

手动演练第十世代全流程编排（不写库）：

```bash
curl -s -X POST http://127.0.0.1:3031/trigger/dex-sync-pipeline \
  -H "Authorization: Bearer $WORKER_TRIGGER_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"mode":"missing","startDex":1026,"refreshGen":10,"generations":[10],"dryRun":true}'
```

单独按名补齐指定新特性或新道具：

```bash
curl -s -X POST http://127.0.0.1:3031/trigger/ability-sync \
  -H "Authorization: Bearer $WORKER_TRIGGER_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"mode":"targeted","names":["冠军之力"]}'
```

手动演练某一赛季双打使用率（不写库）：

```bash
curl -s -X POST http://127.0.0.1:3031/trigger/usage-sync \
  -H "Authorization: Bearer $WORKER_TRIGGER_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"season":"M-9","formats":"double","dryRun":true}'
```

返回 `202` 只表示已开工。完成后 `GET /status` 里 `jobs[].name == "usage-sync"` 的 `lastRun.success` 与 `lastRun.result` 才是这次的结果。

生产环境同一约定由 `deploy/worker-ops.sh` 与 `.github/workflows/worker-trigger.yml` 调用，不另定义一套参数。
