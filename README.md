# Pokemon LocalDex

一个面向宝可梦玩家的**一站式中文资料库与排位对战辅助工具**，覆盖全世代宝可梦图鉴、招式/特性/道具/场地百科、Champions 排位使用率统计、队伍构筑与综合分析、伤害计算器与属性克制表。

基础资料源自 [52Poké Wiki](https://wiki.52poke.com/)，Champions 排位使用率与主流配置数据源自 [pokechamdb.com](https://pokechamdb.com/)。

---

## 在线访问

前端打 `frontend-v*`（或全量 `release-v*`）Tag 后，Web SPA 静态产物会经审批同步发布至 **Cloudflare Pages**（海外主站）与 **EdgeOne Makers**（国内访问优化线）；VPS 后端采用双网络隔离架构，API 容器不暴露宿主机端口，仅在 `localdex-edge-net` 内网供 Cloudflare Named Tunnel 与 Caddy（回源密钥头鉴权）访问：

| 站点 | 访问地址 | 部署方式与说明 |
| --- | --- | --- |
| **官方主站（全球）** | [https://pokechampdex.win/](https://pokechampdex.win/) | **推荐入口** — Cloudflare Pages 托管，后端经 Cloudflare Tunnel 接入 `https://api.pokechampdex.win`；中国大陆 IP 访问会自动 302 跳转至国内优化线 |
| **国内优化线** | [https://cn.pokechampdex.win/](https://cn.pokechampdex.win/) | **国内加速镜像** — EdgeOne Makers 托管，后端经 EdgeOne + Caddy 接入 `https://api-cn.pokechampdex.win` |

> 使用提示：
> 
> - 您的**宝可梦盒子与队伍数据保存在浏览器的 `localStorage` 中**，与访问域名绑定。如在 `pokechampdex.win` 与 `cn.pokechampdex.win` 之间切换或备份数据，可在「队伍」页使用 **JSON 导出 / Showdown 导出**，再到目标地址一键导入。

---

## 功能介绍与使用说明

### 1. 百科资料库

通过顶部「资料库」下拉菜单切换，并随时可用顶部**全局搜索**按中文 / 英文 / 日文名或编号跨分类直达条目：

- **宝可梦图鉴（`#/pokedex`）**：
  - **多维度筛选与视图**：支持按属性、初登场世代、Champions 赛季可用池筛选；支持在**卡片视图**、**表格速度线视图**（无加点 / 满速 / 极速排序）与**赛季使用率排行模式**（形态级单打/双打排名）之间切换。
  - **形态优先 & 跨世代查看**：右侧详情抽屉支持自由切换所有形态（超级进化、地区形态、超极巨化等）及世代版本，自动展示对应属性、种族值与特性。
  - **四 Tab 联动**：
    - **种族值**：内嵌实时能力值计算器，支持经典 EV 模式与 Champions SP 模式切换。
    - **招式表**：按世代、游戏版本、形态与学习方式（升级 / 招式机 / 遗传 / 教授等）检索可学招式。
    - **进化链**：展示完整进化与形态变化路径。
    - **对战数据（Champions）**：查看当前形态在指定赛季单/双打中的常用招式、道具、特性、性格、努力值分布与常见队友；支持**一键将主流性格/努力值应用到能力值计算器**、**点击招式跳转招式表检索**、**点击队友直接切换查看**，或**一键带主流配置保存到盒子 / 发送到伤害计算器**。
- **招式 / 特性 / 道具 / 场地效果（`#/moves` · `#/abilities` · `#/items` · `#/field-effects`）**：
  - 提供完整效果说明、跨世代变更时间线、52Poké Wiki 原文跳转；招式与特性支持**反查可学习 / 拥有的全部宝可梦**。

### 2. 队伍构筑与分析（`#/teams`）

- **宝可梦盒子 & 6 槽位队伍**：自由管理个人培养配置（性格、特性、道具、努力值/SP、个体值、4 招式），组装多支 6 人对战队伍。
- **队伍综合分析面板**：
  - **属性联防热力表**：统计全队对 18 属性的弱点 / 抗性 / 免疫分布，自动结合飘浮、引火、储水、厚脂肪等免疫/减伤特性修正，高亮共同弱点。
  - **招式打击面与速度梯度**：汇总全队打击覆盖面，按实数展示队内速度层次。
  - **Champions 赛制合规校验**：选择赛季后自动校验宝可梦池、道具池与规则冲突。
- **导入导出与分享**：支持 **Pokémon Showdown / Pokepaste 文本双向导入导出**（兼容中/英文格式）、本地 JSON 备份恢复，以及一键生成**队伍分享长图**。

### 3. 对战计算工具

- **伤害计算器（`#/damage`）**：
  - 支持 **Gen 0（Champions SP 模式）至 Gen 9** 完整计算，切换赛制时自动完成经典 EV ↔ Champions SP 换算。
  - 支持形态切换自动绑定超级石/专属道具与特性，可直接载入 Champions 热门配置；提供天气、场地、双墙、灾厄特性、太晶化、能力等级等完整开关（天气与场地按钮再次点击即可取消）。
  - 结果面板展示精确伤害数值与百分比、**16 乱数明细**、**确一 / 确二（OHKO / 2HKO）概率**及修正因子拆解。
- **属性克制表（`#/typechart`）**：18 属性攻防相克倍率矩阵速查。

### 4. 微信小程序

仓库同步维护基于 Taro 4.2.0 + React 18 的微信小程序客户端（`frontend/miniprogram`），复用同一套 Go 后端 API，覆盖图鉴、资料库、队伍、伤害计算与属性克制表。

---

## 技术架构

仓库采用**前后端完全解耦结构**（`backend/` 为独立 Go 1.25+ 模块，`frontend/` 为独立 Node.js 22+ npm workspace），纯 Go (`CGO_ENABLED=0`) 运行时零 Node.js 依赖：

```text
52Poké Wiki / pokechamdb.com
        │  Colly + goquery / net/http (缓存优先)
        ▼
localdex-crawler (一次性 CLI)  &  localdex-worker (定时任务服务 :3031)
        │  DML-only Upsert / internal/scheduler → internal/service
        ▼
   PostgreSQL 16 (33 张表，形态优先 & 世代范围模型)
        ▲  GORM 纯单表原子查询 (internal/store)
        │
localdex-api (Gin :3030)
  ├── internal/api      HTTP 路由、CORS 白名单、Gzip、图片代理缓存
  ├── internal/service  业务编排、跨表内存组装、DTO 映射、名称解析
  └── internal/battle   纯 Go 伤害引擎 (goja + //go:embed smogon_bundle.js)
        ▲
        ├── Web SPA (React 18 + Vite + 玻璃拟态 UI，Cloudflare Pages 静态托管)
        └── 微信小程序 (Taro 4.2.0 + React 18，SafeImage 代理)
```

### 技术亮点

- **清晰的单向分层后端 (`backend/`)**：严格遵守 `cmd/api → internal/api → internal/service → internal/store & internal/battle` 依赖边界；`internal/store` 只做纯单表 GORM 原子查询，跨表内存组装与业务编排收敛在 `internal/service`。
- **纯 Go 内嵌伤害计算引擎 (`backend/internal/battle`)**：通过 `goja` JS 引擎执行预打包的 `@fakedplains/smogon-calc`（`//go:embed smogon_bundle.js`），单二进制即可完成 Gen 0–9 精确计算。
- **独立后台定时任务服务 (`backend/cmd/worker` + `backend/internal/worker` + `backend/internal/scheduler`)**：插件式多任务 Cron 调度器（`robfig/cron/v3`，支持 `jobs.json` 声明式配置、按任务独立单飞锁、优雅退出），暴露 `:3031` `/healthz` `/status` `POST /trigger[/{job}]`，内置 `champions-season-sync`、`champions-regulation-sync` 与 `usage-sync` 定时任务（默认只启用赛季同步和使用率同步）。
- **一次性 Go 爬虫 CLI (`backend/cmd/crawler`)**：基于 **Cobra + Colly + goquery**，遵守缓存优先、简体优先（`variant=zh-hans` + OpenCC 兜底）与 DML-only 增量 upsert 规范，按需运行全量或单实体采集。
- **防盗链图片代理 (`GET /api/image-proxy`)**：解决 52Poké 图片外链限制并提供本地磁盘缓存。

---

## 仓库目录结构

```text
pokemon-localdex/
├── backend/                          Go 后端独立模块（Go 1.25+, go.mod / go.sum）
│   ├── Dockerfile                    Go API 独立生产镜像（CGO_ENABLED=0）
│   ├── Dockerfile.worker             后台定时任务服务独立生产镜像（CGO_ENABLED=0）
│   ├── .env.example                  本地开发数据库与自动 SSH 隧道配置模板
│   ├── schema/                       DDL 唯一真实来源（schema.postgres.sql + migrations/，34 张表）
│   ├── cmd/
│   │   ├── api/                      Go HTTP API 入口（Cobra）
│   │   ├── worker/                   后台定时任务服务薄入口（Cobra）
│   │   └── crawler/                  一次性 Go 爬虫 CLI（Cobra + Colly）
│   └── internal/
│       ├── api/                      Gin 路由、按领域拆分的 handler_*.go、CORS/Gzip/图片代理
│       ├── worker/                   定时任务插件注册中心、jobs.json 声明式配置与 job_*.go
│       ├── scheduler/                通用多任务 Cron 调度器与运维探针（/healthz /status /trigger）
│       ├── service/                  业务编排、跨表内存组装、DTO 映射、使用率同步、battle 适配层
│       ├── store/                    纯单表 GORM 模型与原子查询（PostgreSQL 16）
│       ├── battle/                   伤害计算引擎（goja + 嵌入式 smogon_bundle.js）
│       └── crawler/                  四层爬虫（工具/解析/DML-only 写库/source/form_name_rules.json）
│
├── frontend/                         前端独立 npm workspace（Node.js 22+）
│   ├── web/                          React 18 + Vite Web SPA（构建输出 -> frontend/dist/，部署至 Cloudflare Pages）
│   ├── miniprogram/                  Taro 4.2.0 + React 18 微信小程序
│   └── shared-types/                 前后端/多端共享 TypeScript 类型与常量
│
├── deploy/                           VPS 后端与边缘网关分组件独立部署配置（双网络隔离）
│   ├── db/                           统一单实例 PG 16 模板（按环境隔离多实例运行）
│   ├── api/                          Go API compose / .env.example / systemd unit（仅内网暴露 :3030）
│   ├── worker/                       后台定时任务 worker compose / .env.example / systemd unit
│   ├── caddy/                        EdgeOne HTTPS 回源反代（Caddyfile / compose / .env.example，仅连 edge 网）
│   ├── tunnel/                       Cloudflare Named Tunnel（cloudflared compose / .env.example，仅连 edge 网）
│   ├── deploy.sh                     统一或单组件部署/回滚脚本（db / api / worker / caddy / tunnel）
│   ├── db-ops.sh                     PostgreSQL 热备份 / 列表 / 原子回滚脚本（VPS 直跑与 CI 复用）
│   ├── worker-ops.sh                 Worker 定时任务状态查询与手动触发脚本（VPS 直跑与 CI 复用）
│   ├── caddy-ops.sh                  Caddy 语法校验 / 零停机热重载 / 状态与日志运维脚本
│   └── tunnel-ops.sh                 Cloudflare Tunnel 状态 / 日志 / 重启与重建运维脚本
│
├── scripts/                          辅助工具（ensure-db-tunnel.sh / build-smogon-bundle.mjs）
├── docs/                             结构化项目文档（architecture / rules / backlog / archive）
├── Makefile                          本地开发、构建、测试、隧道与 GHCR 推送快捷入口
├── docker-compose.yml                本地后端多服务 Docker 联调编排（db + api + worker）
└── .github/workflows/                按 Tag 前缀分流的 CI/CD 工作流（api/worker/frontend + rollback + db/worker/caddy/tunnel 运维）
```

---

## 本地开发指南

### 1. 环境要求

- **Go >= 1.25**（后端 API、伤害计算引擎与爬虫）
- **Node.js >= 22**（Web SPA、小程序构建与辅助脚本）
- **Docker & Docker Compose**（本地 PostgreSQL 或容器化部署）

### 2. 安装依赖

```bash
cd backend && go mod download
cd ../frontend && npm install
```

### 3. 准备数据库连接（二选一）

#### 方式 A：连接远程测试 PostgreSQL（推荐，自动管理 SSH 隧道）

```bash
cp backend/.env.example backend/.env
# 编辑 backend/.env，填入测试库 DATABASE_URL 与 DB_SSH_HOST / DB_SSH_USER 等信息
```

配置完成后，运行 `make dev-api`、`make dev-worker`、`make test-go`、`make crawl-usage-latest` 时会自动通过 `scripts/ensure-db-tunnel.sh` 建立断线重连的 SSH 端口转发隧道，并在服务退出后自动关闭。也可手动管理隧道：

```bash
make db-tunnel         # 后台常驻启动隧道
make db-tunnel-status  # 查看隧道状态
make db-tunnel-stop    # 停止隧道
```

#### 方式 B：使用本地 Docker PostgreSQL

```bash
make db-up             # 启动本地 postgres:16-alpine (127.0.0.1:5432，首次自动执行 schema.postgres.sql)
```

### 4. 启动开发服务

```bash
# 启动 Go API 服务（默认监听 0.0.0.0:3030）
make dev-api

# 启动 Web 开发服务器（localhost:5173，Vite 自动代理 /api -> 127.0.0.1:3030）
make dev-web

# 按需启动后台定时任务服务（监听 :3031，提供 /healthz /status POST /trigger[/{job}]）
make dev-worker
```

### 5. 构建与测试

```bash
# 运行全部前后端测试
make test

# 分别运行后端 / 前端检查
make test-go           # cd backend && go test -v ./...
make test-web          # cd frontend && npm run check:web:type && npm run check:web:unit

# 编译独立二进制与 Web 产物
make build             # 构建 localdex-api / localdex-worker / localdex-crawler + frontend/dist/
make build-api
make build-worker
make build-crawler
make build-web

# 重新打包 smogon-calc bundle（仅在升级 @fakedplains/smogon-calc 时执行）
make build-smogon-bundle
```

### 6. 运行 Go 爬虫

```bash
# 一键采集最新 Champions 赛季单双打使用率（自动走 backend/.env 配置与 SSH 隧道）
make crawl-usage-latest

# 手动运行任意子命令（需设置 DATABASE_URL 或传 --database-url）
cd backend
go run ./cmd/crawler --help

# 小范围干跑验证（--dry-run 不写库）
DATABASE_URL="$DATABASE_URL" go run ./cmd/crawler --dry-run pokemon --pokemon 皮卡丘
DATABASE_URL="$DATABASE_URL" go run ./cmd/crawler --dry-run learnsets --pokemon 喷火龙 --generations 9

# 常用采集子命令：catalog / pokemon / pokemon-abilities / evolution /
# form-changes / form-items / learnsets / champions / field-effects /
# usage / all
DATABASE_URL="$DATABASE_URL" go run ./cmd/crawler usage --season latest --format all --refresh-raw
```

### 7. 微信小程序开发

```bash
cd frontend
npm run dev:weapp                                            # 开发模式（默认指向 http://localhost:3030）
API_BASE_URL=https://api.example.com npm run build:weapp     # 生产构建（输出 frontend/miniprogram/dist/）
```

### 8. AI Coding Agent 代码知识图谱（GitNexus，可选）

新设备（Windows / macOS）拉取代码后，运行一条命令即可自动安装/检查 GitNexus、构建本地图谱与 BM25 索引、为本机已安装的 Coding Agent 注册 MCP，并安装后台异步刷新 Git Hooks（`post-commit` / `post-merge` / `post-checkout`，保留已有 `git-lfs` 等钩子）：

```bash
node scripts/setup-gitnexus.mjs   # 或 make setup-gitnexus
```

仓库根目录已内置跨平台 `.mcp.json`（供 Claude Code / Cursor 等支持项目级 MCP 的工具直接发现）；如需卸载自动刷新钩子，可执行 `node scripts/setup-gitnexus.mjs --uninstall-hooks`。

---

## 生产部署与 CI/CD

后端与边缘网关采用 **VPS 分组件独立配置 + 双网络隔离 + 镜像拉取**（`db` + `api` + `worker` + `caddy` + `tunnel`，零服务端编译）；Web 前端静态站双线部署至 **Cloudflare Pages** 与 **EdgeOne Makers**（历史 VPS Web 容器与 GitHub Pages 部署方式已归档至 `archive/frontend-vps-ghpages-deploy` 分支）。

### CI/CD 自动构建与发布（GitHub Actions）

工作流位于 `.github/workflows/`，**仅在推送 Git Tag 时**按前缀分流触发（普通分支提交、PR 均不触发自动构建）。后端工作流构建并推送 `linux/amd64` 镜像至 GHCR（同时生成 `<tag>`、`latest` 与 `sha-<7位哈希>` 标签），配置 `SERVER_HOST` 后经 `prd-publish` 审批自动 SSH 登录 VPS 拉取新镜像重启对应服务；前端工作流单次构建后经 `prd-publish` 审批并行部署至 Cloudflare Pages 与 EdgeOne Makers：

| 工作流 | 触发条件（Git Tag） | 产出与部署目标 |
| --- | --- | --- |
| `.github/workflows/api.yml` | 推送 `api-v*` / `backend-v*` / `release-v*` 或手动触发 | 测试/编译 GHCR API 镜像 + `prd-publish` 审批后按差异增量同步 `deploy/deploy.sh` 与 `deploy/api/`（无变动跳过、不覆盖 `.env`）并部署 VPS |
| `.github/workflows/worker.yml` | 推送 `worker-v*` / `backend-v*` / `release-v*` 或手动触发 | 测试/编译 GHCR Worker 镜像 + `prd-publish` 审批后按差异增量同步 `deploy/deploy.sh` 与 `deploy/worker/`（含 `jobs.json`，无变动跳过、不覆盖 `.env`）并部署 VPS |
| `.github/workflows/frontend.yml` | 推送 `frontend-v*` / `release-v*` 或手动触发（支持选 `all` / `cloudflare` / `edgeone`） | 类型检查/单测 + 单次构建静态产物 + `prd-publish` 审批后分别注入 `PUBLIC_API_BASE_URL` / `EDGEONE_API_BASE_URL` 并部署至 Cloudflare Pages 与 EdgeOne Makers |
| `.github/workflows/rollback.yml` | 手动 `workflow_dispatch`（需 `prd-publish` 审批） | 按差异增量同步 `deploy/deploy.sh` 与对应服务配置（无变动跳过、不覆盖 `.env`）并将 VPS 指定后端服务（`api` / `worker` / `all`）回滚至指定 GHCR 标签 |
| `.github/workflows/db-ops.yml` | 手动 `workflow_dispatch`（需 `prd-publish` 审批） | 统一数据库运维：按差异增量同步 `deploy/db-ops.sh` 与 `deploy/db/` 后，支持 `list` / `backup` / `restore`（输 `RESTORE`）/ `exec-sql` & `exec-file`（输 `EXEC`）/ `restart`（输 `RESTART`，重启现有容器）/ `redeploy`（输 `REDEPLOY`，删旧容器启新容器并保留持久化卷），变更与生命周期操作均默认先留校验通过的安全快照 |
| `.github/workflows/worker-trigger.yml` | 手动 `workflow_dispatch`（需 `prd-publish` 审批） | 按差异增量同步 `deploy/worker-ops.sh` 与 `deploy/worker/` 后查看 VPS Worker 任务状态或手动触发指定定时任务（`usage-sync` / `champions-season-sync` / `champions-regulation-sync`，支持传入 JSON 参数、异步触发或等待结果） |
| `.github/workflows/caddy-ops.yml` | 手动 `workflow_dispatch`（需 `prd-publish` 审批） | 增量同步 `deploy/caddy-ops.sh` 与 `deploy/caddy/`（含 `Caddyfile`，不覆盖 `.env`）并支持 `status` / `logs` / `validate` / `reload`（零停机热重载）/ `restart` / `redeploy` |
| `.github/workflows/tunnel-ops.yml` | 手动 `workflow_dispatch`（需 `prd-publish` 审批） | 增量同步 `deploy/tunnel-ops.sh` 与 `deploy/tunnel/`（不覆盖 `.env`）并支持 `status` / `logs` / `restart` / `redeploy`（含可选拉取最新 `cloudflared` 镜像） |

> **双线前端运行时注入与静态规则**：前端构建产物保持环境无关，部署阶段由 `.github/scripts/inject-web-runtime-config.mjs` 分别将 `PUBLIC_API_BASE_URL`（`https://api.pokechampdex.win`）和 `EDGEONE_API_BASE_URL`（`https://api-cn.pokechampdex.win`）内联写入 HTML 入口页与 `dist/runtime-config.js`。Cloudflare Pages 使用 `frontend/web/public/_headers` + `_redirects`，EdgeOne Makers 使用 `frontend/web/public/edgeone.json`（CI 部署时自动剔除另一平台的专属配置文件）。

本地也可直接交叉构建并推送后端镜像（需先 `docker login ghcr.io`）：

```bash
make ghcr-push          # 推送 api / worker 两个 linux/amd64 镜像
```

### 方式一：VPS 后端与边缘网关分组件容器部署（推荐）

`deploy/` 下五个组件各自独立，并采用**双网络隔离**：`localdex-net`（数据网：`db` + `api` + `worker`）与 `localdex-edge-net`（边缘接入网：`api` + `caddy` + `tunnel`），`api` 不暴露宿主机端口，网关层无法直连数据库与 Worker：

#### 1. 启动 PostgreSQL 16 实例（支持 prd / test 多环境隔离）

```bash
cp deploy/db/.env.example deploy/db/.env.prd   # 线上库：127.0.0.1:5432, 网络 localdex-net, 别名 pg-prd
cp deploy/db/.env.example deploy/db/.env.test  # 测试库（可选）：127.0.0.1:5433, 网络 localdex-test-net, 别名 pg-test

./deploy/deploy.sh db --name localdex-db-prd  --env-file deploy/db/.env.prd
./deploy/deploy.sh db --name localdex-db-test --env-file deploy/db/.env.test
```

#### 2. 配置并部署后端应用服务与边缘网关

```bash
cp deploy/api/.env.example     deploy/api/.env          # DATABASE_URL / ALLOWED_ORIGINS（含 cn.pokechampdex.win）
cp deploy/worker/.env.example  deploy/worker/.env       # DATABASE_URL / WORKER_TRIGGER_TOKEN（任务调度已在 deploy/worker/jobs.json 纳管）
cp deploy/caddy/.env.example   deploy/caddy/.env        # ORIGIN_SECRET（与 EdgeOne 规则引擎保持一致）
cp deploy/tunnel/.env.example  deploy/tunnel/.env       # TUNNEL_TOKEN（Zero Trust 指向 http://pokemon-localdex-api:3030）

# 全量部署后端应用服务（api + worker；自动创建 localdex-edge-net）
./deploy/deploy.sh

# 单独部署边缘网关（不随业务发布误重启）
./deploy/deploy.sh caddy
./deploy/deploy.sh tunnel

# 按组件单独更新或回滚至指定 Tag
./deploy/deploy.sh api
./deploy/deploy.sh worker
./deploy/deploy.sh api --tag sha-abc1234
```

#### 3. 后台定时任务服务运维（`worker` 服务）

默认定时任务：`champions-season-sync` 每日 `03:30` 同步 Champions 赛季（缺少关联赛制或必填字段解析失败的赛季不入库，记入 `unresolvedSeasons`），`usage-sync` 每日 `04:00` 同步最新赛季单双打使用率。`champions-regulation-sync` 已配置但默认关闭。服务绑定宿主机 `127.0.0.1:3031` 提供运维接口：

- `GET /healthz`：数据库连通性与调度器健康检查
- `GET /status`：所有已注册任务的下次调度时间、当前运行状态与最近执行统计
- `POST /trigger` / `POST /trigger/{job}`：手动立即触发指定任务（支持 `WORKER_TRIGGER_TOKEN` Bearer Token 鉴权、单任务防重入以及通过 JSON Body 或 `?params=<json>` 传入单次覆盖参数，未传使用默认配置，反序列化或校验失败返回 `400` 终止触发；仅注册单任务时可直接 `POST /trigger`）。例如：
  ```bash
  curl -X POST http://127.0.0.1:3031/trigger/usage-sync \
    -H "Content-Type: application/json" \
    -d '{"season":"M-9","formats":"double","limit":10,"dryRun":true}'
  # 或通过运维脚本：
  ./deploy/worker-ops.sh trigger --job usage-sync --params '{"season":"M-9","formats":"double","dryRun":true}' --wait
  ```

### 方式二：后端裸机单二进制 + systemd

```bash
cd backend
CGO_ENABLED=0 GOOS=linux go build -o bin/localdex-api ./cmd/api
CGO_ENABLED=0 GOOS=linux go build -o bin/localdex-worker ./cmd/worker
CGO_ENABLED=0 GOOS=linux go build -o bin/localdex-crawler ./cmd/crawler
```

参考 `deploy/api/pokemon-localdex.service` 与 `deploy/worker/pokemon-localdex-worker.service` 完成后端托管配置；前端静态产物通过 `make build-web` 构建后由 Cloudflare Pages 托管。

---

## 常用 API 端点

所有接口同时挂载在根路径 `/*` 与 `/api/*` 下；除 `/health` 与二进制 `/image-proxy` 外，所有 JSON 接口统一返回 HTTP `200` 与固定三字段信封 `{ "code": 0, "msg": "success", "data": ... }`（所有列表接口 `data` 均包装为 `{ "list": [...], ... }`，查无记录属于正常成功返 `data: null` / `data: { "list": [] }`）。每个端点的请求参数与响应字段见 [`docs/architecture/api.md`](docs/architecture/api.md)；Worker 探针与定时任务参数见 [`docs/architecture/worker.md`](docs/architecture/worker.md)。

| 模块 | 端点 | 说明 |
| --- | --- | --- |
| **系统** | `GET /api/health` | 服务状态与 PostgreSQL 连通性检查 |
| **图鉴** | `GET /api/pokemon` · `/pokemon/cards` · `/pokemon/table` | 图鉴列表（支持搜索/属性/世代/赛季筛选，编号/使用率/速度正倒序） |
| | `GET /api/pokemon/cards/:id/position` | 定位指定宝可梦/形态在当前列表中的索引 |
| | `GET /api/pokemon/:id` · `/:id/summary` · `/:id/evolution` | 宝可梦完整详情、轻量摘要与进化链 |
| | `GET /api/pokemon/:id/learnset/meta` · `/:id/learnset` | 招式学习表元信息与按 `formId`/世代/版本分页明细 |
| | `GET /api/pokemon/:id/usage` · `/:id/usage/history` | Champions 赛季形态级对战使用率、配置统计与每日排名历史 |
| **Champions** | `GET /api/champions/seasons` · `/champions/seasons/:id/rules` | 赛季列表与对应赛制合规宝可梦/道具可用池 |
| **百科词条** | `GET /api/moves` · `/moves/:id` · `/moves/:id/pokemon` · `/:id/position` | 招式列表、详情、反查与列表定位 |
| | `GET /api/abilities` · `/abilities/:id` · `/abilities/:id/pokemon` · `/:id/position` | 特性列表、详情、反查与列表定位 |
| | `GET /api/items` · `/items/:id` · `/items/:id/position` | 道具列表、详情与列表定位 |
| | `GET /api/field-effects` · `/field-effects/:id` | 天气/场地/空间/障碍/壁障/阵营状态列表（支持 `q` 搜索）与详情 |
| **对战与工具** | `POST /api/battle/damage` · `/battle/damage/quick` | Gen 0–9 纯 ID 单条伤害计算（含 16 乱数与修正拆解）与 Champions 攻/守主流速算 |
| | `POST /api/resolve-names` | 批量中英文名称 / ID 解析（Showdown 导入导出） |
| | `GET /api/image-proxy?url=...` | 52Poké 图片防盗链代理与磁盘缓存 |

---

## 文档导航

完整文档地图与阅读路由见 [`docs/README.md`](docs/README.md)：

- **AI Agent 总入口**：[`AGENTS.md`](AGENTS.md)
- **系统架构参考**：[`docs/architecture/overview.md`](docs/architecture/overview.md) · [`deployment.md`](docs/architecture/deployment.md) · [`database.md`](docs/architecture/database.md) · [`api.md`](docs/architecture/api.md) · [`worker.md`](docs/architecture/worker.md) · [`crawler.md`](docs/architecture/crawler.md)
- **工程开发规则**：[`docs/rules/dev-guidelines.md`](docs/rules/dev-guidelines.md) · [`.claude/mvp/design-guide.md`](.claude/mvp/design-guide.md)
- **待办与路线图**：[`docs/backlog/INDEX.md`](docs/backlog/INDEX.md) · [`feature-roadmap.md`](docs/backlog/feature-roadmap.md) · [`review-db-and-logic.md`](docs/backlog/review-db-and-logic.md) · [`effects-extraction-plan.md`](docs/backlog/effects-extraction-plan.md)
