# Pokemon LocalDex 文档中心

> 本文档目录将项目知识明确划分为 **架构参考（`architecture/`）**、**开发规则（`rules/`）**、**技术方案留痕（`plans/`）**、**待办与路线图（`backlog/`）** 与 **历史归档（`archive/`）** 五个正交板块，便于人类开发者与 AI Agent 按任务精准定位唯一权威来源（SSOT）。

---

## 一、AI Agent 快速阅读路由

> 执行任何非平凡改动前，先读根目录 [`AGENTS.md`](../AGENTS.md)（含接口文档同步、backlog 核对与公共方法先查再写），再按任务类型加载下方对应文档（**不要阅读 `archive/` 下的历史文档作为当前规范**）：

| 任务类型 | 必读文档 | 代码权威落点 |
| --- | --- | --- |
| **首次了解项目 / 架构调整 / 部署与网络改动** | [`architecture/overview.md`](./architecture/overview.md), [`architecture/deployment.md`](./architecture/deployment.md) | `Makefile`, `docker-compose.yml`, `deploy/`, `.github/` |
| **修改数据库 Schema / Store 查询** | [`architecture/database.md`](./architecture/database.md), [`rules/dev-guidelines.md`](./rules/dev-guidelines.md) | `backend/schema/`, `backend/internal/store/` |
| **新增 / 修改 HTTP API 或图片代理** | [`architecture/api.md`](./architecture/api.md), [`rules/dev-guidelines.md`](./rules/dev-guidelines.md) | `backend/internal/api/` |
| **新增 / 修改 Worker 定时任务或探针** | [`architecture/worker.md`](./architecture/worker.md) | `backend/cmd/worker/`、`backend/internal/worker/`、`backend/internal/scheduler/`、`backend/internal/source/` |
| **修改伤害计算引擎 / Smogon Bundle** | [`architecture/overview.md`](./architecture/overview.md), [`rules/dev-guidelines.md`](./rules/dev-guidelines.md) | `backend/internal/battle/`, `scripts/build-smogon-bundle.mjs` |
| **数据源解析 / 形态规则 / 原子同步** | [`architecture/worker.md`](./architecture/worker.md), [`architecture/database.md`](./architecture/database.md) | `backend/internal/source/`, `backend/internal/service/sync_*.go`, `backend/internal/store/` |
| **Web 前端页面 / 公共组件 / 样式** | [`rules/dev-guidelines.md`](./rules/dev-guidelines.md), [`architecture/api.md`](./architecture/api.md) | `frontend/web/`, `frontend/shared-types/` |
| **微信小程序开发 / 视觉设计** | [`rules/dev-guidelines.md`](./rules/dev-guidelines.md), [`.claude/mvp/design-guide.md`](../.claude/mvp/design-guide.md) | `frontend/miniprogram/` |
| **认领 Bug 修复 / 新功能 / 技术债** | [`backlog/INDEX.md`](./backlog/INDEX.md) | 按任务条目中的「涉及路径」定位 |

---

## 二、文档全量目录

### 1. 架构与技术参考（`docs/architecture/`）

描述系统“**现在是如何构建与运行的**”：

| 文档 | 内容摘要 |
| --- | --- |
| [`architecture/overview.md`](./architecture/overview.md) | 项目定位、目录结构、七层架构、数据流、环境变量与生产部署总览（双线 CDN + VPS 双网络隔离） |
| [`architecture/deployment.md`](./architecture/deployment.md) | **网络与生产部署权威手册**：双线全链路拓扑（Cloudflare Pages + EdgeOne Makers）、VPS 双网络隔离、5 容器资源与安全基线、CI/CD 工作流矩阵与 0 秒中断无缝切流手册 |
| [`architecture/database.md`](./architecture/database.md) | 全部 34 张表结构分组、ER 关系、形态优先 & `(generation, game_version_code)` 快照模型与表/列注释 |
| [`architecture/api.md`](./architecture/api.md) | HTTP API 接口约定：通用信封、每个端点的请求参数与响应字段（图鉴/招式/特性/道具/场地/Champions/伤害计算/搜索/名称解析/图片代理） |
| [`architecture/worker.md`](./architecture/worker.md) | Worker 接口约定：`/healthz` `/status` `POST /trigger`、`jobs.json`、8 个单实体原子同步任务、`dex-sync-pipeline` 及 `champions-*` / `usage-sync` 的参数和执行结果 |

### 2. 开发规则与工程约束（`docs/rules/`）

描述开发过程“**必须遵守什么规则**”：

| 文档 | 内容摘要 |
| --- | --- |
| [`../AGENTS.md`](../AGENTS.md) | **AI Agent 入口规则**：硬性红线、任务路由、API/定时任务文档同步、新需求先对 backlog、公共方法先查再写、常用命令与验证策略 |
| [`rules/dev-guidelines.md`](./rules/dev-guidelines.md) | **完整工程开发规范**：依赖版本锁定、形态优先与 ID 优先、Schema 变更 5 步链路、单表 SQL 规范、Battle/Web/小程序/爬虫细则与发布检查清单 |
| [`rules/shared.md`](./rules/shared.md) | **公共方法登记**：实现前先查；新增跨调用方复用的通用方法时同一改动内补一行 |
| [`../.claude/mvp/design-guide.md`](../.claude/mvp/design-guide.md) | **小程序 UI 设计指南**：色彩体系、圆角、毛玻璃规范、TabBar 与各页面规格 |

### 3. 技术方案留痕（`docs/plans/`）

描述每次功能开发、Bug 修复与架构重构“**为什么这样设计、改了什么、如何验证**”：

- 统一按 `docs/plans/YYYY-MM-DD-<topic-slug>.md` 命名，在编码前随方案确认一并落盘，并在设计调整或实施完成后同步更新状态，便于自查与追溯（规则见 [`AGENTS.md`](../AGENTS.md) 第三节第 0 条）。
- 注意：已实施方案仅用于历史决策追溯；系统当前态架构仍以 `docs/architecture/` 为唯一权威来源。

### 4. 待办事项与演进路线（`docs/backlog/`）

描述项目“**接下来要做什么**”：

| 文档 | 内容摘要 |
| --- | --- |
| [`backlog/INDEX.md`](./backlog/INDEX.md) | **统一结构化待办总表（推荐入口）**：按 `BUG-*` / `FEAT-*` / `DATA-*` / `ARCH-*` 统一编号，汇总优先级、状态、涉及路径与验证命令 |
| [`backlog/review-db-and-logic.md`](./backlog/review-db-and-logic.md) | 2026-12-08 数据库与代码逻辑深度审查记录（含 P0 已修复项及 P1/P2 详细根因分析与实库证据） |
| [`backlog/feature-roadmap.md`](./backlog/feature-roadmap.md) | 对战玩家功能规划（第一批已完成，第二批/第三批需求背景与设计细节） |
| [`backlog/effects-extraction-plan.md`](./backlog/effects-extraction-plan.md) | 战斗与场地效果 6 张表的自动化提取演进方案（规则优先 + AI Structured Output 兜底） |
| [`backlog/wechat-mp-integration-plan.md`](./backlog/wechat-mp-integration-plan.md) | 微信公众号打通与日更专栏调研方案（个人号权限边界、快照表、带图日报流水线、资讯合刊与聊天咨询） |

### 5. 历史归档（`docs/archive/`）

> **⚠️ 仅供历史背景追溯，不可作为当前实现或开发约束依据。**

| 文档 | 归档原因 |
| --- | --- |
| [`archive/optimization-plan-legacy.md`](./archive/optimization-plan-legacy.md) | 基于已移除的 Hono / Drizzle / Cloudflare / Python 爬虫旧架构的优化清单；已完成或已作废，仅剩 4 项通用优化已迁入 `backlog/INDEX.md` |
| [`archive/ko-calculator-legacy.md`](./archive/ko-calculator-legacy.md) | 早期基于 Pikalytics + `meta_*` 表的 KO 计算器草案；实际已基于 pokechamdb + `champions_usage_*` + DamagePage Tab 落地，剩余增强项已并入 `backlog/feature-roadmap.md` |
| [`archive/crawler-legacy.md`](./archive/crawler-legacy.md) | 历史一次性 Go 爬虫 CLI（`cmd/crawler`）与 `internal/crawler` 四层文档；已在 `DATA-06` 改造中彻底废弃并移除，数据同步统一收敛至 Worker 定时/手动任务与 `internal/source` + `internal/service` 原子同步服务 |

---

## 三、文档维护约定

1. **架构变更**：同步更新 `docs/architecture/` 对应文档；若影响硬性约束或命令，同步更新 `AGENTS.md`。
2. **API、定时任务与部署架构**：新增或修改对外约定、网络拓扑、网关规则或 CI/CD 工作流时，同一改动内更新 [`architecture/api.md`](./architecture/api.md)、[`architecture/worker.md`](./architecture/worker.md) 或 [`architecture/deployment.md`](./architecture/deployment.md)。执行细则见 [`AGENTS.md`](../AGENTS.md) 第三节第 7 条。
3. **任务推进（待办闭环）**：新需求前先核对 `docs/backlog/`（一致条目一并完成并勾选，相似条目先询问）；收尾时将遗留未完成项、约定后续事项或新发现问题登记回 `INDEX.md`（部分完成则更新原条目），形成闭环。细则见 [`AGENTS.md`](../AGENTS.md) 第三节第 7 条。
4. **公共方法**：实现前先查 [`rules/shared.md`](./rules/shared.md)。新增跨调用方复用的通用方法时，同一改动内登记。细则见 [`AGENTS.md`](../AGENTS.md) 第三节第 8 条。
5. **禁止跨文档重复拷贝长规范**：硬性红线写在 `AGENTS.md`，细则写在 `docs/rules/dev-guidelines.md`，架构事实写在 `docs/architecture/`，通过链接互指而非复制粘贴。
