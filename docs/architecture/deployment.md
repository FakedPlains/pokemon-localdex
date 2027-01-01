# 网络与生产部署架构（权威运维文档）

> **权威定位**：本文档是 Pokemon LocalDex 全链路网络拓扑、VPS 双网络隔离编排、双线 CDN 接入、CI/CD 工作流及无停机切流/运维操作的权威架构参考。
> **实时维护与公开仓库脱敏红线**：凡修改 `deploy/`、`docker-compose.yml`、`.github/workflows/`、`.github/scripts/`、域名路由或网关隔离架构，**必须在同一改动内同步更新本文档**（见 [`../../AGENTS.md`](../../AGENTS.md) 第三节第 7 条）。由于本仓库为公开项目，**严禁在本文档或任何入库文件中写入源站公网 IP、VPS 服务商名称、云账号/Zone/Tunnel ID、具体速率限制阈值与豁免表达式、具体 WAF 规则组开关状态、私有自定义请求头名或任何密钥/Token**；精细线上参数统一以控制面只读工具按需查询为准。

---

## 一、全链路网络与双线部署架构

系统采用**前后端分离 + 国内外双线边缘加速 + VPS 双网络隔离**架构：Web 静态产物单次构建后并行发布到 **Cloudflare Pages**（海外主站）与 **EdgeOne Makers**（国内优化线），分别通过各自专属 API 域名回源至同一台 VPS 上的无宿主机端口 Go API 容器。

```text
                        ┌──────────────────────────────────────────────────────┐
                        │                   用户浏览器 / 小程序                   │
                        └───────────────┬──────────────────────┬───────────────┘
                                        │                      │
                     [海外 / 全球主线]   │                      │   [国内优化线]
                                        ▼                      ▼
              ┌─────────────────────────────────┐    ┌─────────────────────────────────┐
              │       Cloudflare Pages          │    │      EdgeOne Makers (国际站)     │
              │  pokechampdex.win               │    │  cn.pokechampdex.win            │
              │  (_headers / _redirects)        │    │  (edgeone.json 重定向/缓存头)     │
              │  内联注入 api.pokechampdex.win   │    │  内联注入 api-cn.pokechampdex.win│
              └────────────────┬────────────────┘    └────────────────┬────────────────┘
                               │ HTTPS /api/*                         │ HTTPS /api/*
                               ▼                                      ▼
              ┌─────────────────────────────────┐        ┌────────────────────────────┐
              │     Cloudflare Edge 边缘节点     │        │   EdgeOne Edge 加速站点     │
              │     api.pokechampdex.win        │        │   api-cn.pokechampdex.win  │
              │     • 边缘缓存 / 限流 / 防护      │        │   • 边缘缓存 / 限流 / 防护  │
              └────────────────┬────────────────┘        │   • 规则引擎注入回源密钥头  │
                               │ 出站隧道                 └─────────────┬──────────────┘
                               │ (零公网入站端口)                         │ HTTPS :443 (TCP)
                               ▼                                        ▼
╔═══════════════════════════════ VPS (独立 Docker Compose 分组件编排) ═══════════════════════════════╗
║                                                                                                     ║
║  ┌────────────────────────── 边缘接入网 localdex-edge-net (网关隔离层) ───────────────────────────┐  ║
║  │                                                                                               │  ║
║  │  ┌───────────────────────────┐                        ┌───────────────────────────────────┐   │  ║
║  │  │ pokemon-localdex-tunnel   │                        │ pokemon-localdex-caddy            │   │  ║
║  │  │ cloudflare/cloudflared    │                        │ caddy:2-alpine (:443 TCP 入站)     │   │  ║
║  │  │ 零宿主机端口 / OOM 保护    │                        │ • 校验回源密钥头 (未通过返回 403)   │   │  ║
║  │  │ Zero Trust → api:3030     │                        │ • 剥离密钥头与 Server 指纹头        │   │  ║
║  │  └─────────────┬─────────────┘                        │ • 透传 CDN 认证真实客户端 IP       │   │  ║
║  │                │ http://api:3030                      └─────────────────┬─────────────────┘   │  ║
║  │                │ (或 pokemon-localdex-api:3030)                          │ http://pokemon-     │  ║
║  │                │                                                        │ localdex-api:3030   │  ║
║  │                └──────────────────────────┬─────────────────────────────┘                     │  ║
║  │                                           ▼                                                   │  ║
║  │                           ┌───────────────────────────────┐                                   │  ║
║  │                           │     pokemon-localdex-api      │                                   │  ║
║  │                           │     Go Gin :3030 (仅内网暴露)  │                                   │  ║
║  │                           │     零宿主机端口 / api_cache卷  │                                   │  ║
║  │                           └───────────────┬───────────────┘                                   │  ║
║  └───────────────────────────────────────────┼───────────────────────────────────────────────────┘  ║
║                                              │ (双网卡桥接：唯一跨网组件)                              ║
║  ┌────────────────────────── 数据内网 DOCKER_NETWORK (如 localdex-net) ───────────────────────────┐  ║
║  │                                           ▼                                                   │  ║
║  │  ┌────────────────────────────────┐              ┌─────────────────────────────────────────┐  │  ║
║  │  │ PostgreSQL 16 (pg-prd/pg-test) │◄─────────────│ pokemon-localdex-worker (:3031 loopback) │  │  ║
║  │  │ 仅 127.0.0.1 绑定 (SSH 隧道)   │              │ Cron 定时同步 / worker_raw 卷            │  │  ║
║  │  │ pg_data 持久化卷                │              └─────────────────────────────────────────┘  │  ║
║  │  └────────────────────────────────┘                                                           │  ║
║  └───────────────────────────────────────────────────────────────────────────────────────────────┘  ║
╚═════════════════════════════════════════════════════════════════════════════════════════════════════╝
```

### 1.1 域名与流量路由矩阵

| 域名 | 托管/入口 | 目标后端 | 说明 |
| --- | --- | --- | --- |
| `pokechampdex.win` | Cloudflare Pages（Proxied） | `https://api.pokechampdex.win` | 官方主站（SEO `canonical` 主域名；大陆地域访问自动 302 分流至国内优化线） |
| `www.pokechampdex.win` | Cloudflare Edge Redirect（Proxied） | 301 → `pokechampdex.win` / 302 → `cn.pokechampdex.win` | 边缘重定向入口（地域分流优先于 `www → root`，避免二次跳转） |
| `pokemon-localdex.pages.dev` | Cloudflare Pages 默认域 | — | 内部默认域（`_headers` 设 `noindex, nofollow`；边缘 CORS/CORP 锁定主域，对外不再作为访问入口） |
| `cn.pokechampdex.win` | EdgeOne Makers 国际站（DNS only） | `https://api-cn.pokechampdex.win` | 国内优化镜像（保留页面内 `canonical` 指向主站，不设 `noindex`） |
| `api.pokechampdex.win` | Cloudflare Edge → Named Tunnel（Proxied） | `http://api:3030` | 海外 API 入口，经 `localdex-edge-net` 直达 API |
| `api-cn.pokechampdex.win` | EdgeOne 站点 → VPS Caddy `:443`（DNS only） | `http://pokemon-localdex-api:3030` | 国内 API 入口，经回源密钥头鉴权后走 `localdex-edge-net` 直达 API |

### 1.2 双线边缘配置设计原则（Cloudflare & EdgeOne）

> 具体数值（限流阈值、封禁窗口、WAF 细则、Zone/Tunnel ID）不在公开文档中硬编码；日常运维通过只读控制面工具核验。

1. **DNS 托管边界（Cloudflare 为权威 DNS）**：
   - 海外线域名（主站、`www`、`api`）开启代理（Proxied）；
   - 国内线域名（`cn`、`api-cn`）及对应 EdgeOne 证书验证 CNAME（`_dnsauth.*`）保持纯 DNS 解析（DNS only，不可开启代理、不可删除验证记录）。
2. **边缘缓存与防串扰原则（双线对齐）**：
   - **静态前端资源**：入口 HTML（`/`、`/pokedex`、`/damage` 等）统一 `Cache-Control: no-cache, must-revalidate`，`runtime-config.js` 设 `no-store`，哈希静态资产 `/assets/*` 仅缓存 200 响应（错误状态不缓存）；
   - **图片代理（`/api/image-proxy`）**：启用长周期边缘缓存（保留完整 Query String 参与缓存键），`200` 响应浏览器侧遵循源站 30 天 `immutable` 缓存；上游确定性 `404` 由源站下发短周期 `Cache-Control`（边缘短缓、浏览器更短）并配合 Go 有界内存负缓存防穿透；`400`/`429`/`502`/`504` 一律由源站显式下发 `Cache-Control: no-store`，防止双线边缘缓存投毒；
   - **只读 JSON API**：仅对只读 `GET` 按源站 `Cache-Control` 短时边缘缓存，**严禁缓存** `POST` 计算/解析接口、`OPTIONS` 预检与健康检查端点；
   - **跨源安全隔离**：两条 API 域名分别在边缘将 `Access-Control-Allow-Origin` 锁定为各自对应的前端主域，图片代理响应头加 `Cross-Origin-Resource-Policy: same-site` 并清理多余 `Vary`，防止跨源缓存污染与第三方盗链。
3. **传输协议与安全基线（双线对齐）**：
   - 全链路强制 HTTPS、`TLS 1.2+`、启用 `HTTP/2`（含支持 HTTP/2 的边缘回源）、`Brotli/Gzip` 压缩与 `IPv6`；
   - Cloudflare 侧启用 `Smart Tiered Cache`（分层缓存减轻源站穿透）、`HTTP/3` 与 `Early Hints`；
   - 双线边缘均配置按客户端 IP 的速率限制、基础漏洞防护拦截与合理的请求体上限，避免高频刷接口或大包请求穿透至源站。
4. **控制面只读巡检约定**：
   - Cloudflare 侧通过只读权限 MCP/API 核查规则与设置；
   - EdgeOne 侧通过仅绑定 `QcloudTEOReadOnlyAccess` 的只读子账号 + `tccli teo`（国际站接入点 `teo.intl.tencentcloudapi.com`）按需核对现网状态。

---

## 二、VPS 双网络隔离与容器规格清单

### 2.1 双网络边界设计

- **边缘接入网 `localdex-edge-net`**（外部 bridge 网络，由 `deploy/deploy.sh`、`deploy/caddy-ops.sh`、`deploy/tunnel-ops.sh` 自动创建）：
  - 仅挂载 `pokemon-localdex-tunnel`、`pokemon-localdex-caddy`、`pokemon-localdex-api`；
  - 网关容器**完全无法访问** PostgreSQL 与 Worker，实现纵深防御；
  - `pokemon-localdex-api` 在该网络上同时注册别名 **`api`** 与 **`pokemon-localdex-api`**，兼容两种上游写法。
- **数据内网 `DOCKER_NETWORK`**（由 `deploy/db` Compose 创建，模板默认 `localdex-net`）：
  - 挂载 PostgreSQL、`pokemon-localdex-api`、`pokemon-localdex-worker`。

### 2.2 五大独立组件编排与资源基线

所有容器统一开启：`security_opt: ["no-new-privileges:true"]` 与 `logging: json-file (max-size: 10m, max-file: 3)`。资源上限均可通过对应 `.env` 覆盖。

| 组件目录 | 容器名 / Compose 项目 | 挂载网络 | 宿主机端口 | 默认内存 / CPU / OOM | 健康探针 |
| --- | --- | --- | --- | --- | --- |
| [`deploy/db/`](../../deploy/db/docker-compose.yml) | `<project>-postgres-1` | 数据内网 (`PG_NETWORK`) | 仅 `127.0.0.1`（供 SSH 隧道开发） | `256m` / `0.6` / `0` | `pg_isready` |
| [`deploy/api/`](../../deploy/api/docker-compose.yml) | `pokemon-localdex-api` (`localdex-api`) | 数据内网 + `localdex-edge-net` | **无**（仅 `expose: 3030`） | `300m`（`GOMEMLIMIT=210MiB`）/ `0.8` / `0` | 容器内 `curl http://127.0.0.1:3030/api/health` |
| [`deploy/worker/`](../../deploy/worker/docker-compose.yml) | `pokemon-localdex-worker` (`localdex-worker`) | 数据内网 (`DOCKER_NETWORK`) | `127.0.0.1:3031`（供 `worker-ops.sh` 本地探针） | `200m`（`GOMEMLIMIT=140MiB`）/ `0.5` / `0` | 容器内 `curl http://127.0.0.1:3031/healthz` |
| [`deploy/caddy/`](../../deploy/caddy/docker-compose.yml) | `pokemon-localdex-caddy` (`localdex-caddy`) | **仅 `localdex-edge-net`** | `0.0.0.0:443`（TCP，EdgeOne 回源） | `64m` / `0.3` / `-300` | `wget -q --spider http://127.0.0.1:2019/config/` |
| [`deploy/tunnel/`](../../deploy/tunnel/docker-compose.yml) | `pokemon-localdex-tunnel` (`localdex-tunnel`) | **仅 `localdex-edge-net`** | **无**（纯出站隧道） | `96m` / `0.3` / `-500` | `cloudflared tunnel --metrics 127.0.0.1:20241 ready` |

---

## 三、回源鉴权与密钥隔离约束

1. **Caddy 回源鉴权与真实 IP 透传（[`deploy/caddy/Caddyfile`](../../deploy/caddy/Caddyfile)）**：
   - `admin 127.0.0.1:2019` 仅监听容器回环（不映射到宿主机），供容器健康检查与零停机 `caddy reload` 使用。
   - `tls internal` 生成内部自签证书，适用于边缘回源跳过源站证书校验场景；若后续开启源站证书严格校验，可替换为 DNS-01 证书或挂载有效证书文件。
   - 回源鉴权请求头名与密钥均由环境变量配置（`ORIGIN_SECRET_HEADER` 与 `ORIGIN_SECRET`，线上建议使用自定义头名与 256-bit 强随机密钥）；未通过校验的直连请求一律返回 `403`，通过后立即剥离鉴权头并隐藏 `Server` 指纹头。
   - 当存在边缘透传的真实客户端 IP 头（`EO-Connecting-IP`）时，覆写 `X-Forwarded-For` 与 `X-Real-IP` 并剥离 `CF-Connecting-IP` 后传给 Go API；Go API 侧通过 `TRUSTED_PROXIES` 仅信任 Docker 内网代理网段（代码默认不信任任何代理头），双线均从 `X-Forwarded-For` 右起剥离可信内网跳以获取真实客户端 IP，防止伪造头绕过图片代理限流。
2. **CORS 白名单（`deploy/api/.env`）**：
   - `ALLOWED_ORIGINS` 仅列出允许的海外与国内前端主域（`https://pokechampdex.win,https://cn.pokechampdex.win`）。
3. **密钥与环境文件隔离**：
   - 所有线上 `.env` / `.env.*` 仅存于 VPS 磁盘（`chmod 600`），严禁入库；`.github/scripts/sync-vps-deploy.sh` 强制跳过所有 `.env` / `.env.*`（仅同步 `.env.example`）。

---

## 四、CI/CD 与运维工作流全景

### 4.1 GitHub Actions 工作流列表

所有正式发布与 VPS 运维操作均挂载 **`prd-publish`** 审批环境，并通过 `.github/scripts/sync-vps-deploy.sh` 按 SHA-256 增量同步脚本与非敏感配置（无变动跳过上传，不触碰 `.env*`）。

| 工作流 | 触发方式 | 职责 |
| --- | --- | --- |
| [`.github/workflows/frontend.yml`](../../.github/workflows/frontend.yml) | Tag `frontend-v*` / `release-v*` 或手动（可选 `deploy_target: all\|cloudflare\|edgeone`） | 单测 + 单次构建 `web-dist`，经 `.github/scripts/inject-web-runtime-config.mjs` 分别注入后端基址及对应 API 域名 `preconnect`/`dns-prefetch` 标签并并行发布到 Cloudflare Pages 与 EdgeOne Makers |
| [`.github/workflows/api.yml`](../../.github/workflows/api.yml) | Tag `api-v*` / `backend-v*` / `release-v*` 或手动 | Go 测试 + 预编译 `linux/amd64` 镜像推 GHCR + 增量同步并执行 `./deploy/deploy.sh api --tag sha-<7位>` |
| [`.github/workflows/worker.yml`](../../.github/workflows/worker.yml) | Tag `worker-v*` / `backend-v*` / `release-v*` 或手动 | Go 测试 + 预编译 `linux/amd64` 镜像推 GHCR + 增量同步并执行 `./deploy/deploy.sh worker --tag sha-<7位>` |
| [`.github/workflows/rollback.yml`](../../.github/workflows/rollback.yml) | 手动 `workflow_dispatch` | 将 `api` / `worker` / `all` 回滚至指定 GHCR Tag |
| [`.github/workflows/db-ops.yml`](../../.github/workflows/db-ops.yml) | 手动 `workflow_dispatch` | 数据库运维：`list` / `backup` / `restore` / `exec-sql` / `exec-file` / `restart` / `redeploy` |
| [`.github/workflows/worker-trigger.yml`](../../.github/workflows/worker-trigger.yml) | 手动 `workflow_dispatch` | Worker 探针：`status` / 手动 `trigger` 指定定时任务（支持 JSON 覆写参数与 `--wait`） |
| [`.github/workflows/caddy-ops.yml`](../../.github/workflows/caddy-ops.yml) | 手动 `workflow_dispatch` | Caddy 运维：`status` / `logs` / `validate` / `reload`（先校验再热重载）/ `restart` / `redeploy` |
| [`.github/workflows/tunnel-ops.yml`](../../.github/workflows/tunnel-ops.yml) | 手动 `workflow_dispatch` | Tunnel 运维：`status` / `logs` / `restart` / `redeploy`（可选 `--pull` 升级 `cloudflared`） |

### 4.2 必需的 GitHub Secrets & Variables

| 分类 | 名称 | 用途 |
| --- | --- | --- |
| **VPS SSH & GHCR** | `vars.SERVER_HOST` / `vars.SERVER_USER` / `vars.SERVER_PORT` / `vars.SERVER_APP_DIR` / `secrets.SERVER_SSH_KEY` / `secrets.GHCR_PULL_TOKEN` | VPS 部署与运维脚本同步、拉取 GHCR 镜像 |
| **Cloudflare Pages** | `vars.PUBLIC_API_BASE_URL`（`https://api.pokechampdex.win`）/ `vars.CF_PAGES_PROJECT` / `secrets.CLOUDFLARE_API_TOKEN` / `secrets.CLOUDFLARE_ACCOUNT_ID` | 主站静态产物注入与 Pages 发布 |
| **EdgeOne Makers** | `vars.EDGEONE_API_BASE_URL`（`https://api-cn.pokechampdex.win`）/ `vars.EDGEONE_PROJECT_NAME` / 可选 `vars.EDGEONE_SITE`（`global`\|`china`，默认 `global`）/ `secrets.EDGEONE_API_TOKEN` | 国内优化线静态产物注入，CI 先经 `makers login -t ... --site` 锁定站点后再执行 `makers deploy`（兼容站点级与新版 `mkt_` Token） |

---

## 五、无缝切流方案（单网 + 手工 Tunnel → 双网隔离 + 无端口 API）

> 适用场景：VPS 从原先所有容器共用单一网络且 API 绑定宿主机端口的架构，平滑升级至双网络隔离 + API 零宿主机端口 + 全 Compose 托管。
> **核心原理**：
> 1. 新版 `api` 同时接入**原数据网**和**新 `localdex-edge-net`**，因此先更新 `api` 不会断开尚未迁移的旧网关；
> 2. 新 `api` 在 `localdex-edge-net` 上保留 `api` 与 `pokemon-localdex-api` 双别名，Cloudflare Zero Trust 侧指向 `http://api:3030` 的路由无需修改；
> 3. Cloudflare Named Tunnel 天然支持同 Token 多实例双活，新容器名 `pokemon-localdex-tunnel` 与旧手工容器不冲突，可先启新再摘旧，实现 **0 秒中断**。

### 5.1 标准切流步骤

1. **前置核对（VPS 仅需一次）**：
   - 确认 `deploy/api/.env` 中 `ALLOWED_ORIGINS` 包含 `https://pokechampdex.win,https://cn.pokechampdex.win`（`DOCKER_NETWORK` 保持当前数据库所在网络不变）；
   - 确认 `deploy/caddy/.env` 已配置 `ORIGIN_SECRET`（如需自定义私有头名，同步配置 `ORIGIN_SECRET_HEADER` 并与 EdgeOne 规则引擎保持一致）；
   - 创建 `deploy/tunnel/.env`（`chmod 600`），写入 `TUNNEL_TOKEN=<Cloudflare Zero Trust Token>`。
2. **第 1 步 — 升级 API（移除宿主机 3030 端口 + 挂接双网络）**：
   - 推送 `api-v*` Tag 或在 VPS 执行 `./deploy/deploy.sh api`；
   - 脚本自动创建 `localdex-edge-net`，重建 `pokemon-localdex-api`（零宿主机端口，同时在线于数据网与 `localdex-edge-net`），并通过容器内探针验收健康；
   - 验证：`docker inspect -f '{{range $k,$v := .NetworkSettings.Networks}}{{$k}} {{end}}' pokemon-localdex-api` 同时显示数据网与 `localdex-edge-net`，且宿主机 `3030` 无监听；旧网关持续正常。
3. **第 2 步 — 迁移 Caddy 至 `localdex-edge-net`**：
   - 触发 GitHub Workflow **`Caddy Edge Proxy Ops (VPS)`** 选择 `action=redeploy`（或 VPS 执行 `./deploy/caddy-ops.sh redeploy`）；
   - 自动先校验 `Caddyfile` 语法，再将 `pokemon-localdex-caddy` 重建至仅连 `localdex-edge-net` 并等待 `healthy`；
   - 验证：`curl -fsS https://api-cn.pokechampdex.win/api/health` 正常，`docker inspect` 确认 Caddy 仅挂载 `localdex-edge-net`。
4. **第 3 步 — 0 秒无感切换 Cloudflare Tunnel**：
   - **暂不删除旧手工 Tunnel 容器**；
   - 触发 GitHub Workflow **`Cloudflare Tunnel Ops (VPS)`** 选择 `action=redeploy`（建议勾选 `pull_image=true`），或在 VPS 执行 `./deploy/tunnel-ops.sh redeploy --pull`；
   - 等待 `pokemon-localdex-tunnel` 状态变为 `healthy`（新旧双活在线）后，再摘除旧手工容器；
   - 验证：`curl -fsS https://api.pokechampdex.win/api/health` 正常，`docker inspect` 确认 `pokemon-localdex-tunnel` 仅挂载 `localdex-edge-net`。
5. **第 4 步（可选）— 补齐 Worker / DB 日志轮转与安全加固**：
   - 按需分别触发 `worker.yml` 与 `db-ops.yml`（`action=redeploy`）使日志轮转与 `no-new-privileges` 全栈生效。

### 5.2 快速验证与回滚参考

- **全栈健康与网络隔离验收（VPS）**：
  ```bash
  docker ps --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}'
  docker network inspect localdex-edge-net --format '{{range .Containers}}{{.Name}} {{end}}'
  # 预期仅包含：pokemon-localdex-api pokemon-localdex-caddy pokemon-localdex-tunnel
  ```
- **日常 Caddy 配置热更新（零停机）**：修改仓库 `deploy/caddy/Caddyfile` 合入后，运行 `caddy-ops.yml` 选择 `action=reload`（先校验语法，通过后热重载）。
- **图片缓存双线预热（可选运维）**：全量新图入库或清理边缘缓存后，可执行 `node scripts/warm-image-cache.mjs` 按低并发顺序预热 `api.pokechampdex.win` 与 `api-cn.pokechampdex.win`（携带对应站点 `Origin` 头，同步填充 VPS 磁盘缓存与双线 CDN 边缘缓存；支持 `--dry-run`、`--concurrency`、`--no-forms`、`--shiny`、`--limit`）。
- **单服务紧急回滚**：
  - API / Worker：运行 `rollback.yml` 指定 `sha-<7位>` 或历史版本 Tag；
  - Caddy：回退 `Caddyfile` 后运行 `caddy-ops.yml`（`reload` 或 `redeploy`）；
  - Tunnel：在 `deploy/tunnel/.env` 锁定 `TUNNEL_IMAGE_TAG=<旧版本>` 后运行 `tunnel-ops.yml`（`redeploy`）。
