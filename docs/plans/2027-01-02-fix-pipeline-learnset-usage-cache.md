# 技术方案：修复同步流水线防呆漏洞、招式表子标题版本丢失与使用率缓存 TOCTOU

- **日期**：2027-01-02
- **状态**：已实施
- **涉及模块**：`backend/internal/worker`、`backend/internal/datasync`、`backend/internal/source/wiki52poke`、`frontend/web/src/utils`、`docs/architecture/worker.md`

---

## 一、背景与调研结论

本次修复覆盖代码审查发现的 3 项正确性与防呆缺陷，已通过 `gitnexus` 图谱与源码核查确认范围与影响面，且与 [`docs/backlog/INDEX.md`](../backlog/INDEX.md) 存量未完成项无冲突，不涉及对外 HTTP API 或公共方法签名破坏。

| # | 级别 | 问题摘要 | 影响面（GitNexus / 源码核查） |
| --- | --- | --- | --- |
| 1 | MEDIUM | `dex-sync-pipeline` 未校验 `dexNumbers <= 0` 与空白 `names`/`pokemonNames`，可绕过 Layer 2 防呆保护并触发全图鉴抓取 | 涉及 `job_dex_pipeline.go`、`job_pokemon_derived.go`、`job_pokemon_sync.go` 与 `sync_evolution.go`（`filterPokemonModels` 仅被 `EvolutionSyncService.Sync` 和 `LearnsetSyncService.Sync` 直接调用，风险 LOW） |
| 2 | LOW | `walkLearnsetHeadings` 中带版本的招式方式 `<h4>` 下属 `<h5>` 丢失版本号 | 仅影响 `parser_learnset.go` 内部函数（仅被 `parseSingleFormLearnsetPage` 和 `parseMultiFormLearnsetPage` 调用） |
| 3 | LOW | `BoundedUsageCache` 的 `has()` + `get()` 两步读存在毫秒级 TTL 边界 TOCTOU，可能将刚过期条目误判为确认空结果 `null` | 仅影响 `usageCacheModel.ts` 内部读取逻辑（唯一业务调用方为 `usePokemonUsage.ts`，导出签名保持兼容） |

---

## 二、逐项修复设计

### 1. `dex-sync-pipeline` 及物种同步任务过滤防呆加固

#### 根因
- `dexSyncPipelineParams.Validate()`、`pokemonSyncJobParams.Validate()`、`evolutionSyncJobParams.Validate()`、`learnsetSyncJobParams.Validate()` 均未拒绝 `dexNumbers` 中的 `<= 0` 元素。
- `dexSyncPipelineParams.stepTargetNames()` 直接透传未 `TrimSpace` 的字符串切片，`hasExplicitPokemonFilter()` 仅检查切片长度（`len(p.DexNumbers) > 0 || len(p.stepTargetNames(...)) > 0`）。
- 传入 `{"mode":"missing","steps":["evolution-sync"],"dexNumbers":[0]}` 或 `{"mode":"targeted","steps":["learnset-sync"],"pokemonNames":["  "]}` 时会通过前置检查，进入下游 `filterPokemonModels` 后非法值被过滤，导致 `hasFilter` 变为 `false`，进而扫描全库 1,025+ 只宝可梦。

#### 改动方案（双层防线：入口强校验 + 下游 fail-closed）
1. **Worker 入口校验与清洗（`backend/internal/worker/`）**：
   - 新增包内复用 helper（放置于 `job_dex_pipeline.go`）：
     - `validateDexNumbers(dexNumbers []int) error`：遍历拒绝任意 `d <= 0` 的元素，返回清晰错误 `dexNumbers must contain positive integers (got %d)`。
     - `cleanNonEmptyStrings(values []string) []string`：对字符串切片执行 `strings.TrimSpace` 并剔除空串（无有效项时返回 `nil`）。
     - `hasPositiveInt(values []int) bool`：判断切片中是否存在 `> 0` 的有效图鉴号。
   - 在 `dexSyncPipelineParams.Validate()`、`pokemonSyncJobParams.Validate()`、`evolutionSyncJobParams.Validate()`、`learnsetSyncJobParams.Validate()` 统一调用 `validateDexNumbers(p.DexNumbers)`。
   - `dexSyncPipelineParams.stepTargetNames()` 统一用 `cleanNonEmptyStrings` 清洗目标实体名称与 `p.Names` 后再合并返回；这样空白项既不会被计入过滤条件，也不会透传给下游原子任务，同时兼容类似 `[" 皮卡丘 ", ""]` 的容错输入。
   - `dexSyncPipelineParams.hasExplicitPokemonFilter()` 改为：
     ```go
     hasPositiveInt(p.DexNumbers) || len(p.stepTargetNames("pokemon-sync", steps)) > 0 || p.StartDex > 0 || p.EndDex > 0
     ```
     效果：
     - `{"mode":"missing","steps":["evolution-sync"],"dexNumbers":[0]}` → 在 `Validate()` 被 `validateDexNumbers` 直接拒绝。
     - `{"mode":"missing","steps":["evolution-sync"],"pokemonNames":["  "]}` → `stepTargetNames` 返回空 → `hasExplicitPokemonFilter == false` → 在 `Validate()` 被 Layer 2 防呆直接拒绝。
     - `{"mode":"targeted","steps":["learnset-sync"],"pokemonNames":["  "]}` → `hasFilter == false` → 流水线安全跳过 `learnset-sync`（`skipped: true`），零抓取。
2. **Datasync 下游 fail-closed 纵深防御（`backend/internal/datasync/`）**：
   - `sync_evolution.go` 的 `filterPokemonModels` 将 `hasFilter` 改为：
     ```go
     hasFilter := len(dexNumbers) > 0 || len(names) > 0 || startDex > 0 || endDex > 0
     ```
     即使调用方绕过 Worker 直接以 `DexNumbers: []int{0}` 或 `Names: []string{"  "}` 调用 `EvolutionSyncService`/`LearnsetSyncService`，也会因 `hasFilter == true` 且无有效匹配项而 fail-closed 返回空切片（0 次抓取、0 次写库），不再退化为全库扫描；真正不传过滤条件（切片长度为 0 且起止号均为 0）时行为不变。
   - `sync_pokemon.go` 的 `selectPokemonSeeds` 中 `hasExplicitFilter` 同步采用相同 fail-closed 口径（`len(req.DexNumbers) > 0 || len(req.Names) > 0 || req.StartDex > 0 || req.EndDex > 0`），避免 `mode=missing` 下传入无效非空过滤切片退化为无过滤同步。
3. **文档同步（`docs/architecture/worker.md`）**：
   - 在 3.4 / 3.5 节补充说明 `dexNumbers` 仅允许正整数、空白名称会自动忽略。

---

### 2. `walkLearnsetHeadings` 带版本 `<h4>` 下属 `<h5>` 版本传递修复

#### 根因
- `backend/internal/source/wiki52poke/parser_learnset.go` 第 236–244 行中，带学习方式的 `<h4>`（例如 `<h4>《朱／紫》可学会的招式</h4>`）算出 `ver = "SV"` 后，第 242 行把 `gameVersion` 重置为 `h3Version`（常为 `""`），导致其下属 `<h5>`（如 `<h5>形态变化</h5>`）无法继承该 `<h4>` 的版本代码。

#### 改动方案
- 在 `backend/internal/source/wiki52poke/parser_learnset.go`：
  - 将第 242 行 `gameVersion = h3Version` 改为 `gameVersion = ver`。
  - 核对所有分支串味安全性：
    - 后续同级无版本学习方式 `<h4>`（如 `<h4>招式学习器</h4>`）会独立计算 `gv = ""` → `ver = h3Version` → `gameVersion = h3Version`，不会串用前一个 `<h4>` 的版本。
    - 后续同级非学习方式 `<h4>` 仍由 `gv != ""` / `h3Version` 覆写 `gameVersion`。
    - 后续 `<h3>` 仍重置 `h3Version` 与 `gameVersion`。
  - 同步更新 `walkLearnsetHeadings` 上方英文注释以准确反映当前版本作用域语义。

---

### 3. `BoundedUsageCache` 消除 `has()` + `get()` 两步读 TTL 边界 TOCTOU

#### 根因
- `frontend/web/src/utils/usageCacheModel.ts` 中 `readCachedPokemonUsage`、`lookupFallbackCache`、`resolveCachedPokemonUsage` 均采用 `if (cache.has(key)) ... cache.get(key) ?? null`。
- 当 `BoundedUsageCache` 在 `has()` 与 `get()` 之间恰好跨过 `expiresAt` 时，`has()` 返回 `true`，随后 `get()` 淘汰过期条目并返回 `undefined`，`?? null` 将一次缓存未命中误判为“确认无对战数据 (`null`)”。

#### 改动方案
- 在 `frontend/web/src/utils/usageCacheModel.ts`：
  - 缓存写入契约 `UsageCacheStore.set(key, value: PokemonUsageData | null)` 保证有效缓存条目仅可能为 `PokemonUsageData` 或 `null`，绝不存 `undefined`；`Map.get` 与 `BoundedUsageCache.get` 均在未命中/过期时返回 `undefined`。
  - 将 `readCachedPokemonUsage`、`lookupFallbackCache`、`resolveCachedPokemonUsage` 中全部 `cache.has(k)` + `cache.get(k) ?? null` 替换为单次原子读取：
    ```ts
    const cached = cache.get(key);
    if (cached !== undefined) { ... }
    ```
  - 保留 `UsageCacheReader` 接口与 `BoundedUsageCache.has()` 方法签名不变，保持向后兼容。

---

## 三、涉及文件清单

| 文件路径 | 改动类型 | 说明 |
| --- | --- | --- |
| `backend/internal/worker/job_dex_pipeline.go` | 修改 | 校验 `dexNumbers > 0`；清洗 `stepTargetNames` 空白串；`hasExplicitPokemonFilter` 仅认有效过滤项 |
| `backend/internal/worker/job_pokemon_derived.go` | 修改 | `evolutionSyncJobParams`、`learnsetSyncJobParams` 校验 `dexNumbers > 0` |
| `backend/internal/worker/job_pokemon_sync.go` | 修改 | `pokemonSyncJobParams` 校验 `dexNumbers > 0` |
| `backend/internal/datasync/sync_evolution.go` | 修改 | `filterPokemonModels` 对非空无效过滤切片 fail-closed 返回空 |
| `backend/internal/datasync/sync_pokemon.go` | 修改 | `selectPokemonSeeds` 对非空无效过滤切片 fail-closed |
| `backend/internal/worker/worker_test.go` | 修改 | 补充 `dexNumbers <= 0` 与空白名称在 `missing`/`targeted` 及独立原子任务校验测试 |
| `backend/internal/datasync/sync_evolution_test.go` | 修改 | 补充 `filterPokemonModels` 非法/空白过滤 fail-closed 单测 |
| `backend/internal/source/wiki52poke/parser_learnset.go` | 修改 | 修复 `walkLearnsetHeadings` 第 242 行 `gameVersion = ver` 并更新注释 |
| `backend/internal/source/wiki52poke/parser_test.go` | 修改 | 补充带版本 `<h4>` + 子 `<h5>` 继承及同级 `<h4>` 不串味单测 |
| `frontend/web/src/utils/usageCacheModel.ts` | 修改 | 全部缓存查找改为单次 `get()` + `!== undefined` 判定，消除 TTL TOCTOU |
| `frontend/web/src/utils/usageCacheModel.test.mjs` | 修改 | 补充递增时钟 TTL 边界单测，验证过期条目标记为 miss 而非 `null` |
| `docs/architecture/worker.md` | 修改 | 同步 `dexNumbers` 正整数校验与空白名过滤说明 |

---

## 四、验证计划

1. **后端定向单元测试**：
   ```bash
   cd backend && go test -v ./internal/worker/... ./internal/datasync/... ./internal/source/wiki52poke/...
   ```
2. **前端类型、静态与单元测试**：
   ```bash
   cd frontend && npm run check:web:type && npm run check:web:static && npm run check:web:unit
   ```
3. **编码后自查 Review**：对照本方案与 `git diff` 逐项复核边界条件、并发/竞态、分层边界、注释与文档一致性。
