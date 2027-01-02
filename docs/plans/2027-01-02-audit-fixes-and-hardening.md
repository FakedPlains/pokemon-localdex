# 全面代码审查缺陷修复与安全加固方案

- **日期**：2027-01-02
- **状态**：已实施
- **关联待办**：[`docs/backlog/INDEX.md`](../backlog/INDEX.md)（`ARCH-07` 部分子项、`ARCH-10`；新增登记 Dockerfile 非 root 加固与大文件拆分）

---

## 一、改动目标与范围

针对本轮全栈代码审计核实确认的缺陷、性能抗 DoS 风险、安全纵深防护及编码规范不一致问题，落地 **Batch 1 + Batch 2（排除 Dockerfile 非 root/默认凭据改动，延后登记 backlog）**。

### 纳入本次实施
1. **前端 BUG 与边界修复**：
   - [router.ts](../../frontend/web/src/utils/router.ts)：`normalizePathname` 折叠前导多斜杠（`replace(/^\/+/, "/")`），`migrateLegacyUrl` 增加 `try/catch` 保护防御协议相对 URL 抛 `SecurityError`。
   - [useApi.ts](../../frontend/web/src/hooks/useApi.ts)：稳定序列化 `options`（支持 `Headers` 变化检测、忽略 `AbortSignal`、防非 JSON 抛错）；区分内部取消与外部 `options.signal` 中止，外部中止时复位 `loading = false`。
   - [api.ts](../../frontend/web/src/utils/api.ts) & 小程序 [api.js](../../frontend/miniprogram/src/utils/api.js)：统一校验 `Content-Type`/响应体结构与状态码（2xx），网关 HTML 页或非 JSON 响应映射为简洁可读中文错误；小程序补全 5 处路径参数 `encodeURIComponent`。
   - [migrateStorage.js](../../frontend/web/src/utils/migrateStorage.js) & [main.jsx](../../frontend/web/src/main.jsx)：`needsMigration()` 纳入 `try/catch` 且启动入口接 `.catch()` 兜底。
2. **后端性能/抗 DoS 防护**：
   - `/battle/damage`（默认 `10 req/s` per IP，`BATTLE_DAMAGE_RATE_LIMIT` 可配）与 `/battle/damage/quick`（默认 `2 req/s` per IP，`BATTLE_QUICK_RATE_LIMIT` 可配）接入独立每 IP 限流器，超限返回统一信封业务码 `CodeTooManyRequests = 42900`（同步 `frontend/shared-types` `API_CODE.TOO_MANY_REQUESTS`）。
   - `Service.CalculateDamage`（5s）与 `Service.CalculateQuickDamage`（12s）入口强制派生超时，防止 `BATTLE_VM_POOL_SIZE=1` 排队雪崩。
   - 目录/反查列表接口（`/pokemon*`、`/moves`、`/abilities`、`/items`、`/moves/:id/pokemon`、`/abilities/:id/pokemon`）省略 `limit` 时默认兜底 `40`（上限仍 `200`）；`/pokemon/:id/learnset` 保持省略 `limit` 返回单物种单世代完整招式表并加 `500` 安全上限；补齐 `PokemonConfigCard.jsx` 的 `/moves?q=...&limit=10`。
3. **后端 Handler 入参强校验全量对齐**：
   - 覆盖 `handler_pokemon.go`、`handler_moves.go`、`handler_abilities.go`、`handler_items.go`、`handler_field_effects.go`，消除 `queryInt` 静默吞错，统一校验正整数 ID、世代范围、查询串长度、枚举白名单、`days` 上限及前置校验（`handleGetPokemonUsage` 先校验参数再查库）。
4. **安全纵深与目录/导入规范卫生**：
   - `backend/internal/imageproxy/proxy.go`：自定义 `DialContext` 解析 IP 后拒绝回环/私网/链路本地/多播/未指定地址，防 DNS Rebinding。
   - `frontend/web/public/_headers`：补充 `Referrer-Policy`、`X-Frame-Options`、`Permissions-Policy`。
   - `backend/internal/scheduler/scheduler.go` & `deploy/worker-ops.sh`：配置 `WORKER_TRIGGER_TOKEN` 时 `/status` 与 `/trigger` 同步鉴权（`/healthz` 保持匿名供健康探针使用）。
   - `frontend/web/src/`：将指向 `.ts`/`.tsx` 的误写 `.js`/`.jsx` 相对导入统一对齐为真实磁盘扩展名（保持 `node --test` 兼容）。
   - 清理工作区未跟踪残留 `apps/` 与 `backend/bin/localdex-api-dev`。

### 明确延后（登记至 `docs/backlog/INDEX.md`）
- **Dockerfile 非 root 用户 + 移除默认凭据**（按用户指令暂不做，后续配齐线上旧命名卷权限迁移方案后落地）。
- **大文件拆分重构**（`service/battle.go`、`service/battle_format.go`、`store/champions_usage.go`、`scheduler/scheduler.go`、`TeamsPage.jsx`、`DamagePage.tsx`、`Skeleton.tsx`、`usePokemonEditorData.js`）。

---

## 二、验证计划

- 后端：`make test-go`（含新增限流、超时、入参校验、默认分页、`imageproxy` DNS Rebinding 与 `scheduler` `/status` 鉴权单测）。
- Web 前端：`cd frontend && npm run check:web && npm run build:web`（含 `router.test.mjs`、`api.test.mjs` 新增回归测试）。
- 小程序：`cd frontend && npm run build:weapp`（若受已知 `BUG-06` 阻塞则如实标注）。
- 文档同步：`docs/architecture/api.md`、`docs/architecture/worker.md`、`docs/rules/shared.md`、`docs/backlog/INDEX.md`。
