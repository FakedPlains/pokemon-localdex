# HTTP API 参考文档

> **实现位置**：`backend/internal/api/server.go`（路由与中间件）、`backend/internal/api/handler_*.go`（按功能模块拆分的处理函数：`health` / `pokemon` / `champions` / `items` / `moves` / `abilities` / `field_effects` / `battle` / `search`，仅调用 `internal/service`）、`backend/internal/api/image_proxy.go`（图片代理）、`backend/internal/service/`（业务编排与 DTO 组装）、`backend/cmd/api/main.go`（组合根：`store → service → api`）。

---

## 一、服务约定与中间件

- **纯 Go API 服务**：基于 Gin + GORM，不托管前端静态资源；未知路由统一返回 JSON `404`（`{"error": "Not Found"}`）。
- **双前缀挂载**：全部接口同时挂载在根路径 `/` 和 `/api` 下（如 `/pokemon` 与 `/api/pokemon` 等价），兼容 Vite dev proxy、Nginx/Caddy 同源反代及独立 API 域名直连。
- **CORS 白名单**：通过 `ALLOWED_ORIGINS`（逗号分隔，默认 `*`）配置允许来源。
- **响应压缩与缓存**：全局启用 Gzip（自动排除图片后缀与 `/image-proxy`）；高频只读 GET 接口返回 `Cache-Control: public, max-age=300`。
- **响应格式**：
  - 成功：`{ "data": ... }`
  - 错误：`{ "error": "..." }`
  - 分页（仅传入 `limit` 参数时返回分页字段）：`{ "data": [...], "offset": 0, "limit": 20, "hasMore": true, "total": 1025 }`（部分接口如 learnset 使用 `limit+1` 策略判断 `hasMore`，不返回 `total`，客户端应以 `hasMore` 为准）。

### 启动方式

```bash
# 连接 PostgreSQL（默认读取 backend/.env 中的 DATABASE_URL，监听 0.0.0.0:3030）
make dev-api

# 直接运行二进制与参数查看
cd backend && go run ./cmd/api --help
```

---

## 二、全量端点总览

| 分组 | 方法与路径（均支持 `/api` 前缀） | 用途 |
| --- | --- | --- |
| **系统** | `GET /health` | 服务健康与数据库连通性检查 |
| **宝可梦** | `GET /pokemon` | 统一宝可梦列表（`?view=card` 默认轻量卡片 / `?view=table` 含种族值与特性，支持 `sort=usage` 形态级排行） |
| | `GET /pokemon/cards` | 兼容别名，等价 `GET /pokemon?view=card` |
| | `GET /pokemon/table` | 兼容别名，等价 `GET /pokemon?view=table` |
| | `GET /pokemon/cards/:id/position` | 计算指定宝可梦/形态在当前筛选列表中的位置索引 |
| | `GET /pokemon/:id` | 宝可梦完整详情（支持数字 ID / 中文名，可选 `?seasonId=`） |
| | `GET /pokemon/:id/summary` | 宝可梦轻量摘要 |
| | `GET /pokemon/:id/evolution` | 宝可梦进化链与形态变化链 |
| | `GET /pokemon/:id/learnset/meta` | 招式表元信息（可用世代、形态列表 `LearnsetFormMeta[]`、版本） |
| | `GET /pokemon/:id/learnset` | 招式学习表（按 `generation`、`formId`、`version`、`method`、`search` 筛选） |
| | `GET /pokemon/:id/usage` | Champions 对战使用率详情（招式/道具/特性/性格/SP分布/队友/近 30 日排名变化与趋势） |
| | `GET /pokemon/:id/usage/history` | Champions 每日使用率排名历史（`?seasonId=&format=&formId=&days=30`） |
| **Champions** | `GET /champions/seasons` | Champions 赛季列表 |
| | `GET /champions/seasons/:id/rules` | 指定赛季对应赛制的合规可用池（`pokemonIds`、`formIds`、`itemIds`） |
| **招式** | `GET /moves` / `GET /moves/:id` | 招式列表与详情 |
| | `GET /moves/:id/position` | 招式在当前筛选列表中的位置 |
| | `GET /moves/:id/pokemon` | 可学习该招式的宝可梦反查 |
| **特性** | `GET /abilities` / `GET /abilities/:id` | 特性列表与详情 |
| | `GET /abilities/:id/position` | 特性在当前筛选列表中的位置 |
| | `GET /abilities/:id/pokemon` | 拥有该特性的宝可梦反查 |
| **道具** | `GET /items` / `GET /items/:id` | 道具列表与详情 |
| | `GET /items/:id/position` | 道具在当前筛选列表中的位置 |
| **场地效果** | `GET /field-effects` / `GET /field-effects/:id` | 天气/场地/异常状态/场侧/全场列表（支持 `?kind=1..5`）与详情 |
| **对战计算** | `POST /battle/damage` | Goja 内嵌 `@fakedplains/smogon-calc` 伤害计算（Gen 0–9） |
| **搜索与解析** | `GET /search` | 全局跨表搜索（宝可梦/招式/特性/道具/场地效果） |
| | `POST /resolve-names` | 批量中/英文名或 ID 解析（供 Showdown 导入导出与队伍分析） |
| **图片代理** | `GET / HEAD /image-proxy` | 代理 52Poké CDN 图片（防盗链绕过 + 磁盘缓存） |

---

## 三、核心端点参数与响应说明

### 3.1 健康检查：`GET /api/health`

```json
{ "ok": true, "service": "pokemon-localdex-api", "dataSource": "postgres", "runtime": "go" }
```
数据库不可用时返回 HTTP `503` 与 `"ok": false`、`error` 字段；`dataSource` 为 `postgres`。

### 3.2 宝可梦列表：`GET /api/pokemon`（兼容 `/pokemon/cards` · `/pokemon/table`）

| 参数 | 类型 | 说明 |
| --- | --- | --- |
| `view` | string | `card`（默认，仅返回属性与官图）或 `table`（附加种族值与特性） |
| `q` | string | 模糊搜索（中/英/日文名） |
| `type` | string | 属性筛选，支持逗号分隔（如 `火,飞行`） |
| `generation` | number | 按初登场世代筛选 |
| `seasonId` | number | 按 Champions 赛季数据库 ID 筛选可用池 |
| `format` | string | `single` 或 `double`（配合 `seasonId`） |
| `sort` | string | `usage`（需配合 `seasonId`）或 `speed` / `spe` |
| `order` | string | `asc` 或 `desc`（`sort=speed` 时默认 `desc`） |
| `limit` / `offset` | number | 分页参数（无跨表过滤/排序时直接下推数据库 `LIMIT/OFFSET`） |

- 当 `sort=usage` 且存在 `seasonId` 时，列表切换为**形态级使用率排行模式**，额外返回 `formId`、`formType`、`formName`、`usageRank` 与 `usageRankChange`（较上一快照日变化，正数表示上升）。
- `/pokemon/cards` 与 `/pokemon/table` 保留为兼容别名，分别等价于 `GET /pokemon?view=card` 与 `GET /pokemon?view=table`。
- 位置查询 `GET /api/pokemon/cards/:id/position` 支持同名筛选与排序参数（含 `sort=usage`/`speed`）及可选 `formId`，返回 `{ "data": { "position": 12 } }`。

### 3.3 宝可梦详情与招式表

- **`GET /api/pokemon/:id`**（`:id` 支持数字 ID 或中文名；可选 `?seasonId=` 仅返回该赛季可用形态）：返回物种信息、全形态（`typeVariants`、`statVariants`、`abilityVariants`、`images`）、进化链与世代可用性。
- **`GET /api/pokemon/:id/learnset/meta`**：返回 `{ generations, forms: LearnsetFormMeta[], versionsByGen }`。前端必须消费 `forms` 中的 `formId`（旧 `formKeys` / `formType` 查询参数已移除）。
- **`GET /api/pokemon/:id/learnset`**：支持 `generation`（默认 `9`，`99` 表示 Champions）、`formId`、`version`、`method`、`search`、`limit`、`offset`。响应包含 `formId`、`effectiveFormId`、`usesDefaultLearnset`、`gameVersionCode`，且 `offset=0` 时附带 `methodCounts`。指定形态无自有招式时自动回退至 `default` 形态。

### 3.4 Champions 使用率与赛制规则

- **`GET /api/pokemon/:id/usage?seasonId=2&format=double&formId=6`**：
  - `seasonId` 必填；`format` 默认 `double`；**强烈建议始终传 `formId`**，以精准区分不同形态的使用率。
  - 返回 `rank`、`seasonId`、`seasonCode`、`regulationCode`、`format`、`moves`（含属性/分类）、`items`（含图片 URL）、`abilities`、`natures`（含 `plus`/`minus`）、`spreads`（六维 EV/SP）与 `teammates`（形态级名称与官方图）。
- **`GET /api/champions/seasons/:id/rules`**：返回该赛季合规池 `{ seasonId, seasonCode, regulationId, regulationCode, regulationName, pokemonIds, formIds, itemIds }`，用于队伍合规校验。

### 3.5 招式、特性、道具、场地效果

- **招式**：`GET /api/moves` 支持 `q`、`type`、`category`（`物理`/`特殊`/`变化`）、`generation`（按初登场世代筛选）、`limit`、`offset`。详情 `GET /api/moves/:id`、反查 `GET /api/moves/:id/pokemon`。
- **特性**：`GET /api/abilities` 支持 `q`、`generation`（按初登场世代筛选）、`limit`、`offset`。详情 `GET /api/abilities/:id`、形态级反查 `GET /api/abilities/:id/pokemon`（返回 `formId` 及非默认形态的 `formType`/`formName` 与对应形态立绘、属性）。
- **道具**：`GET /api/items` 支持 `q`、`category`、`limit`、`offset`。详情 `GET /api/items/:id`（兼容数字 ID、`legacy_id`、中文名）。
- **场地效果**：`GET /api/field-effects?kind=1..5`（1=天气、2=场地、3=异常状态、4=场侧、5=全场）；详情 `GET /api/field-effects/:id` 返回修正明细、世代记录与触发来源。

### 3.6 伤害计算：`POST /api/battle/damage`

调用 `battle.CalculateDamage(ctx, input, store)`。请求体为 `battle.DamageCalcInput`（必填 `generation`、`attacker`、`defender`、`move`；`attacker`/`defender` 至少提供 `pokemonId` 或 `name`，推荐同时传 `formId`、`abilityId`、`itemId`）。
返回完整伤害区间、百分比、16 乱数 `damageRolls`、中文伤害描述及 `breakdown` 修正拆解。

### 3.7 全局搜索、名称批量解析与图片代理

- **`GET /api/search?q=喷火龙&limit=5`**（`limit` 范围 `1..20`，默认 `5`）：聚合返回 `{ pokemon, moves, abilities, items, fieldEffects }`。
- **`POST /api/resolve-names`**：请求体按需传入 `pokemon` / `items` / `abilities` / `moves` 数组（支持 ID 或中/英文名 `query`），按输入顺序返回标准化对象（供 Showdown / Pokepaste 导入导出使用）。
- **`GET / HEAD /api/image-proxy?url=<encoded>`**：仅放行白名单图片域名，本地落盘缓存到 `IMAGE_CACHE_DIR`，用于绕过 52Poké CDN 防盗链。

---

## 四、客户端调用入口

- **Web 端**：统一经 `frontend/web/src/utils/api.ts` 中的 `unifiedApi` 发起请求；默认同源 `/api/*`，独立 API 域名部署时通过 `VITE_API_BASE_URL` 配置。
- **小程序端**：统一经 `frontend/miniprogram/src/utils/api.js`（`Taro.request`）发起请求，基址通过 `API_BASE_URL` 在 Taro `defineConstants` 编译期注入。
