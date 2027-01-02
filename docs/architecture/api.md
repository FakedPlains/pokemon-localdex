# HTTP API 接口约定

> **权威来源**：路由与状态码以 `backend/internal/api/` 为准，响应字段以 `backend/internal/service/` 的 JSON tag 与 `backend/internal/battle/types.go` 为准。
> 本文是前后端联调的接口约定。架构分层与部署见 [`overview.md`](./overview.md)，表结构见 [`database.md`](./database.md)。

实现落点：`backend/internal/api/server.go`（路由与中间件）、`handler_*.go`、`rate_limit.go`、`backend/internal/imageproxy/`（图片代理引擎）、`backend/internal/service/`（DTO）、`backend/cmd/api/main.go`（组合根）。

---

## 一、通用约定

- **双前缀**：每个接口同时挂在 `/` 与 `/api`（`/pokemon` 与 `/api/pokemon` 等价）。下文路径省略 `/api`。
- **未知路由**：HTTP `200`，统一错误信封 `{"code":40400,"msg":"接口不存在","data":null}`。
- **CORS**：`ALLOWED_ORIGINS` 逗号分隔，默认 `*`。允许方法 `GET, HEAD, POST, DELETE, OPTIONS`。
- **Gzip**：全局开启；排除图片后缀与 `/image-proxy`、`/api/image-proxy`。
- **只读缓存**：走 `respondReadOK` 的 GET 返回 `Cache-Control: public, max-age=300, stale-while-revalidate=3600`。`/health`、`POST /battle/damage`、`POST /battle/damage/quick`、`POST /resolve-names` 不带该头。图片代理单独使用 30 天 immutable 缓存。
- **请求体与分页保护**：`POST` / `PUT` / `PATCH` 请求体大小上限 `2 MiB`（超限返回 HTTP `200` + `code: 41300`）；目录与反查列表接口（`/pokemon*`、`/moves`、`/abilities`、`/items`、`/moves/:id/pokemon`、`/abilities/:id/pokemon`）省略 `limit` 时默认 `40` 并钳制在 `1..200`，负 `offset` 钳制为 `0`；单物种单世代招式表 `/pokemon/:id/learnset` 允许省略 `limit` 拉取完整招式表（显式传入时钳制在 `1..500`）；`POST /resolve-names` 每类数组上限 `200` 条。
- **零值省略**：带 `omitempty` 的字段在零值时不出现。文档里的示例展示有值形态。
- **资源定位**：宝可梦、招式、特性、道具的详情 `:id` 接受正整数主键或精确中文名 `name_zh`。列表定位接口（`/position`、反查）的 `:id` 必须是正整数。
- **入参强校验**：所有 query / path / JSON body 参数在 Handler 层统一校验（正整数 ID、世代编号 `1..20` 或 `99`、查询串上限 100 字符、枚举白名单及合法整数分页），非法输入一律返回 HTTP `200` + `code: 40000`。

### 1.1 统一响应信封与业务码（ARCH-08）

除二进制流（`GET`/`HEAD /image-proxy`）与健康探针（`GET /health`）外，**所有 JSON 接口（含未知路由、入参校验失败、业务异常与系统异常）统一返回 HTTP `200`** 与固定三字段信封 `{"code": number, "msg": string, "data": any}`：

| 场景 | HTTP | Body |
| --- | --- | --- |
| 成功（单对象） | `200` | `{ "code": 0, "msg": "success", "data": <T> }` |
| 成功（查无单条记录） | `200` | `{ "code": 0, "msg": "success", "data": null }` |
| 成功（无分页列表 / 空列表） | `200` | `{ "code": 0, "msg": "success", "data": { "list": [...] } }` |
| 成功（传入 `limit` 的分页列表） | `200` | `{ "code": 0, "msg": "success", "data": { "list": [...], "offset": 0, "limit": 20, "hasMore": true } }` |
| 分页且服务层给出总数 | `200` | 在 `data` 对象内增加 `"total": 1025` |
| 业务/入参/系统失败 | `200` | `{ "code": <非0>, "msg": "<可读中文提示>", "data": null }` |

**统一业务码常量**（同步定义于 `backend/internal/api/response.go` 与 `frontend/shared-types/src/constants.ts`）：

| `code` | 含义 | 说明 |
| :---: | --- | --- |
| `0` | 成功 | `msg` 固定 `"success"`；查无记录/空列表属于正常成功 |
| `40000` | 入参校验失败 | 非法 ID、缺少必填项、非 JSON、数组条数超限等 |
| `40400` | 未知路由 | 仅用于 `NoRoute` 未匹配路径 |
| `41300` | 请求体过大 | 请求体超过 `2 MiB` |
| `42200` | 业务异常 | 伤害计算规则/实体解析失败等业务层错误 |
| `42900` | 请求过于频繁 | 每 IP 限流触发（如 `/battle/damage`、`/battle/damage/quick`） |
| `50000` | 系统异常 | 内部/数据库错误，服务端记日志，对外固定 `"服务内部异常，请稍后重试"` |
| `50300` | 依赖不可用/超时 | 计算超时或请求取消 |

列表接口（图鉴 / 招式 / 特性 / 道具）用 `limit+1` 判断 `hasMore`，**不返回 `total`**。招式反查、特性反查在传入 `limit` 时**会返回 `total`**。客户端应以 `data.hasMore` 决定是否继续翻页。

`offset` 为 0 起算的跳过条数。`position` 为当前筛选排序下的 **0 起算下标**。

### 1.2 公共对象

**StatBlock**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `hp` `atk` `def` `spa` `spd` `spe` | number | 六维数值 |

**ImageAsset**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `url` | string | 图片地址 |
| `alt` | string? | 替代文本 |

**SourceMeta**（三者皆空则整个对象省略）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `url` | string | 来源页 |
| `title` | string | 来源标题 |
| `fetchedAt` | string | 抓取时间 |

**GenerationRecord**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `generation` | number | 世代 |
| `gameVersionCode` | string? | 版本代码，如 `sv` |
| `gameVersionName` | string? | 版本中文名 |
| `description` | string? | 该世代描述 |
| `notes` | string? | 备注 |
| `versionExclusive` | boolean? | 是否版本独占 |

**形态图片 `images`**：`map`，键为 `official` / `shinyOfficial` / `sprite` / `shinySprite`，值为 `ImageAsset`。

---

## 二、端点索引

| 分组 | 方法与路径 | 成功 `data` 类型 |
| --- | --- | --- |
| 系统 | `GET /health` | 无 `data` 信封，见 §3.1 |
| 图鉴 | `GET /pokemon` | `{ list: PokemonListItem[], offset?, limit?, hasMore? }` |
| | `GET /pokemon/cards` | 同 `GET /pokemon?view=card` |
| | `GET /pokemon/table` | 同 `GET /pokemon?view=table` |
| | `GET /pokemon/cards/:id/position` | `{ position }` \| `null` |
| | `GET /pokemon/:id` | `PokemonEntry` \| `null` |
| | `GET /pokemon/:id/summary` | `PokemonSummaryDetail` \| `null` |
| | `GET /pokemon/:id/evolution` | `{ list: EvolutionStep[], pokemonId }` \| `null` |
| | `GET /pokemon/:id/learnset/meta` | `LearnsetMeta & { pokemonId }` \| `null` |
| | `GET /pokemon/:id/learnset` | `{ list: LearnsetRecord[], pokemonId, ... }` \| `null` |
| | `GET /pokemon/:id/usage` | `PokemonUsageData` \| `null` |
| | `GET /pokemon/:id/usage/history` | `PokemonUsageRankHistoryData` \| `null` |
| Champions | `GET /champions/seasons` | `{ list: ChampionsSeasonSummary[] }` |
| | `GET /champions/seasons/:id/rules` | `ChampionsSeasonRules` \| `null` |
| | `GET /champions/seasons/:id/speed-meta` | `{ list: ChampionsSpeedMetaEntry[] }` |
| 招式 | `GET /moves` | `{ list: MoveSummary[], offset?, limit?, hasMore? }` |
| | `GET /moves/:id` | `MoveEntry` \| `null` |
| | `GET /moves/:id/position` | `{ position }` \| `null` |
| | `GET /moves/:id/pokemon` | `{ list: PokemonByMoveEntry[], offset?, limit?, hasMore?, total? }` |
| 特性 | `GET /abilities` | `{ list: AbilitySummary[], offset?, limit?, hasMore? }` |
| | `GET /abilities/:id` | `AbilityEntry` \| `null` |
| | `GET /abilities/:id/position` | `{ position }` \| `null` |
| | `GET /abilities/:id/pokemon` | `{ list: PokemonByAbilityEntry[], offset?, limit?, hasMore?, total? }` |
| 道具 | `GET /items` | `{ list: ItemSummary[], offset?, limit?, hasMore? }` |
| | `GET /items/:id` | `ItemEntry` \| `null` |
| | `GET /items/:id/position` | `{ position }` \| `null` |
| 场地 | `GET /field-effects` | `{ list: FieldEffectSummary[] }` |
| | `GET /field-effects/:id` | `FieldEffectDetail` \| `null` |
| 对战 | `POST /battle/damage` | `DamageCalcResult` |
| | `POST /battle/damage/quick` | `QuickDamageResult` |
| 名称解析 | `POST /resolve-names` | `ResolveNamesResponse` |
| 图片 | `GET` / `HEAD /image-proxy` | 图片字节，非 JSON |

---

## 三、图鉴与 Champions

### 3.1 `GET /health`

无 query。成功 `200`（无 `data` 信封）：

```json
{
  "ok": true,
  "service": "pokemon-localdex-api",
  "dataSource": "postgres",
  "runtime": "go"
}
```

数据库不可达时 `503`，同一结构并增加 `error`，`ok` 为 `false`。

### 3.2 `GET /pokemon`

兼容别名：`GET /pokemon/cards` 强制 `view=card`；`GET /pokemon/table` 强制 `view=table`。

**Query**

| 参数 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `view` | string | `card` | 白名单 `card` 或 `table`（非法值返回 `code: 40000`）。仅 `table` 返回特性与种族值 |
| `q` | string | | 名称模糊搜索（上限 100 字符，超长返回 `code: 40000`） |
| `type` | string | | 属性，逗号分隔，如 `火,飞行` |
| `generation` | number | | 初登场世代（`1..20` 或 `99`；非法非空值返回 `code: 40000`） |
| `seasonId` | number / `"latest"` | | Champions 赛季主键或 `"latest"`（自动解析当前活跃赛季；库中无赛季时平滑降级为 `sort=dex`）；非法非空值返回 `code: 40000` |
| `format` | string | | 白名单 `single` / `double`（配合 `seasonId`；非法非空值返回 `code: 40000`） |
| `sort` | string | `dex` | 白名单 `dex` / `id`、`usage`（须有 `seasonId`）或 `speed` / `spe`（非法非空值返回 `code: 40000`） |
| `order` | string | 依 `sort` 而定 | 白名单 `asc` 或 `desc`（非法非空值返回 `code: 40000`）。`dex` / `usage` 默认 `asc`，`speed` 默认 `desc` |
| `limit` | number | | 须为整数（非法值返回 `code: 40000`）；传入后才返回分页字段并按上限钳制 |
| `offset` | number | `0` | 须为整数（非法值返回 `code: 40000`）；负数钳制为 `0` |

`sort=usage` 时列表变为**形态级排行**，条目带 `formId`、`formType`、`formName`、`usageRank`、`usageRankChange`。`usageRankChange = 上一快照名次 - 当前名次`，**大于 0 表示排名上升**。

**`data[]`：PokemonListItem**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | number | 物种 ID |
| `dexNumber` | number | 图鉴编号 |
| `nameZh` | string | 中文名 |
| `nameEn` | string? | 英文名 |
| `primaryType` | string? | 主属性 |
| `secondaryType` | string? | 副属性 |
| `image` | ImageAsset? | 官图 |
| `abilities` | string[]? | 仅 `view=table` |
| `hiddenAbility` | string? | 仅 `view=table` |
| `baseStats` | StatBlock? | 仅 `view=table` |
| `usageRank` | number? | 仅使用率排序 |
| `usageRankChange` | number? | 仅使用率排序 |
| `formId` | number? | 仅使用率排序 |
| `formType` | string? | 仅使用率排序 |
| `formName` | string? | 仅使用率排序 |

```json
{
  "code": 0,
  "msg": "success",
  "data": {
    "list": [
      {
        "id": 6,
        "dexNumber": 6,
        "nameZh": "喷火龙",
        "nameEn": "Charizard",
        "primaryType": "火",
        "secondaryType": "飞行",
        "image": { "url": "https://..." }
      }
    ],
    "offset": 0,
    "limit": 20,
    "hasMore": true
  }
}
```

内部错误返回 HTTP `200`、`code: 50000`。

### 3.3 `GET /pokemon/cards/:id/position`

`:id` 必须是数字物种 ID。Query 与列表相同，另加可选 `formId`（使用率排序时区分形态）。

成功 `200`：`{ "data": { "position": 12 } }`。

| 状态 | `error` |
| --- | --- |
| `400` | `Invalid pokemon ID` |
| `404` | `Pokemon not found in current list` |
| `500` | 服务端错误原文 |

### 3.4 `GET /pokemon/:id` 与 `GET /pokemon/:id/summary`

`:id` 为数字 ID 或中文名。Query：`seasonId`（可选）。传入后只保留该赛季可用形态。

详情成功 `data` 为 `PokemonEntry` = `PokemonSummaryDetail` + `evolutionChain`。摘要不带进化链。

**PokemonSummaryDetail**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | number | 物种 ID |
| `dexNumber` | number | 图鉴编号 |
| `nameZh` | string | |
| `nameJa` | string? | |
| `nameEn` | string? | |
| `primaryType` / `secondaryType` | string? | 默认形态当前属性 |
| `abilities` | string[] | 默认形态特性名 |
| `hiddenAbility` | string? | |
| `baseStats` | StatBlock? | |
| `image` / `shinyImage` | ImageAsset? | |
| `category` | string? | 分类 |
| `heightM` | number? | 身高（米） |
| `weightKg` | number? | 体重（千克） |
| `forms` | PokemonFormEntry[] | 形态列表 |
| `source` | SourceMeta? | |

**PokemonFormEntry**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | number | `formId` |
| `formKey` | string | |
| `formType` | string | `default` 为默认形态，不做字符串猜测 |
| `formCategory` | string | |
| `canonicalNameZh` | string | |
| `displayNameZh` | string | 展示名 |
| `nameZh` | string | |
| `nameEn` | string? | |
| `isDefault` | boolean | |
| `sortOrder` | number | |
| `category` | string? | 形态分类 |
| `heightM` | number? | 形态身高（米） |
| `weightKg` | number? | 形态体重（千克；超极巨化未知体重省略） |
| `introducedGeneration` | number? | 形态初登场世代 |
| `primaryType` / `secondaryType` | string? | |
| `abilities` | FormAbilityItem[] | 见下 |
| `baseStats` | StatBlock? | |
| `images` | map | 见 §1.2 |
| `statVariants` | FormStatVariant[]? | 跨世代种族值 |
| `typeVariants` | FormTypeVariant[]? | 跨世代属性 |
| `abilityVariants` | FormAbilityVariant[]? | 跨世代特性 |
| `requiredItem` | RequiredItemInfo? | 形态所需道具 |

**FormAbilityItem**：`nameZh`、`isHidden`、`abilityId?`、`description?`。

**FormStatVariant / FormTypeVariant / FormAbilityVariant**：`generation`（生效起始世代：`0`=默认基准、`1..N`=主系列第 N 世代起、`99`=Champions）、`gameVersionCode?`（空串省略，非空如 `CHAMP`/`ZA` 表示版本专属覆盖），以及对应的 `baseStats` / `primaryType`+`secondaryType` / `abilities`。

**RequiredItemInfo**：`id`（字符串）、`nameZh`、`imageUrl?`。

**EvolutionStep**（仅详情的 `evolutionChain` 与 `/pokemon/:id/evolution`；当链缺少 `stage = 0` 根记录时由服务端自动在头部补全链首 `stage = 0` 节点）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `fromPokemonId` | number? | 进化前物种；链首（`stage = 0`）可空 |
| `fromNameZh` | string? | |
| `fromFormId` | number? | |
| `fromFormName` | string? | 进化前非默认形态展示名 |
| `fromTypes` | string[]? | 进化前当前世代属性 |
| `fromImage` | ImageAsset? | 进化前官图 |
| `toPokemonId` | number | |
| `toNameZh` | string | |
| `toFormId` | number? | |
| `toFormName` | string? | 非默认形态展示名 |
| `stage` | number | |
| `method` | string? | |
| `condition` | string? | |
| `item` | string? | 进化道具名 |
| `level` | number? | |
| `toTypes` | string[]? | |
| `toImage` | ImageAsset? | |

未找到：`404` `{ "error": "Pokemon not found" }`。

### 3.5 `GET /pokemon/:id/evolution`

`:id` 为数字 ID 或中文名。无 query。

```json
{
  "code": 0,
  "msg": "success",
  "data": {
    "list": [/* EvolutionStep */],
    "pokemonId": 6
  }
}
```

无进化链时 `data.list` 为 `[]`。未找到物种时 `data` 为 `null`（`code: 0`）。

### 3.6 `GET /pokemon/:id/learnset/meta`

`:id` 为数字 ID 或中文名。无 query。

```json
{
  "code": 0,
  "msg": "success",
  "data": {
    "pokemonId": 6,
    "generations": [1, 9, 99],
    "forms": [/* LearnsetFormMeta */],
    "versionsByGen": { "9": [{ "code": "sv", "name": "朱·紫" }] }
  }
}
```

**LearnsetFormMeta**：`formId`、`formType`、`formCategory`、`canonicalNameZh?`、`displayNameZh?`、`nameZh`、`nameEn?`、`isDefault`、`hasOwnMovesByGeneration?`（`{ "<generation>": true }`，表示该形态在该世代有自有招式）。

前端筛选必须使用 `forms[].formId`。`generation = 99` 表示 Champions。未找到物种时 `data` 为 `null`（`code: 0`）。

### 3.7 `GET /pokemon/:id/learnset`

**Query**

| 参数 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `generation` | number | `9` | `99` = Champions |
| `formId` | number | | 指定形态；无自有招式时回退默认形态 |
| `version` | string | | 游戏版本代码；传空字符串也视为显式传入 |
| `method` | string | | 学习方式 |
| `search` | string | | 招式名搜索 |
| `limit` | number | | 传入后才返回 `offset` / `limit` / `hasMore`（钳制 `1..200`） |
| `offset` | number | `0` | `0` 时额外返回 `methodCounts` |

所有元信息与分页字段均收口于 `data` 对象内（未找到物种时 `data: null`）：

| 字段（`data.*`） | 类型 | 说明 |
| --- | --- | --- |
| `list` | LearnsetRecord[] | 招式列表 |
| `pokemonId` | number | |
| `generation` | number | |
| `formId` | number | 请求的形态 |
| `effectiveFormId` | number | 实际取招式的形态 |
| `usesDefaultLearnset` | boolean | 是否回退到默认形态招式 |
| `gameVersionCode` | string? | 仅当请求传了 `version` |
| `methodCounts` | object? | 仅 `offset=0`，键为学习方式、值为条数 |
| `offset` / `limit` / `hasMore` | | 仅当传入 `limit` |

**LearnsetRecord**：`moveId?`、`moveNameZh`、`learnMethod`、`level?`、`tmNumber?`、`moveType?`、`moveCategory?`、`movePower?`、`moveAccuracy?`、`movePP?`、`moveDescription?`。

### 3.8 `GET /pokemon/:id/usage`

**Query**

| 参数 | 类型 | 必填 | 默认 | 说明 |
| --- | --- | --- | --- | --- |
| `seasonId` | number | 是 | | 赛季主键，`0` 视为缺失 |
| `format` | string | | `double` | `single` 或 `double` |
| `formId` | number | | | 应始终传入，以区分形态 |

`data` 为 **PokemonUsageData**：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `formId` | number? | 该条使用率记录对应的形态主键 `pokemon_forms.id`（不传 `formId` 查物种时按 `rank ASC, form_id ASC` 确定性返回最高排名形态） |
| `rank` | number | 当前名次 |
| `previousRank` | number? | 上一快照名次 |
| `rankChange` | number? | `previousRank - rank`，大于 0 表示上升 |
| `rankHistory` | `PokemonUsageRankHistoryPoint[]?` | 近期每日名次（含 `date` / `rank` / `seasonId` / `seasonCode` / `regulationCode`） |
| `updatedAt` | string? | |
| `seasonId` | number | |
| `seasonCode` | string | |
| `regulationCode` | string | |
| `format` | string | |
| `abilities` | PokemonUsageAbility[] | `id?` `nameZh` `rank` `usage` |
| `items` | PokemonUsageItem[] | 同上 + `imageUrl?` |
| `natures` | PokemonUsageNature[] | `natureId` `nameZh` `rank` `usage` `plus?` `minus?`（`atk`/`def`/`spa`/`spd`/`spe`） |
| `moves` | PokemonUsageMove[] | `id?` `nameZh` `type?` `category?` `rank` `usage` |
| `spreads` | PokemonUsageSpread[] | `rank` `usage` + 六维 `hp` `atk` `def` `spa` `spd` `spe` |
| `teammates` | PokemonUsageTeammate[] | `pokemonId?` `formId?` `nameZh` `rank` `iconUrl?` |

`usage` 为 0–100 的百分比数值。

| 状态 | `error` |
| --- | --- |
| `400` | `seasonId is required` |
| `404` | `Pokemon not found` 或 `No usage data found` |

### 3.9 `GET /pokemon/:id/usage/history`

支持按**单赛季**、**同规则跨赛季**、**全部历史赛季**三个维度查询每日排名折线及各赛季真实完整摘要。

**Query**

| 参数 | 类型 | 必填 | 默认 | 说明 |
| --- | --- | --- | --- | --- |
| `scope` | string | | `season`（传入 `regulationCode` 时推导为 `regulation`） | `season` \| `regulation` \| `all` |
| `seasonId` | number | 条件必填 | | `scope=season` 时必填正整数；`scope=regulation` 且未传 `regulationCode` 时必填正整数（自动反查所属规则）；`scope=all` 可省略 |
| `regulationCode` | string | | | `scope=regulation` 时按规则代码筛选，长度 ≤ 32 |
| `format` | string | | `double` | `double` 或 `single` |
| `formId` | number | | | 可选正整数，建议始终传入以区分形态 |
| `days` | number | | `season`: `30`；跨赛季: `365` | 可选正整数；单赛季钳制 `1..365`，跨赛季钳制 `1..1095`（SQL 层 `LIMIT` 裁剪） |

`data` 为 **PokemonUsageRankHistoryData**（查无宝可梦或无记录时 `code: 0, data: null`）：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `scope` | string | `season` \| `regulation` \| `all` |
| `currentRank` | number | 最新有数据赛季的当前排名 |
| `previousRank` | number? | 倒数第二个统计日排名 |
| `rankChange` | number? | `previousRank - latestRank`，大于 0 表示上升 |
| `seasonId` / `seasonCode` / `regulationCode` | number / string | 最新有数据赛季的标识 |
| `format` | string | `double` 或 `single` |
| `updatedAt` | string? | 最新抓取时间（上海时区 RFC3339） |
| `history` | `PokemonUsageRankHistoryPoint[]` | 窗口内按日升序点位（`date`、`rank`、`seasonId?`、`seasonCode?`、`regulationCode?`）；换季同日重叠保留较新赛季 |
| `seasons` | `PokemonUsageRankSeasonSegment[]?` | 按时间升序的**真实全赛季摘要**（SQL 单表 `GROUP BY` 聚合，不受 `days` 窗口截断影响）：`seasonId`、`seasonCode`、`regulationCode`、`startDate?`、`endDate?`、`pointCount`、`latestRank`、`bestRank`、`worstRank` |

入参校验失败（非法 `scope`/`format`/`seasonId`/`formId`/`days`、超长 `regulationCode` 或缺少必填条件）统一返回 HTTP `200` + `code: 40000`。

### 3.10 `GET /champions/seasons`

无 query。`data` 为 **ChampionsSeasonSummary[]**：`id`、`seasonCode`、`regulationCode`、`regulationName?`、`startAt?`、`endAt?`（上海时区 RFC3339）、`periodText?`。无数据时为 `[]`。

### 3.11 `GET /champions/seasons/:id/rules`

`:id` 为正整数赛季主键。

`data` 为 **ChampionsSeasonRules**：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `seasonId` | number | |
| `seasonCode` | string | |
| `regulationId` | number? | 未绑定赛制时省略，三个 ID 数组为空 |
| `regulationCode` | string | |
| `regulationName` | string? | |
| `specialFeature` | string? | |
| `heldItemRule` | string? | |
| `battleTime` | string? | |
| `pokemonIds` | number[] | 升序、去重 |
| `formIds` | number[] | 升序、去重；赛制行 `form_id` 为空时展开该物种全部形态 |
| `itemIds` | number[] | 升序、去重 |

| 状态 | `error` |
| --- | --- |
| `400` | `Invalid season ID` |
| `404` | `Season not found` |

### 3.12 `GET /champions/seasons/:id/speed-meta`

批量聚合指定 Champions 赛季热门排位宝可梦（形态级）的真实速度分布画像，供详情页速度线联动对比使用（服务端 5 分钟 TTL 内存缓存 + `singleflight` + HTTP 300s 缓存）。

`:id` 为正整数赛季主键。

**Query**

| 参数 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `format` | string | `double` | 仅支持 `double` 或 `single` |
| `limit` | number | `50` | 返回条数，正整数，最大钳制为 `100` |

**`data.list[]`：ChampionsSpeedMetaEntry**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `pokemonId` / `formId` / `dexNumber` | number | 物种与形态主键、图鉴号 |
| `nameZh` / `formName?` / `imageUrl?` | string | 展示名与形态官图 |
| `usageRank` / `baseSpe` | number | 赛季使用率排名、速度种族值 |
| `topNature?` / `topNatureSpeDir` | string | #1 性格名及速度方向（`up` / `neutral` / `down`） |
| `plusNaturePct` / `neutralNaturePct` / `minusNaturePct` | number | 加速 / 中性 / 减速性格总占比（%） |
| `topSpreads` | `{ spe, usage }[]` | 按速度 SP 合并聚合后的前 3 常见速度投入与占比（%） |
| `scarfPct?` / `boosterPct?` / `ironBallPct?` | number | 讲究围巾 / 驱劲能量 / 铁球系减速道具使用率（%，绑定 Mega/原始道具形态自动归零） |
| `speedAbilities?` | `{ nameZh, usage }[]` | 常见提速/降速特性（叶绿素、悠游自如、古代活性等）及占比（%）；切至 Mega/原始形态时取目标形态真实特性 |
| `resolvedItemName?` / `itemUsagePct?` / `isSecondaryForm?` | string / number / boolean | 当 #1 道具匹配 Mega/原始形态时主条目直接切换为对应形态；非 #1 道具匹配且使用率 `>= 30%` 时额外拆分出次高频形态条目（`isSecondaryForm: true`） |

无该赛季使用率数据时返回 `code: 0, data: { list: [] }`；非法参数返回 `code: 40000`。

---

## 四、招式、特性、道具、场地

### 4.1 `GET /moves`

**Query**：`q`、`type`、`category`（`物理` / `特殊` / `变化`）、`generation`（初登场世代）、`limit`、`offset`（默认 `0`）。

`data[]` 为 **MoveSummary**：`id`（字符串）、`number?`（主键 `< 10000` 时等于数字编号，极巨招式等合成 ID 省略）、`nameZh`、`nameJa?`、`nameEn?`、`type?`、`category?`、`power?`、`accuracy?`、`pp?`、`description?`、`introducedGeneration?`。

### 4.2 `GET /moves/:id`

`:id` 为数字 ID 或中文名。`data` 为 **MoveEntry** = MoveSummary + `effectDetail?` + `generations: GenerationRecord[]` + `source?`。

其中 `GenerationRecord`（招式/特性/道具/场地效果共用）包含：`generation`、`gameVersionCode?`、`gameVersionName?`、`description?`（多行纯文本摘要）、`notes?`、`versionExclusive?`、`structured?`（仅在变更包含表格或折叠历史时返回的 `{ blocks: GenerationContentBlock[] }`，支持 `text` / `list` / `kv` / `table` / `collapsible` 五种语义块）。

未找到：`404` `Move not found`。

### 4.3 `GET /moves/:id/position`

`:id` 必须是数字。Query 与列表筛选相同（不含分页）：`q`、`type`、`category`、`generation`。

成功：`{ "data": { "position": 0 } }`。`400` `Invalid move ID`；`404` `Move not found in current list`。

### 4.4 `GET /moves/:id/pokemon`

`:id` 非数字时直接 `200` `{ "data": [] }`。Query：`limit`、`offset`（默认 `0`）。传入 `limit` 时响应含 `total`。

**PokemonByMoveEntry**：`id`、`dexNumber`、`nameZh`、`nameJa?`、`nameEn?`、`primaryType?`、`secondaryType?`、`image?`（URL 字符串）、`learnMethods: string[]`。

### 4.5 `GET /abilities`

**Query**：`q`、`generation`、`limit`、`offset`。

**AbilitySummary**：`id`（字符串）、`number?`、`nameZh`、`nameJa?`、`nameEn?`、`description?`、`introducedGeneration?`。

### 4.6 `GET /abilities/:id`

`:id` 为数字 ID 或中文名。**AbilityEntry** = AbilitySummary + `effectDetail?` + `generations` + `source?`。未找到：`404` `Ability not found`。

### 4.7 `GET /abilities/:id/position`

Query：`q`、`generation`。成功 `{ "data": { "position": N } }`。`400` `Invalid ability ID`；`404` `Ability not found in current list`。

### 4.8 `GET /abilities/:id/pokemon`

`:id` 非数字时 `200` `{ "data": [] }`。Query：`limit`、`offset`。传入 `limit` 时含 `total`。

**PokemonByAbilityEntry**：物种字段同招式反查，另有 `isHidden`、`formId?`、`formType?`、`formName?`。非默认形态带回对应形态立绘与属性。

### 4.9 `GET /items`

**Query**：`q`、`category`、`limit`、`offset`。

**ItemSummary**：`id`（字符串）、`nameZh`、`nameJa?`、`nameEn?`、`category?`、`effectSummary?`、`imageUrl?`。

### 4.10 `GET /items/:id`

`:id` 为数字 ID 或中文名。**ItemEntry** = ItemSummary + `effectDetail?` + `introducedGeneration?` + `generations` + `source?`。未找到：`404` `Item not found`。

### 4.11 `GET /items/:id/position`

Query：`q`、`category`。成功 `{ "data": { "position": N } }`。`400` `Invalid item ID`；`404` `Item not found in current list`。

### 4.12 `GET /field-effects`

**Query**：`kind`（可选整数 `1..5`）、`q`（可选，上限 100 字符，按中/英/日名与描述模糊搜索）。不传则返回全部。

| `kind` | 含义 |
| --- | --- |
| `1` | 天气 |
| `2` | 场地 |
| `3` | 异常状态 |
| `4` | 场侧效果 |
| `5` | 全场效果 |

**FieldEffectSummary**：`id`、`kind`、`key`、`nameZh`、`nameEn?`、`nameJa?`、`description?`、`introducedGeneration?`、`maxTurns?`、`maxLayers?`。无分页信封以外的字段，始终 `{ "data": [...] }`。

### 4.13 `GET /field-effects/:id`

`:id` 必须是数字。`data` 为 **FieldEffectDetail** = FieldEffectSummary + `modifiers` + `sources` + `generations` + `source?`。

**FieldEffectModifier**：`id`、`fieldEffectId`、`effectType`、`trigger`、`target`、`modifierType`、`modifierValue`、`affectedStat`、`affectedType`、`affectedMoveFlag`、`affectedMoveCategory`、`conditionKey`、`params`、`generationStart`、`generationEnd`、`priority`、`note`。可空列在 JSON 中为 `null`。枚举整数含义见 [`database.md`](./database.md) 战斗效果表。

**FieldEffectSource**：`id`、`fieldEffectId`、`sourceType`（1=特性 / 2=招式 / 3=道具）、`sourceId`、`sourceName`、`triggerMethod`、`layers`、`turnsOverride`、`conditionKey`、`probability`、`generationStart`、`generationEnd`、`note`。

`400` `Invalid id`；`404` `Field effect not found`。

---

## 五、伤害计算、名称解析、图片代理

### 5.1 `POST /battle/damage`

`Content-Type: application/json`。**纯 ID 与整数枚举契约**：所有实体（宝可梦、形态、特性、道具、招式、性格）及对战枚举（属性/太晶、异常状态、招式分类、天气、场地、单双打、性别、强化能力、换人状态）均以整数传递，后端不做字符串文本匹配；`0` 或省略表示无/默认。ID 字段（`FlexID`）接受 JSON 正整数或数字字符串（如 `25` 或 `"25"`）。

**请求体 DamageCalcInput**

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `generation` | number | 是 | `0..9`（`0` 为 Champions） |
| `attacker` | PokemonCalcInput | 是 | 须提供有效正整数 `pokemonId` |
| `defender` | PokemonCalcInput | 是 | 同上 |
| `move` | MoveCalcInput | 是 | 须提供有效正整数 `id` |
| `field` | FieldCalcInput | | 省略则按单打空场地 |

**PokemonCalcInput**（攻防共用）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `pokemonId` | string \| number | 必填，正整数物种 ID |
| `formId` | string \| number | 可选正整数形态 ID（省略时取默认形态；显式传入时严格校验存在且归属 `pokemonId`，不静默回退） |
| `level` | number | 可选，`1..100`（默认 `50`） |
| `natureId` | number | 可选，`1..25` 性格 ID（省略或 `0` 默认 `13` 认真） |
| `abilityId` | string \| number | 可选正整数特性 ID（显式传入不存在的 ID 返回 `code: 42200`） |
| `abilityOn` | boolean? | 默认 `false`（对齐 `smogon-calc`，仅条件/开关类特性显式传 `true` 激活） |
| `itemId` | string \| number | 可选正整数道具 ID（显式传入不存在的 ID 返回 `code: 42200`） |
| `gender` | number | 可选，整数枚举：`0`=默认、`1`=雄性(M)、`2`=雌性(F)、`3`=无性别(N) |
| `evs` / `ivs` / `boosts` | BattleStatsTable | 六维，字段均可选：`evs` 在 Gen 0 为 `0..32` 且总和 `≤66`、Gen 3–9 为 `0..252` 且总和 `≤510`、Gen 1–2 为 `0..252`；`ivs` `0..31`；`boosts` `-6..6` |
| `curHP` | number? | 可选，`0..9999` |
| `status` | number | 可选，整数枚举：`0`=健康、`1`=烧伤、`2`=麻痹、`3`=中毒、`4`=剧毒、`5`=睡眠、`6`=冰冻 |
| `toxicCounter` | number | 可选，`0..15`（仅 `status=4` 生效） |
| `teraType` | number | 可选，整数枚举：`0`=无、`1..18`=标准属性 ID、`99`=星晶(Stellar) |
| `isDynamaxed` | boolean | |
| `alliesFainted` | number? | 可选，`0..5` |
| `boostedStat` | number | 可选，整数枚举：`0`=无、`2..6`=攻/防/特攻/特防/速、`99`=自动(auto) |
| `overrides.baseStats` | BattleStatsTable | 覆盖种族值（单项 `1..255`） |
| `overrides.types` | number[] | 覆盖属性 ID 数组（最多 2 个，每项 `1..18`，不可传 `99`） |

**MoveCalcInput**：`id`（必填正整数）、`isCrit`、`hits?`（`1..10`）、`timesUsed?`（`1..10`）、`timesUsedWithMetronome?`（`1..10`）、`useZ`、`useMax`、`isStellarFirstUse`、`overrides.basePower?`（`0..999`）、`overrides.type`（`0 | 1..18 | 99`）、`overrides.category`（`0`=无、`1`=物理、`2`=特殊、`3`=变化）。

**FieldCalcInput**：`gameType`（`0`/`1`=单打、`2`=双打）、`weather`（`0`=无、`1`=晴天、`2`=雨天、`3`=沙暴、`4`=雪、`5`=大日照、`6`=大雨、`7`=乱流、`8`=冰雹）、`terrain`（`0`=无、`1`=电气、`2`=青草、`3`=薄雾、`4`=精神）、`isGravity`、`isMagicRoom`、`isWonderRoom`、四个 `is*OfRuin`、`attackerSide`、`defenderSide`。

**SideInput**（布尔场地旗标，未列全名时按 Showdown 字段名）：`isSR`、`spikes`（`0..3`）、`steelsurge`、`isReflect`、`isLightScreen`、`isAuroraVeil`、`isProtected`、`isSeeded`、`isNightmared`、`isSaltCured`、`isForesight`、`isCharge`、`isFireBoost`、`isTailwind`、`isHelpingHand`、`isFlowerGift`、`isPowerTrick`、`isSteelySpirit`、`isFriendGuard`、`isBattery`、`isPowerSpot`、`isSwitching`（`0`=无、`1`=换入、`2`=换出）。

**成功 `200` 的 `data`：DamageCalcResult**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `min` / `max` | number | 伤害区间 |
| `average` | number | |
| `minPercent` / `maxPercent` | number | 相对防守方最大 HP（`defender.maxHP()`）的百分比 |
| `attackerHp` | number? | 攻击方最大 HP（极巨化时为翻倍后最大 HP） |
| `defenderHp` | number | 防守方最大 HP（极巨化时为翻倍后最大 HP） |
| `defenderCurHp` | number? | 防守方当前 HP（`defender.curHP()`） |
| `moveType` | string? | 运行时实际招式中文属性（反映皮肤特性/气象球/太晶爆发等变属性） |
| `moveCategory` | string? | 运行时实际招式分类（`physical` / `special` / `status`） |
| `movePower` | number? | 运行时实际招式威力（反映扫墓/拍落/打草结/杂技/太晶保底等动态威力） |
| `moveHits` | number? | 实际命中段数（连击招式 `> 1`） |
| `survivesAtOneHp` | boolean? | 是否触发满血保命（`气势披带` / `结实` 留 1 HP；若回合末伤害仍补刀则 `koN = 1`） |
| `koText` / `koTextZh` | string? | 含钉子、满血保命与回合末结算的原始英文/中文 KO 判定文本 |
| `koN` / `koChance` / `koGuaranteed` | number / number? / boolean? | 结构化 N-HKO 次数、概率（`0..1`）与是否确定击杀 |
| `recovery` | DamageRecoveryInfo? | 吸取/贝壳之铃/分担痛楚/超极巨幸福圆满回复信息（`min`、`max`、`minPercent`、`maxPercent`、`text`、`textZh`） |
| `recoil` | DamageRecoilInfo? | 反伤/踢空/挣扎反伤信息（`kind`：`recoil`/`crash`/`struggle`，及 `min`、`max`、`minPercent`、`maxPercent`、`text`、`textZh`） |
| `hazardDamage` | number? | 防守方入场场地钉子伤害 HP（隐形岩/撒菱/超极巨钢铁阵，计入厚底靴与魔法防守） |
| `eotDamage` | number? | 防守方单回合末净 HP 变动（不含剧毒递增；正值为回复、负值为扣血） |
| `description` | string | 英文描述 |
| `descriptionZh` | string | 中文描述（实体中文名均由后端按 ID 还原，并与保命修正后的 `koTextZh` 保持一致） |
| `damageRolls` | number[] | 16 档乱数（触发满血保命时保留原始溢出乱数） |
| `breakdown.typeEffectiveness` | number | |
| `breakdown.stab` | boolean | |
| `breakdown.factors` | DamageFactor[] | `name` `effect` `value?` `category` |

错误信封均为 HTTP `200`：非 JSON/参数校验失败 `code: 40000`；请求体超 `2 MiB` `code: 41300`；未找到实体或引擎业务异常 `code: 42200`；触发每 IP 限流（默认 10 req/s，`BATTLE_DAMAGE_RATE_LIMIT` 可配）`code: 42900`；系统异常 `code: 50000`；单次计算超时（5s）/取消 `code: 50300`。

### 5.1.1 `POST /battle/damage/quick`

`Content-Type: application/json`。收口后的 Champions 攻/守主流速算接口（原泛用 `POST /battle/damage/batch` 已下线）。前端仅需传当前宝可梦 `pokemonId`（及可选 `formId`）与赛季赛制，后端自动批量查库拉取我方及赛季 TOP `limit` 主流对手配置，复用单个有界 `goja` VM 槽位完成全量算伤与 KO 判定。

**请求体 QuickDamageRequest**

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `mode` | string | 是 | `"atk"`（进攻速算）或 `"def"`（防守速算） |
| `seasonId` | number | 是 | Champions 赛季正整数 ID |
| `format` | string | 是 | `"double"` 或 `"single"` |
| `pokemonId` | string \| number | 是 | 当前宝可梦正整数 ID |
| `formId` | string \| number | | 可选正整数形态 ID（省略取默认形态；显式传入严格校验存在与归属，不存在返回 `code: 42200`） |
| `limit` | number | | 可选主流对手数，`1..16`（默认 `10`） |
| `self` | QuickDamageSelfOverrides | | 可选我方手调配装覆盖（纯 ID/数值：`natureId`、`abilityId`、`itemId`、`sps` 单项 `0..32` 且总和 `≤66`、`moveIds`；省略字段按使用率自动组装，显式传 `abilityId: ""` / `itemId: ""` / `moveIds: []` 表示清空对应项） |

**成功 `200` 的 `data`：QuickDamageResult**

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `mode` / `format` | string | 与入参一致 |
| `rows` | QuickDamageRow[] | 逐个主流对手结果（含 `pokemonId`、`formId`、`nameZh`、`rank`、`imageUrl`、`opponentSet`、`best`、`moves`、`error?`） |
| `summary` | string | 顶部汇总文案 |
| `counts` | QuickDamageSummaryCounts | `ohko` / `probable` / `two`（进攻）或 `fatal` / `risk` / `safe`（防守） |

错误信封均为 HTTP `200`：参数校验失败 `code: 40000`；请求体超 `2 MiB` `code: 41300`；无可用对手/未配置招式/引擎业务错误 `code: 42200`；触发每 IP 限流（默认 2 req/s，`BATTLE_QUICK_RATE_LIMIT` 可配）`code: 42900`；系统异常 `code: 50000`；速算超时（12s）/取消 `code: 50300`。

### 5.2 `POST /resolve-names`

按输入顺序返回；解析失败的槽位为 `null`。未传的数组在响应里仍是空数组（四个键都存在）。

**请求**

| 字段 | 元素 | 说明 |
| --- | --- | --- |
| `pokemon` | `{ query?, pokemonId?, formId? }` | ID 或中/英文名 |
| `items` | `{ query?, id? }` | |
| `abilities` | `{ query?, id? }` | |
| `moves` | `{ query?, id? }` | |

**响应 `data`**

| 字段 | 元素 | 主要字段 |
| --- | --- | --- |
| `pokemon` | ResolvedPokemon \| null | `query?` `pokemonId` `formId` `formType?` `formName?` `nameZh` `nameEn?` `formNameEn?` `primaryType?` `secondaryType?` `imageUrl?` `shinyImageUrl?` `baseStats?` |
| `items` | ResolvedItem \| null | `query?` `id` `nameZh` `nameEn?` `imageUrl?` |
| `abilities` | ResolvedAbility \| null | `query?` `id` `nameZh` `nameEn?` |
| `moves` | ResolvedMove \| null | `query?` `id` `nameZh` `nameEn?` `type?` `category?` `power?` |

非 JSON：`400` `请求体必须是 JSON 对象`。

### 5.4 `GET` / `HEAD /image-proxy`

**Query**：`url`（必填，原始图片 URL，需 URL 编码）。

约束：长度 ≤ 2048；仅 `http`/`https`；禁止 userinfo；端口仅允许与协议匹配的默认端口（`http` 仅空/`:80`，`https` 仅空/`:443`）；主机必须属于 `s1.52poke.com`、`s2.52poke.com`、`media.52poke.com`、`wiki.52poke.com`，且默认上游 `http.Transport` 通过自定义 `DialContext` 在建连前解析并拦截回环、私网、链路本地、多播、未指定及 CGNAT 地址（防 DNS Rebinding SSRF）。代理会将合法 URL 规范化为统一 `https` + 小写无端口主机，并剥离 query 与 fragment（消除 `http`/`https`、大小写与随机 `?v=...` 造成的重复缓存与缓存穿透 DoS）；按客户端真实 IP 做有界 O(1) LRU 分层令牌桶限流（冷图回源未命中走严格桶，默认 30 req/s、突发 60，`IMAGE_PROXY_RATE_LIMIT` 可配；磁盘/负缓存命中走 4× 宽松桶，默认 120 req/s、突发 240，避免冷 CDN 节点回源已落盘图片时误触 429；反向代理信任边界由 `TRUSTED_PROXIES` 控制，默认不信任伪造 `X-Forwarded-For`，超限返回 `429`）。上游回源受全局并发信号量限制（默认 `16`，`IMAGE_PROXY_MAX_CONCURRENCY` 可配），同 URL 单飞协程脱离单个调用方 `ctx`（仅全员取消排队时提前放弃，避免首请求取消连坐等待者）；前置拦截超大 `Content-Length`（> 10 MiB）与前 512 字节二进制魔数校验（仅允许安全位图 `image/png`、`image/jpeg`、`image/gif`、`image/webp`、`image/avif`，拒绝 `image/svg+xml` 与伪造 `Content-Type`），开启磁盘缓存时直接流式写入同卷临时文件并原子落盘，所有响应统一流式输出。磁盘缓存默认上限 `256 MiB`（`IMAGE_CACHE_MAX_MB` 可配），命中时按 1 小时节流异步刷新 `mtime` 实现伪 LRU，超限时淘汰最久未用文件至 80% 水位并清理超时孤立 `.tmp-*`；对确定性上游 `404`/`410` 提供有界内存负缓存（上限 2048 条、TTL 5 分钟，严禁落盘）；命中磁盘缓存时 `If-None-Match`（支持弱 ETag `W/"..."` 与逗号多值，返 `304`）与 `HEAD` 直接短路不读文件主体。

成功：响应体为图片字节（HEAD 无 body）。响应头：

| 头 | 值 |
| --- | --- |
| `Content-Type` | 魔数校验后的位图类型 |
| `Cache-Control` | `public, max-age=2592000, immutable` |
| `ETag` | 内容哈希；`If-None-Match` 命中时 `304` |
| `Content-Security-Policy` | `default-src 'none'; sandbox` |
| `X-Content-Type-Options` | `nosniff` |
| `Cross-Origin-Resource-Policy` | `cross-origin` |

错误响应与缓存头：
- 上游 `404`/`410`（含服务端负缓存命中）：返回 `404` + `Cache-Control: public, max-age=60, s-maxage=300`（边缘短缓存 5 分钟、浏览器 1 分钟，不加 `immutable`）；
- 校验失败 `400`（`missing url parameter` / `url is too long` / `invalid url` / `unsupported url scheme` / `userinfo is not allowed in url` / `non-standard port is not allowed` / `host "..." is not allowed`）、限流 `429`、上游非图/5xx `502`、排队/请求超时 `504`：一律显式返回 `Cache-Control: no-store`（禁止边缘与浏览器缓存瞬态异常）。

---

## 六、客户端入口

- Web：`frontend/web/src/utils/api.ts` 的 `unifiedApi`。默认同源 `/api`，独立域名用 `VITE_API_BASE_URL` 或运行时 `runtime-config.js`。
- 小程序：`frontend/miniprogram/src/utils/api.js`，基址由 Taro `API_BASE_URL` 编译期注入。

本地启动：`make dev-api`（默认 `0.0.0.0:3030`，读取 `backend/.env` 的 `DATABASE_URL`）。
