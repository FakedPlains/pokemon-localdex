# Pokemon LocalDex

一个宝可梦资料库，主数据来源于 [52Poké Wiki](https://wiki.52poke.com/)，对战使用率数据来源于 [pokechamdb.com](https://pokechamdb.com/)。仓库采用**前后端独立目录结构**（`backend/` 为独立 Go 模块，`frontend/` 为独立 npm workspace），后端 API 服务与数据爬虫全部使用 **Go** 编写，默认连接独立 **PostgreSQL 16** 数据库（本地开发与单元测试支持纯 Go SQLite 回退），采用前后端独立服务器部署方案（Docker / Docker Compose / 二进制 + systemd），提供 Web 端（React 18 + Vite）和微信小程序端（Taro 4.2.0 + React 18）两种客户端。

> 本项目使用 Git LFS 管理 SQLite 数据库文件（`data/sqlite/localdex.sqlite`），克隆后需执行 `git lfs pull` 获取完整数据。

## 功能概览

- **Go 独立后端 (`backend/`)**：纯 Go (`CGO_ENABLED=0`) 独立 API 服务，基于 **Gin**（HTTP 路由 / CORS 白名单 / Gzip / 图片代理）、**GORM**（默认连接独立 **PostgreSQL 16** 服务，同时保留纯 Go SQLite 驱动供单元测试与本地回退）和 **Cobra**（CLI 参数管理）。
- **独立前端容器 (`frontend/Dockerfile`)**：Node 22 构建 Web SPA 后由 `nginx:1.27-alpine` 独立托管静态资源，与 Go API 服务完全解耦部署，支持同域 `/api/*` 反代或 `VITE_API_BASE_URL` 独立 API 域名直连。
- **独立数据库服务 & 迁移工具 (`docker-compose.yml` + `backend/cmd/migrate`)**：通过独立 `postgres:16-alpine` 容器部署数据库，内置 `localdex-migrate` 工具将存量 SQLite 数据高速批量导入 PostgreSQL 并校验全表行数。
- **纯 Go 伤害计算引擎 (`backend/internal/battle`)**：内置 `goja` JS 运行时执行预打包的 `@fakedplains/smogon-calc`（`//go:embed smogon_bundle.js`），零 Node.js 运行时依赖，支持 Gen 0–9 完整伤害计算与中文描述生成。
- **Go 数据爬虫 (`backend/cmd/crawler` + `backend/internal/crawler`)**：基于 **Cobra** + **Colly** + `goquery` 的四层结构（基础工具 / 解析层 / 写库层 / CLI 调度），支持缓存优先、`variant=zh-hans` + OpenCC 繁简转换、形态规则共享（`backend/internal/crawler/form_name_rules.json`）及 pokechamdb 使用率采集与回填。
- **前端多端应用 (`frontend/`)**：包含 Web 端（`frontend/web`）、微信小程序端（`frontend/miniprogram`）及共享类型包（`frontend/shared-types`），提供图鉴、招式、特性、道具、场地效果、属性相克、队伍构建、伤害计算器与击杀分析。

## 快速开始

### 环境要求

- **Go >= 1.25**（`backend/` 后端 API、伤害计算引擎与爬虫）
- **Node.js >= 22**（`frontend/` Web SPA / 小程序构建及辅助脚本）
- **Docker & Docker Compose**（推荐用于生产服务器部署）

### 安装依赖

```bash
# 后端 Go 依赖
cd backend && go mod download

# 前端 npm 依赖
cd frontend && npm install
```

### 本地开发

可使用根目录 `Makefile` 快捷命令，或在 `backend/` / `frontend/` 内分别启动：

```bash
# 启动 Go API 服务（默认监听 0.0.0.0:3030，自动定位 data/sqlite/localdex.sqlite）
make dev-api
# 或：cd backend && go run ./cmd/api

# 启动 Web 前端开发服务器（默认 localhost:5173，Vite 自动代理 /api -> 127.0.0.1:3030）
make dev-web
# 或：cd frontend && npm run dev:web
```

### 运行测试与构建

```bash
# 运行全部前后端测试
make test

# 仅后端 Go 测试（battle / store / api / crawler）
make test-go
# 或：cd backend && go test -v ./...

# 编译 Go 独立二进制
make build-api       # -> backend/bin/localdex-api
make build-crawler   # -> backend/bin/localdex-crawler

# 构建 Web SPA -> frontend/dist/ 并执行前端检查
make build-web
make test-web
```

### 运行 Go 爬虫

```bash
cd backend

# 查看所有子命令和参数
go run ./cmd/crawler --help

# 小范围演练（--dry-run 不写库）
go run ./cmd/crawler --dry-run pokemon --pokemon 皮卡丘
go run ./cmd/crawler --dry-run form-changes

# 常用采集命令
go run ./cmd/crawler pokemon
go run ./cmd/crawler catalog
go run ./cmd/crawler champions
go run ./cmd/crawler field-effects
go run ./cmd/crawler usage --season M-2 --format single
go run ./cmd/crawler usage-relink
```

### 小程序开发

```bash
cd frontend
npm run dev:weapp     # 开发模式（默认指向 http://localhost:3030）
API_BASE_URL=https://your-domain.com npm run build:weapp  # 生产构建
```

## 独立服务器部署

项目已完全移除 Cloudflare 依赖，支持以下两种独立服务器部署方式：

### 方式一：VPS 分组件独立配置 + GHCR 镜像拉取部署（推荐）

生产配置按组件完全拆分在 `deploy/` 下，每个组件拥有独立的 `docker-compose.yml` 与 `.env`，既可同机按需单独启停/回滚，也可直接拷贝单个子目录跨服务器部署：

```text
deploy/
├── db/       docker-compose.yml + .env.example   (统一单实例 PG 16 模板，按环境传不同名称与配置文件多次启动)
├── api/      docker-compose.yml + .env.example   (Go API，拉取 GHCR)
├── crawler/  docker-compose.yml + .env.example   (定时使用率爬虫，拉取 GHCR)
├── web/      docker-compose.yml + .env.example + Caddyfile + nginx.conf (Web SPA + 可选 Caddy HTTPS)
└── deploy.sh 统一/单组件部署入口
```

#### 第一步：按需独立部署 PostgreSQL 16 实例（统一模板，多环境隔离）
1. `deploy/db/docker-compose.yml` 只定义单个原子化的 PostgreSQL 16 实例，通过不同的项目名（`-p` / `--name`）与环境配置文件（`--env-file`）分别拉起线上库与测试库（各自拥有独立的容器、数据卷 `<project>_pg_data` 和桥接网络，互不影响）：
   ```bash
   cp deploy/db/.env.example deploy/db/.env.prd   # 填写 prd 密码（端口 5432、网络 localdex-net、别名 pg-prd）
   cp deploy/db/.env.example deploy/db/.env.test  # 可选：填写 test 密码（端口 5433、网络 localdex-test-net、别名 pg-test）

   ./deploy/deploy.sh db --name localdex-db-prd  --env-file deploy/db/.env.prd
   ./deploy/deploy.sh db --name localdex-db-test --env-file deploy/db/.env.test

   # 或完全独立运行原生 docker compose：
   # cd deploy/db && docker compose -p localdex-db-prd  --env-file .env.prd  up -d
   # cd deploy/db && docker compose -p localdex-db-test --env-file .env.test up -d
   ```
   - `localdex-db-prd`：运行在 `localdex-net` 内网（DNS 别名 `pg-prd:5432`），仅绑定宿主机 `127.0.0.1:5432`；
   - `localdex-db-test`：运行在隔离网络 `localdex-test-net`（DNS 别名 `pg-test:5432`），绑定宿主机 `127.0.0.1:5433`，供本地开发通过 SSH 隧道连接测试（`ssh -N -L 5433:127.0.0.1:5433 user@vps`）。
2. 在本地开发机通过 SSH 隧道手动执行一次性存量数据迁移（`localdex-migrate` 不打入线上 Docker 镜像）：
   ```bash
   ssh -N -L 15432:127.0.0.1:5432 -L 15433:127.0.0.1:5433 user@your-vps

   DATABASE_URL="postgres://localdex_test:<test密码>@127.0.0.1:15433/localdex_test?sslmode=disable" make migrate-pg
   DATABASE_URL="postgres://localdex:<prd密码>@127.0.0.1:15432/localdex?sslmode=disable" make migrate-pg
   ```

#### 第二步：构建并推送镜像到 GHCR（GitHub Container Registry）
- **自动流水线（推荐）**：按改动路径自动分流触发（仅改 `backend/**` 触发 `.github/workflows/backend.yml`，仅改 `frontend/**` 触发 `.github/workflows/frontend.yml`，打 `v*` 标签或手动发布触发 `.github/workflows/release.yml` 全量构建），推送 `main` 或 `v*` 标签会自动测试并推送 `linux/amd64` 镜像至 GHCR（同时打 `latest` 和 `sha-<7位哈希>` 标签）：
  - `ghcr.io/fakedplains/pokemon-localdex-api`
  - `ghcr.io/fakedplains/pokemon-localdex-crawler`
  - `ghcr.io/fakedplains/pokemon-localdex-web`
- **本地手动交叉构建推送**（需先 `docker login ghcr.io`）：
  ```bash
  make ghcr-push   # 自动使用 docker buildx --platform linux/amd64 推送全部三个镜像
  ```

#### 第三步：按需独立准备各服务 `.env` 并拉取 GHCR 镜像启动
- 若 GHCR 包设为私有，先在 VPS 执行一次 `echo <PAT_read_packages> | docker login ghcr.io -u <github用户名> --password-stdin`。
- 分别为需要的组件拷贝并填写 `.env`（各服务完全解耦，可只部署其中任意一个或多个）：
  ```bash
  cp deploy/api/.env.example     deploy/api/.env      # DATABASE_URL / ALLOWED_ORIGINS
  cp deploy/crawler/.env.example deploy/crawler/.env  # DATABASE_URL / CRAWLER_SCHEDULE / CRAWLER_TRIGGER_TOKEN
  cp deploy/web/.env.example     deploy/web/.env      # API_UPSTREAM / DOMAIN
  ```
- 通过 `deploy/deploy.sh` 统一部署或按组件单独部署/回滚：
  ```bash
  ./deploy/deploy.sh --with-proxy             # 拉取并启动 api + crawler + web + Caddy HTTPS
  ./deploy/deploy.sh api                      # 仅更新 Go API
  ./deploy/deploy.sh crawler                  # 仅更新定时爬虫服务
  ./deploy/deploy.sh web --with-proxy         # 仅更新 Web + Caddy
  ./deploy/deploy.sh api --tag sha-abc1234    # 单独将 API 回滚至指定版本 Tag
  ```
- 也可直接进入任意组件目录用原生 `docker compose` 独立操作（无需 `deploy.sh`）：
  ```bash
  cd deploy/api     && docker compose pull && docker compose up -d
  cd deploy/crawler && docker compose pull && docker compose up -d
  cd deploy/web     && docker compose --profile proxy pull && docker compose --profile proxy up -d
  ```

**线上每日定时爬虫说明（`crawler` 服务）**：
- 仅连接 `pg-prd`，默认每日 `04:00`（`CRAWLER_SCHEDULE="0 4 * * *"`，`Asia/Shanghai`）自动识别 `champions_seasons` 中的最新活跃赛季，采集 pokechamdb.com 单打/双打（`single,double`）使用率排名与详细配置并写入生产库。
- 暴露运维接口（默认绑定宿主机 `127.0.0.1:3031`）：
  - `GET /healthz`：数据库连通性与调度器健康检查
  - `GET /status`：查看下次调度时间、运行状态与最近一次采集统计
  - `POST /trigger`：立即手动触发一次采集（支持 `CRAWLER_TRIGGER_TOKEN` Bearer Token 鉴权与防重入保护）
- 也可在容器内手动执行一次性采集：
  ```bash
  cd deploy/crawler && docker compose exec crawler localdex-crawler --refresh-raw usage --season latest --format all
  ```

本地全套开发联调（保留根目录 `docker-compose.yml`）：
```bash
make db-up               # 启动本地 postgres:16-alpine 容器 (127.0.0.1:5432)
make migrate-pg          # 将 data/sqlite/localdex.sqlite 全量导入本地 PostgreSQL
make dev-api             # 连接 DATABASE_URL（本地 PG 或 SSH 隧道映射的 VPS pg-test）
make dev-crawler-daemon  # 启动独立定时爬虫守护进程 (:3031)
make dev-web             # 启动 Web 前端 (:5173)
```

### 方式二：单二进制 + systemd（裸机部署）

```bash
make build-web
cd backend
CGO_ENABLED=0 GOOS=linux go build -o bin/localdex-api ./cmd/api
CGO_ENABLED=0 GOOS=linux go build -o bin/localdex-crawler ./cmd/crawler
CGO_ENABLED=0 GOOS=linux go build -o bin/localdex-migrate ./cmd/migrate
```

参考 `deploy/api/pokemon-localdex.service`（API 服务）和 `deploy/crawler/pokemon-localdex-crawler.service`（定时爬虫守护进程）分别配置 systemd 独立托管，均通过 `DATABASE_URL` 连接独立 PostgreSQL 实例，并配合 `deploy/web/nginx.conf` 暴露 80/443 端口。

## 项目结构

```text
pokemon-localdex/
├── backend/                     Go 后端独立模块（go.mod / go.sum）
│   ├── Dockerfile               纯 Go API 独立镜像（构建上下文 ./backend）
│   ├── Dockerfile.crawler       独立定时爬虫服务镜像（构建上下文 ./backend，默认启动 daemon）
│   ├── schema/                  数据库 Schema（schema.postgres.sql / schema.sql）
│   ├── cmd/
│   │   ├── api/                 纯 Go HTTP API 服务入口（Cobra）
│   │   ├── crawler/             Go 爬虫 CLI & 每日定时守护进程（Cobra + Colly + robfig/cron）
│   │   └── migrate/             SQLite → PostgreSQL 数据迁移 CLI（pgx CopyFrom）
│   └── internal/
│       ├── api/                 HTTP 路由、CORS 白名单、Gzip 与图片代理中间件（Gin）
│       ├── store/               GORM 单表查询层（PostgreSQL 16）
│       ├── battle/              伤害计算引擎（goja + 嵌入式 smogon-calc bundle）
│       └── crawler/             52Poké & pokechamdb 爬虫（Colly / 双数据库写库 / form_name_rules.json）
├── frontend/                    前端独立 npm workspace（package.json / package-lock.json）
│   ├── Dockerfile               纯前端独立镜像（Node 构建 + Nginx 静态托管与反代）
│   ├── nginx.conf.template      前端 Nginx 模板（支持 API_UPSTREAM 环境变量）
│   ├── web/                     React 18 + Vite Web SPA（构建输出 -> frontend/dist/）
│   ├── miniprogram/             Taro 4.2.0 + React 18 微信小程序
│   └── shared-types/            前端共享 TypeScript 类型与常量（@pokemon-localdex/store-types）
├── deploy/                      分组件独立生产配置（db / api / crawler / web 各含 docker-compose.yml 与 .env.example）与 deploy.sh
├── scripts/                     辅助脚本（smogon bundle 构建、表单名补全、种子 SQL）
├── data/                        本地 SQLite 数据库 [Git LFS] 与爬虫缓存
├── docs/                        项目文档
├── Makefile                     根目录常用开发/构建/测试快捷入口
├── docker-compose.yml           多服务独立编排（db + api + crawler + web + 可选 caddy profile）
└── .github/workflows/           前后端与爬虫并行测试/镜像构建 + Docker/SSH 部署工作流
```

## 常用 API 端点

所有接口同时支持 `/api/*` 与根路径 `/*`：

- `GET /api/health` — 健康检查
- `GET /api/pokemon` / `/api/pokemon/cards` / `/api/pokemon/table` / `/api/pokemon/cards/position` — 图鉴列表与定位
- `GET /api/pokemon/:id` / `/api/pokemon/:id/summary` / `/api/pokemon/:id/evolution` — 宝可梦详情、摘要与进化链
- `GET /api/pokemon/:id/learnset/meta` / `/api/pokemon/:id/learnset` — 招式学习表元信息与明细
- `GET /api/pokemon/:id/usage` & `GET /api/champions/seasons` — Champions 赛季与对战使用率
- `GET /api/moves` / `/api/moves/:id` / `/api/moves/:id/pokemon` — 招式列表、详情与反查
- `GET /api/abilities` / `/api/abilities/:id` / `/api/abilities/:id/pokemon` — 特性列表、详情与反查
- `GET /api/items` / `/api/items/:id` — 道具列表与详情
- `GET /api/field-effects` / `/api/field-effects/:id` — 场地效果列表与详情
- `POST /api/battle/damage` — 伤害计算
- `GET /api/search?q=...` — 全局搜索
- `POST /api/resolve-names` — 批量名称/ID 解析
- `GET /api/image-proxy?url=...` — 52Poké 图片防盗链代理与磁盘缓存

## 文档导航

完整文档索引见 [`docs/README.md`](docs/README.md)：

- **系统架构**：[`docs/architecture/overview.md`](docs/architecture/overview.md) · [`database.md`](docs/architecture/database.md) · [`api.md`](docs/architecture/api.md) · [`crawler.md`](docs/architecture/crawler.md)
- **开发规则**：[`AGENTS.md`](AGENTS.md) · [`docs/rules/dev-guidelines.md`](docs/rules/dev-guidelines.md)
- **待办与路线**：[`docs/backlog/INDEX.md`](docs/backlog/INDEX.md) · [`feature-roadmap.md`](docs/backlog/feature-roadmap.md) · [`review-db-and-logic.md`](docs/backlog/review-db-and-logic.md)

