# 系统架构与总览

> **权威定位**：本文档描述 Pokemon LocalDex 的整体定位、目录组织、分层架构、数据流向、环境变量与独立服务器部署拓扑。
> 工程规范与强约束见 [`../rules/dev-guidelines.md`](../rules/dev-guidelines.md) 与 [`../../AGENTS.md`](../../AGENTS.md)。

---

## 一、项目定位与技术选型

Pokemon LocalDex 是一个面向宝可梦玩家与对战研究者的资料库及对战辅助工具，核心设计目标：

1. **数据源权威可控**：基础资料全部来源于 [52Poké Wiki](https://wiki.52poke.com/)，Champions 排位使用率数据来源于 [pokechamdb.com](https://pokechamdb.com/)。
2. **前后端完全解耦**：`backend/` 为独立 Go 1.25+ 模块（纯 API + 后台同步 Worker，零 Node.js 运行时依赖）；`frontend/` 为独立 Node.js 22+ npm workspace（Web SPA + 微信小程序 + 共享类型包）。
3. **前后端独立部署**：后端在独立 VPS 上通过 Docker Compose 按双网络隔离运行（数据网 `localdex-net`：`db` PostgreSQL 16 + `api` Go Gin + `worker` 定时任务；边缘网 `localdex-edge-net`：`api` + `caddy` + `tunnel`，`api` 不暴露任何宿主机端口）或裸机单二进制 + systemd 部署；Web 前端静态站双线部署至 **Cloudflare Pages**（海外主站）与 **EdgeOne Makers**（国内优化镜像）。
4. **多端共享统一后端**：Web SPA 与微信小程序均通过同一套 RESTful Go API 获取数据并执行伤害计算。

### 运行模式对比

| 模式 | 前端 | 后端 API | 数据库 | 适用场景 |
| --- | --- | --- | --- | --- |
| **生产模式（双线 CDN + VPS）** | Cloudflare Pages（`pokechampdex.win`）+ EdgeOne Makers（`cn.pokechampdex.win`） | VPS Go 独立容器（`localdex-api :3030`，仅 Docker 内网暴露） | VPS 独立 PostgreSQL 16 容器（`pg_data` 持久化） | 线上生产部署 |
| **本地开发（远程测试 PG）** | Vite dev server（`:5173`，代理 `/api`） | `make dev-api`（`:3030`） | VPS 测试库 PostgreSQL 16（SSH 隧道 `127.0.0.1:5433`） | 贴近生产的日常开发与联调 |
| **小程序模式** | Taro 4.2.0 微信小程序 | Go API（生产/本地） | PostgreSQL 16 | 移动端微信入口 |

---

## 二、仓库目录结构

```text
pokemon-localdex/
├── backend/                             Go 后端独立模块（go.mod / go.sum, Go 1.25+）
│   ├── Dockerfile                       纯 Go API 镜像构建
│   ├── Dockerfile.worker                纯 Go Worker 镜像构建
│   ├── schema/                          数据库 DDL 唯一真实来源（34 张表）
│   │   ├── schema.postgres.sql          PostgreSQL 16 Schema
│   │   └── migrations/                  PostgreSQL 增量迁移脚本
│   ├── cmd/
│   │   ├── api/main.go                  纯 Go HTTP API 入口（Cobra）
│   │   └── worker/main.go               纯 Go 后台定时/手动同步 Worker 入口（Cobra）
│   └── internal/
│       ├── api/                         Gin 路由、CORS 白名单、Gzip、IP 限流与薄 Handler
│       ├── imageproxy/                  独立 52Poké 图片代理缓存引擎（零 Gin/DB 依赖，单飞/流式落盘/伪 LRU/负缓存）
│       ├── worker/                      定时任务插件注册中心、jobs.json 声明式配置与 12 个内置任务（job_*.go）
│       ├── scheduler/                   通用多任务 Cron 引擎与 RunJobSync 同步编排（零业务耦合）
│       ├── datasync/                    数据同步应用层（8 类单实体原子同步 + Champions/使用率同步，零 Goja/API 依赖）
│       ├── service/                     在线读/算业务逻辑、跨表内存组装与伤害计算编排（零 datasync/source 依赖）
│       ├── store/                       GORM 单表查询与 DML-only 原子写库层（PostgreSQL 16）
│       ├── battle/                      纯 Go 伤害计算引擎（goja + //go:embed smogon_bundle.js）
│       └── source/                      零 DB 外部数据源抓取与纯解析层（snapshot / wiki52poke / pokechamdb + form_name_rules.json）
│
├── frontend/                            前端独立 npm workspace（Node.js 22+）
│   ├── web/                             React 18.3.1 + Vite Web SPA（输出 frontend/dist/，部署至 Cloudflare Pages）
│   │   ├── public/                      静态资源、`robots.txt`、`sitemap.xml`、Cloudflare Pages `_headers` 与 `runtime-config.js`
│   │   ├── scripts/                     构建后脚本（`prerender-seo.mjs` 静态入口页预渲染）
│   │   └── src/
│   │       ├── App.jsx                  History 路由入口（React.lazy 按页分拆 + 动态 SEO meta）
│   │       ├── main.jsx                 挂载点 + 启动异步 localStorage 迁移
│   │       ├── seo/                     SEO 路由单源配置（`routes.js`）与 HTML/Sitemap 预渲染纯函数
│   │       ├── pages/                   页面组件
│   │       ├── components/              公共 UI 与业务组件（pokedex/damage/teams/box 等）
│   │       ├── hooks/                   useApi / useInfiniteApi / useBoxStore 等
│   │       ├── utils/                   api / router / runtimeConfig / helpers / statCalcModel / teamStorage / migrateStorage / showdownFormat / teamAnalysis / usagePreset / imageProxy
│   │       └── styles/                  模块化 CSS（经 index.css 统一导入 Vite 打包）
│   ├── miniprogram/                     Taro 4.2.0 + React 18.3.1 微信小程序
│   │   ├── config/                      Taro Webpack 5 配置（defineConstants 注入 API_BASE_URL）
│   │   └── src/                         10 个页面（4 TabBar + 6 子页）、SafeImage/TypeChip/StatBar 等
│   └── shared-types/                    共享 TypeScript 类型与常量（@pokemon-localdex/store-types）
│
├── deploy/                              VPS 后端生产部署脚本与配置（deploy.sh / db / api / worker / caddy / tunnel / *-ops.sh）
├── scripts/                             辅助工具脚本（ensure-db-tunnel.sh / build-smogon-bundle.mjs）
├── docs/                                结构化项目文档（见 docs/README.md）
├── Makefile                             根目录开发/构建/测试/迁移/Docker 快捷入口
├── docker-compose.yml                   本地后端编排（db + api + worker）
└── .github/workflows/                   按 Tag 前缀拆分 CI/CD（api/worker/backend/frontend/release + rollback + db-ops/worker-trigger/caddy-ops/tunnel-ops）
```

---

## 三、架构分层详解

### 3.1 数据源与后台同步层（`backend/cmd/worker` + `backend/internal/worker` + `backend/internal/scheduler` + `backend/internal/datasync` + `backend/internal/source`）

数据采集与同步完全收敛至独立后台 Worker 进程（依赖方向 `cmd/worker → internal/worker → internal/scheduler + internal/datasync → internal/store + internal/source/*`，支持 Cron 自动触发与 `POST /trigger/{job}` 手动触发；历史一次性 `cmd/crawler` CLI 已废弃归档至 [`../archive/crawler-legacy.md`](../archive/crawler-legacy.md)），按职责解耦：
- **零 DB 外部数据源层（`backend/internal/source/`）**：
  - `snapshot`：通用磁盘快照缓存（含 `MinRefreshAge` 跨实例新鲜度复用与临时文件原子落盘）、限速、gzip/brotli 解压与 HTTP 客户端。
  - `wiki52poke`：52Poké Wiki 纯 HTML 解析器（目录/宝可梦/进化链/招式表/形态道具/Champions 赛制）、文本/URL 工具与 `//go:embed form_name_rules.json` 形态规则表。
  - `pokechamdb`：pokechamdb.com Champions 使用率快照抓取与解析客户端。
  - 严禁导入 `database/sql`、`gorm`、`internal/store`、`internal/service`、`internal/datasync` 或 `internal/battle`（由单元测试静态守护）。
- **单实体原子同步服务（`backend/internal/datasync/`）**：按实体拆分 8 个单一职责同步服务（特性、道具、招式、场地效果、宝可梦基础/形态、形态道具关联、进化链、招式学习表）与 Champions 赛季/赛制/使用率同步，统一调用 `internal/store` 单表 GORM DML-only 增量 upsert（严禁 DDL 或清表）。
- **多任务调度与按序编排（`backend/internal/scheduler` + `backend/internal/worker`）**：内置 12 个任务（8 个无 Cron 手动原子任务、`dex-sync-pipeline` 依赖拓扑编排任务、`champions-season-sync`、`champions-regulation-sync` 与 `usage-sync`），通过 `scheduler.RunJobSync` 复用单飞锁按依赖顺序编排子任务。Worker 进程物理零导入 `internal/service` / `internal/battle` / Goja，由 `TestBinaryDependencyBoundaries` 静态守护 1C1G 内存预算。

详见 [`worker.md`](./worker.md)。

### 3.2 存储层（`backend/internal/store`）与服务层（`backend/internal/service`）

后端采用严格单向分层 `cmd/api → internal/api → internal/service → internal/store & internal/battle`：
- **纯单表存储层（`backend/internal/store`）**：基于 **GORM**，按模型边界拆分（`store.go`、`pokemon.go`、`evolution.go`、`learnset.go`、`move.go`、`ability.go`、`item.go`、`field_effect.go`、`champions.go`、`champions_usage.go`、`battle_effect.go`），仅提供单表表模型、分批 `IN (...)` 查询与 `positionByID` 定位优化，不含跨模型调用、DTO 格式化或 `internal/battle` 依赖。
  - **纯 PostgreSQL 驱动**：统一通过 `DATABASE_URL`（`postgres://` / `postgresql://`）连接 PostgreSQL 16。
- **业务服务层（`backend/internal/service`）**：编排单表 Store 查询，在 Go 内存中完成跨表关联组装、过滤、排序、DTO 映射、全局搜索（`search.go`）、Showdown 名称解析（`resolve.go`），并实现 `battle.NameLookup` 接口与 `CalculateDamage` 编排（`battle.go`）。

详见 [`database.md`](./database.md)。

### 3.3 伤害计算层（`backend/internal/battle`）

- **唯一入口**：`battle.CalculateDamage(ctx, input, lookup)`。
- **零外部运行时依赖**：使用纯 Go JS 引擎 `goja`（配合 `sync.Pool` 复用 VM）加载 `//go:embed smogon_bundle.js` 执行 `@fakedplains/smogon-calc`，支持 Gen 0（Champions SP 模式）及 Gen 1–9。
- **完全解耦**：不依赖 SQL、HTTP 或文件系统，通过注入 `NameLookup` 接口完成 ID 优先的中→英名称解析与对战修正查询。
- 升级 `@fakedplains/smogon-calc` 时通过 `make build-smogon-bundle`（执行 `scripts/build-smogon-bundle.mjs`）重新生成 `smogon_bundle.js`。

### 3.4 HTTP API 层（`backend/internal/api` + `backend/cmd/api`）

- 基于 **Gin**，纯 API 服务，不托管前端静态文件；未知路径统一返回 JSON `404`。
- 所有路由同时挂载在根路径 `/` 与 `/api` 前缀下，兼容 Vite dev proxy 与 Cloudflare Pages / 独立 API 域名直连。
- 内置 `gin-contrib/cors`（支持 `ALLOWED_ORIGINS` 白名单）、`gin-contrib/gzip`、有界 O(1) LRU IP 限流器、高频 GET `Cache-Control: public, max-age=300`，并通过薄 Handler 委托独立无 DB 基础设施包 `backend/internal/imageproxy` 提供 52Poké 防盗链图片代理（`GET` / `HEAD /api/image-proxy`）。

详见 [`api.md`](./api.md)。

### 3.5 Web 展示层（`frontend/web`）

- **技术栈**：React 18.3.1 + Vite + TypeScript/JSX，采用轻量 **History 路由**（`/pokedex`、`/moves`、`/abilities`、`/items`、`/field-effects`、`/teams`、`/damage`，经 `utils/router.ts` 兼容历史 `#/...` 链接自动重定向并动态更新 TDK/Canonical，构建期通过 `scripts/prerender-seo.mjs` 产出核心页静态入口 HTML），全部页面采用 `React.lazy` 分包加载。
- **9 个页面模块**：
  - 资料库下拉：`PokedexPage`（列表/表格/详情抽屉/使用率排行）、`MovesPage`、`AbilitiesPage`、`ItemsPage`、`FieldEffectsPage`。
  - 对战与工具：`TeamsPage`（盒子/6 槽队伍/综合分析面板/Showdown 导入导出/分享长图）、`DamagePage`（伤害计算器 + 内嵌 `KoAnalysisPage` Tab）、`TypeChartPage`。
- **核心前端机制**：
  - 统一请求封装：`frontend/web/src/utils/api.ts`（`unifiedApi`）+ `useApi` / `useInfiniteApi`。
  - 形态/世代展示单一转换入口：`resolvePokemonDisplayVariant()`（`utils/helpers.ts`）。
  - 能力值与 EV/SP 计算单一来源：`utils/statCalcModel.ts`。
  - 队伍与盒子保存在浏览器 `localStorage`（ID 优先 schema，启动时异步执行 v4 迁移并派发 `localdex-migration-done`）。

### 3.6 微信小程序展示层（`frontend/miniprogram`）

- **技术栈**：Taro 4.2.0 + React 18.3.1 + Webpack 5（AppID：`wx6f183945e108152a`）。
- **页面结构**：4 个 TabBar 页（`pokedex`、`database`、`teams`、`profile`）+ 6 个子页面（`pokemon-detail`、`move-detail`、`ability-detail`、`item-detail`、`damage`、`type-chart`）。
- **数据与图片**：通过 `utils/api.js`（`Taro.request`）复用 Go 后端 API（基址由 `API_BASE_URL` 编译时注入）；外部图片统一通过 `SafeImage` 走 `wsrv.nl` 代理以符合微信合法域名要求。UI 设计规范见 [`.claude/mvp/design-guide.md`](../../.claude/mvp/design-guide.md)。

### 3.7 共享类型包（`frontend/shared-types`）

包名 `@pokemon-localdex/store-types`，供 Web 端与小程序端共享接口返回类型、常量（世代、版本、属性、性格、对战效果枚举等）和纯工具函数，不含 I/O。

---

## 四、数据流与部署拓扑

### 4.1 采集与查询数据流

```text
[52Poké Wiki] / [pokechamdb.com]
       │  net/http Snapshot Client (缓存优先 → data/raw/)
       ▼
Go Worker (localdex-worker :3031, internal/source → internal/service/sync_* → GORM DML-only Upsert)
       │  Cron 自动调度 / POST /trigger/{job} 手动触发 / RunJobSync 编排
       ▼
PostgreSQL 16 (唯一主库，配合 db-backup / db-restore 备份回滚)
       │  GORM 单表分批查询
       ▼
Go API Server (Gin, :3030, 内嵌 goja 伤害引擎 + 图片代理)
       ├──► Web SPA (Cloudflare Pages 静态托管 / 本地 Vite dev proxy)
       └──► 微信小程序 (Taro.request + wsrv.nl 图片代理)
```

### 4.2 生产部署拓扑（双线边缘接入 + VPS 双网络隔离）

```text
[海外线] Cloudflare Pages (pokechampdex.win / pokemon-localdex.pages.dev, 注入 https://api.pokechampdex.win)
  └── HTTPS /api/* ──► Cloudflare Edge (Cache Rule 边缘缓存 /api/image-proxy 30 天)
                         └── Cloudflare Named Tunnel (pokemon-localdex-tunnel, 仅连 localdex-edge-net, 零宿主机端口, oom_score_adj=-500)
                               └── http://pokemon-localdex-api:3030

[国内线] EdgeOne Makers (cn.pokechampdex.win, 注入 https://api-cn.pokechampdex.win)
  └── HTTPS /api/* ──► EdgeOne Edge (边缘缓存 + 规则引擎注入回源密钥头)
                         └── HTTPS :443 ──► Caddy 容器 (pokemon-localdex-caddy, 仅连 localdex-edge-net, 验密并剥离密钥头, 透传真实客户端 IP)
                                              └── http://pokemon-localdex-api:3030

[VPS 双网络隔离]
  ├── 边缘接入网 localdex-edge-net:  pokemon-localdex-tunnel + pokemon-localdex-caddy + pokemon-localdex-api
  │                                  （网关层与数据库/Worker 完全隔离，api 不绑定任何宿主机端口）
  └── 数据内网   localdex-net:       pokemon-localdex-api (mem 300m / GOMEMLIMIT 210MiB, /app/data -> api_cache 256MiB)
                                     + pokemon-localdex-worker (:3031 loopback, mem 200m / GOMEMLIMIT 140MiB)
                                     + db 容器 (postgres:16-alpine, :5432 loopback, mem 256m, pg_data 卷)
```

### 4.3 环境变量一览

| 作用域 | 变量 | 说明 |
| --- | --- | --- |
| **Go API (`backend/cmd/api`)** | `DATABASE_URL` | PostgreSQL 连接串（必填） |
| | `HOST` / `PORT` | 监听地址与端口，默认 `0.0.0.0:3030` |
| | `ALLOWED_ORIGINS` | 逗号分隔 CORS 白名单，默认 `*`（生产建议设为 `https://pokechampdex.win,https://cn.pokechampdex.win,https://pokemon-localdex.pages.dev`） |
| | `TRUSTED_PROXIES` | 逗号分隔可信反向代理 IP/CIDR（代码默认留空即不信任任何代理头，生产 Compose 默认填 Docker 内网段以仅信任 `localdex-edge-net` 中的 Tunnel 与 Caddy） |
| | `IMAGE_CACHE_DIR` / `IMAGE_CACHE_MAX_MB` | 图片代理磁盘缓存目录（默认 `data/cache/images`）与容量上限（默认 `256` MiB，命中节流刷新 `mtime`，超限按伪 LRU 淘汰至 80% 水位） |
| | `IMAGE_PROXY_MAX_CONCURRENCY` / `IMAGE_PROXY_RATE_LIMIT` | 图片代理全局上游并发信号量（默认 `6`）与按 IP 限流阈值（默认 `30` req/s） |
| | `BATTLE_VM_POOL_SIZE` | 有界 `goja` 伤害引擎热 VM 池容量，默认 `1`（范围 `1..8`，1C1G 建议保持 `1`） |
| | `DB_MAX_OPEN_CONNS` / `DB_MAX_IDLE_CONNS` | PostgreSQL 连接池大小，默认 `10` / `5`（Worker 模板覆盖为 `4` / `2`） |
| **Go Worker (`backend/cmd/worker`)** | `DATABASE_URL` | 目标 PostgreSQL 数据库连接串（必填） |
| | `WORKER_RAW_DIR` / `RAW_DIR` | 原始快照缓存目录，默认 `data/raw`（其下按数据源分子目录） |
| | `WORKER_HTTP_ADDR` / `WORKER_TRIGGER_TOKEN` | 运维探针监听地址（默认 `:3031`）与 `POST /trigger` Bearer 鉴权令牌 |
| | `WORKER_JOBS_CONFIG` / `WORKER_JOBS_JSON` | 声明式 `jobs.json` 文件路径与内联 JSON 覆盖配置 |
| **Web 构建 (`frontend/web`)** | `VITE_API_BASE_URL` | 独立 API 域名直连基址（本地走 Vite dev proxy 时留空；Cloudflare Pages 部署期通过 `runtime-config.js` 注入） |
| **小程序 (`frontend/miniprogram`)** | `API_BASE_URL` | 编译时注入的后端 API 基址 |
| **CI/CD (`.github/workflows/{api,worker,frontend,rollback,db-ops,worker-trigger,caddy-ops,tunnel-ops}.yml` + `.github/scripts/{sync-vps-deploy.sh,run-vps-db-ops.sh,inject-web-runtime-config.mjs}`)** | `SERVER_HOST` / `SERVER_USER` / `SERVER_PORT` / `SERVER_APP_DIR` / `SERVER_SSH_KEY` / `GHCR_PULL_TOKEN` / `PUBLIC_API_BASE_URL` / `CF_PAGES_PROJECT` / `CLOUDFLARE_API_TOKEN` / `CLOUDFLARE_ACCOUNT_ID` / `EDGEONE_API_BASE_URL` / `EDGEONE_PROJECT_NAME` / `EDGEONE_API_TOKEN` | 多 Tag 直接分流触发：`api-v*` 仅构 API、`worker-v*` 仅构 Worker、`backend-v*` 同时触发 `api.yml`+`worker.yml`、`frontend-v*` 单次构建后分别注入后端基址并部署至 Cloudflare Pages 与 EdgeOne Makers、`release-v*` 同时触发全量发布；VPS 操作前通过 `.github/scripts/sync-vps-deploy.sh` 按内容哈希（SHA-256）与执行权限对比，仅增量同步实际变动的顶层脚本与对应服务非敏感配置（无变动自动跳过上传、绝不覆盖 `.env*`）；`db-ops.yml`、`worker-trigger.yml`、`caddy-ops.yml`、`tunnel-ops.yml` 分别负责数据库、Worker、Caddy 与 Cloudflare Tunnel 的全生命周期运维；正式部署、测试失败放行、服务回滚与运维操作均挂 `prd-publish` 审批环境 |

> **详细网络与运维手册**：完整的双线接入拓扑、双网络隔离清单、安全/缓存边界、CI/CD 变量与零停机无缝切流步骤见 [`deployment.md`](./deployment.md)。

> 生产部署按组件完全拆分：VPS 后端与边缘网关维护在 `deploy/` 下，各自拥有独立的 `docker-compose.yml` 与 `.env`：`deploy/db/`（统一单实例 PostgreSQL 16 模板，通过不同 `-p`/`--name` 与 `--env-file` 独立启动 `prd`/`test` 等多环境实例）、`deploy/api/`（GHCR API 镜像，同时挂载 `localdex-net` 与 `localdex-edge-net`，不暴露宿主机端口）、`deploy/worker/`（GHCR 后台定时任务 worker 镜像 + `jobs.json`）、`deploy/caddy/`（EdgeOne HTTPS 回源反代与回源密钥头鉴权，仅挂载 `localdex-edge-net`）、`deploy/tunnel/`（Cloudflare Named Tunnel，仅挂载 `localdex-edge-net`，零宿主机端口）；统一入口脚本为 `deploy/deploy.sh`（支持 `db | api | worker | caddy | tunnel | all`、`--name`、`--env-file`、`--tag`）。Web 前端静态站双线部署至 Cloudflare Pages 与 EdgeOne Makers（历史 VPS Web 容器与 GitHub Pages 部署配置已归档至 `archive/frontend-vps-ghpages-deploy` 分支）。
