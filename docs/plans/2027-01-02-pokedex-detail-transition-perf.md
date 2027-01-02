# 技术方案：优化图鉴页点击进入详情的过渡动画流畅度

- **日期**：2027-01-02
- **状态**：已实施
- **涉及模块**：`frontend/web/src/styles/pokedex.css`、`frontend/web/src/pages/PokedexPage.tsx`、`frontend/web/src/components/pokedex/{PokedexCardList.tsx,PokedexDetailPanel.tsx,StatsTab.tsx}`、`frontend/web/src/hooks/{usePokedexDetailLoader.ts,usePokedexNavigation.ts,usePokemonTheme.ts}`
- **依赖 / 接口影响**：纯 Web 前端渲染与动效优化，不修改后端 API、数据库 Schema、共享类型契约或微信小程序。已核对 [`docs/backlog/INDEX.md`](../backlog/INDEX.md)，无冲突存量条目。

---

## 一、目标与问题根因

### 目标
让图鉴页在**首次点击进入详情**、**详情打开状态下切换宝可梦**以及**关闭详情返回网格**三个核心交互中达到稳定 60fps、无布局抖动、无闪烁与无延迟跳滚的顺滑体验。

### 已定位的 4 项叠加根因
1. **逐帧全局重排（Reflow）+ 大量毛玻璃重绘**：
   - `.dex-list-panel` 对非合成属性 `flex` 与 `max-width` 做 `0.45s` 过渡，同时 `.dex-list`、`.dex-item`（含 `backdrop-filter: blur(8px)`）及 `.dex-item-img` 对 `padding`/`gap`/`border-radius`/`width`/`height` 做 `0.35s` 过渡。
   - 在 `543aa1e` 移除卡片 `<motion.button layout>` 且 `7710ef6` 将 `PAGE_SIZE` 增至 `54` 后，点击瞬间网格直接离散切为单列，随后 450ms 内**每一帧**都会重排全部 54+ 张毛玻璃卡片，并把右侧 `.dex-detail-panel`（`flex: 1 1 0%`）从 ~0px 逐帧挤宽，迫使整套 Bento 详情页（SVG 排名图、种族值条、招式表）在播入场动画的同时逐帧重排。
2. **首次点击两段式挂载与重包阻塞**：
   - `PokedexPage.tsx` 通过 `useEffect` 在点击**之后**才 `setDetailPanelMounted(true)`，首帧左侧先收缩、右侧缺席，多出一拍延迟和整页重渲染。
   - 懒加载 `<Suspense fallback>` 渲染裸 `<PokedexDetailSkeleton />`，缺少 `.dex-detail-panel` 弹性/sticky 容器；且 `StatsTab.tsx` 静态导入了默认关闭的 `SpeedTierPanel`（连带 `useSpeedTierPool` + `speedTierModel` 共 ~1,700 行），拉大了详情首包解析耗时。
3. **点击后 0–400ms 多次连带重渲染与首帧错态闪烁**：
   - `PokedexCardList` 未做 `React.memo`，点击后详情加载/使用率加载/表单形态更新等 5–6 次状态变化会反复重渲染全部 54+ 张卡片。
   - `usePokedexDetailLoader` 在 `useEffect` 内才 `setDetailLoading(true)`，导致首击第 1 帧出现 `detail === null && !detailLoading`，闪过一次「暂无宝可梦详情数据」占位态再切骨架屏。
   - `usePokemonTheme` 在立绘 `onLoad` 回调里同步执行 Canvas 绘制与像素采样，在动画或立绘解码同帧抢占主线程。
4. **380ms 强制跳滚打断收尾**：
   - `usePokedexNavigation` 在进入/退出分栏 `380ms` 后调用 `scrollIntoView({ behavior: "instant" })`，与 `450ms` 过渡冲突，既触发同步回流又产生突兀跳屏。

---

## 二、方案对比与选型

| 维度 | 方案 A（推荐）：一次性定宽 + 纯 GPU 合成动效 + 渲染瘦身 | 方案 B：恢复 54+ 卡片 `<motion.button layout>` |
| --- | --- | --- |
| **每帧布局开销** | **0 次逐帧 Reflow**（仅点击首帧 1 次 Layout，后续全由 GPU `transform`/`opacity` 合成） | 每帧全量 FLIP 投影计算 + 每次滚动加载多页（108/162 张）均触发全量 `getBoundingClientRect()` 测量 |
| **右侧详情重排** | 彻底消除（首帧即获最终宽度，Bento 与 SVG 不再逐帧挤压） | 无法解决左侧 `flex` 过渡挤压右侧详情的问题 |
| **视觉观感** | 左右双栏同步轻量滑入/淡现（左列表微移归位 + 右工作台平滑浮入），干脆利落，支持 `prefers-reduced-motion` | 卡片跨列飞行但易因网格宽高比突变产生缩放拉伸与文字模糊，多页加载后仍易掉帧 |
| **维护复杂度** | 低，改动集中在图鉴页 CSS 与局部组件边界 | 中，需处理 `LayoutGroup`、比例失真修正与大数据量降级 |

**结论**：采用 **方案 A**。

---

## 三、详细改动设计

### 3.1 CSS 零逐帧重排与纯合成动效（`frontend/web/src/styles/pokedex.css`）
1. **移除非合成布局属性过渡**：
   - `.dex-list-panel`：移除 `transition: flex ..., max-width ...`，点击后首帧直接确定 `280px`（`≥1600px` 为 `clamp(320px, 20vw, 360px)`），让右侧 `.dex-detail-panel` 首帧即处于最终宽度。
   - `.dex-list`：移除 `transition: gap ..., padding ...`。
   - `.dex-item`：移除 `padding`、`gap`、`border-radius` 过渡，仅保留低成本交互态过渡（`transform`、`background-color`、`border-color`、`box-shadow`）。
   - `.dex-item-img`：移除 `width`、`height`、`border-radius` 过渡，保留 `background-color` 与图片 hover `transform`。
2. **视口外卡片渲染裁剪（`content-visibility: auto`）**：
   - 为 `.dex-item` 增加 `content-visibility: auto; contain-intrinsic-size: auto 192px;`；紧凑态 `.dex-item-compact` 设为 `contain-intrinsic-size: auto 68px;`（宽屏 `≥1600px` 对应微调），让视口外几十张卡片跳过 Layout/Paint 与 `backdrop-filter` 合成，同时不影响视口内卡片悬停阴影与点击交互。
3. **左侧紧凑列表纯 GPU 合成入场动画**：
   - 为 `.dex-body` 补充 `position: relative;`（供详情退出时 `popLayout` 精确定位）。
   - 新增 `@keyframes dex-list-split-enter`（`from { opacity: 0.78; transform: translateX(-12px); } to { opacity: 1; transform: translateX(0); }`），挂在 `.dex-list-panel-narrow` 上（`220ms cubic-bezier(0.22, 1, 0.36, 1)`，结束后 `transform` 归零不留层叠副作用），与右侧详情入场形成左右呼应。
   - 补充 `@media (prefers-reduced-motion: reduce)` 关闭入场位移动画。

### 3.2 详情面板入场/退场与首击懒加载优化
1. **`PokedexPage.tsx`**：
   - **消除首击延迟一帧**：将渲染条件从 `detailPanelMounted && (...)` 改为 `(detailPanelMounted || hasSelection) && (...)`（保留 `useEffect` 在 `hasSelection` 首次为真时置 `detailPanelMounted = true`，确保关闭时仍可播放退出动画）。
   - **修复 Suspense 占位布局**：桌面端 `<Suspense>` 的 `fallback` 包上 `<div className="dex-detail-panel"><PokedexDetailSkeleton hasSeason={Boolean(championsSeasonId)} delayMs={0} /></div>`，保证即便极速点击触发挂起，骨架屏仍稳占右侧 `flex: 1 1 0%; position: sticky;` 槽位。
   - **指针悬停预热 chunk**：将 `loadPokedexDetailPanel` 包成幂等 `preloadPokedexDetailPanel()`，除现有首屏加载完成后的 `requestIdleCallback` 预加载外，在列表容器（`.dex-list-panel`）的 `onPointerEnter` / `onFocusCapture` 上一次性触发预加载，利用点击前 100–300ms 悬停窗口提前完成下载与解析。
2. **`PokedexDetailPanel.tsx`**：
   - 入场/退场动画调优为干脆的纯合成过渡：`initial={{ opacity: 0, x: 18, scale: 0.99 }}` → `animate={{ opacity: 1, x: 0, scale: 1 }}`（`duration: 0.24, ease: [0.22, 1, 0.36, 1]`），`exit={{ opacity: 0, x: 12, scale: 0.99 }}`（`duration: 0.14`）。
   - 桌面端 `<AnimatePresence mode="popLayout">` 替换 `mode="wait"`，并在 `exit` 目标附带 `pointerEvents: "none"`，确保关闭详情时退出面板立即脱离 flex 占位且在 140ms 淡出期间不拦截下方网格卡片点击（移动端 `hideClose` 在 `MobileDetailShell` 内直接切页，不受影响）。
3. **`StatsTab.tsx` 拆分 `SpeedTierPanel` 按需懒加载**：
   - 将默认关闭的 `SpeedTierPanel`（连带 `useSpeedTierPool` + `speedTierModel` ~1,700 行）改为 `React.lazy(() => import("./SpeedTierPanel"))` + 轻量加载占位，同时在「速度对比」按钮 `onPointerEnter` / `onFocus` 时提前 `preloadSpeedTierPanel()`，保留 `import type { SpeedTuneApplyPayload }` 纯类型导出不影响外部调用。

### 3.3 消除动画窗内的冗余重渲染与主线程阻塞
1. **`PokedexCardList.tsx`**：
   - 使用 `React.memo` 包装默认导出，阻断 `PokedexPage` 在详情/使用率/滚动状态变化时对 54+ 张卡片的无效重渲染。
2. **`usePokedexDetailLoader.ts`**：
   - 跟踪 `settledSlug`（当前已落定或出错的 slug），对外暴露 `detailLoading: detailLoading || (Boolean(selectedSlug) && settledSlug !== selectedSlug && !detailError)`，消除点击第 1 帧先闪「暂无宝可梦详情数据」再切骨架屏的双重渲染与闪烁。
3. **`usePokemonTheme.ts`**：
   - 未命中 `artworkThemeCache` 时，将 `handleArtworkReady` 中的 Canvas 取色 `extractThemeFromImageElement` 调度至 `requestIdleCallback`（`timeout: 260`，不支持时退化 `setTimeout(..., 0)`），并在 `activeKeyRef` 变更或组件卸载时取消未执行任务，避免立绘加载瞬间阻塞动画主线程；命中缓存时保持 0ms 同步返回。

### 3.4 修正分栏切换后的滚动定位时机（`usePokedexNavigation.ts`）
- 移除进入/退出分栏时写死的 `380ms` `setTimeout`（原用于迁就 `450ms` `flex` 过渡）。
- 改为在 `requestAnimationFrame`（commit 后下一帧、新布局几何已确立）中执行 `scrollIntoView`：
  - 进入分栏：先判断目标卡片是否在当前视口内，仅当目标不在可见区或需要对齐时执行 `scrollIntoView({ block: "nearest", behavior: "instant" })`（或 `block: "center"` 保持稳定视线，避免把刚点过的上方卡片硬顶到页面最顶端引起额外跳动）；
  - 退出分栏：在 `requestAnimationFrame` 恢复到原选中卡片（`block: "center", behavior: "instant"`）。
  - 跨页深链/队友跳转的偏移定位（`didNavigateRef` 分支）同样从 `400ms` 改为 `requestAnimationFrame`，并保留清理回调防泄漏。

---

## 四、兼容性与边界核查

- **宽屏（`≥1600px`）与常规桌面（`901px–1599px`）**：`.dex-list-panel-narrow` 宽度规则保持不变，`contain-intrinsic-size` 按对应卡片高度设置，避免滚动条跳动。
- **窄屏 / 移动端（`≤900px`）**：`PokedexPage` 走 `MobileDetailShell` 分支，`<Suspense fallback>` 保持 `<PokedexDetailSkeleton />`（无需 `.dex-detail-panel` sticky），且关闭后 `MobileDetailShell` 直接卸载，不受桌面端 `popLayout` 影响。
- **可访问性与减弱动态偏好**：`@media (prefers-reduced-motion: reduce)` 下自动禁用列表位移动画；不改变键盘焦点、ARIA 属性与点击行为。
- **公共方法登记**：仅涉及内部实现优化，不新增或修改跨模块公共方法签名，无需改动 `docs/rules/shared.md`（若实施中抽出通用工具再同步补录）。

---

## 五、验证计划

1. **静态检查与构建**：
   - `make build-web && make test-web`（TypeScript 类型检查、单测、Vite 分包产物确认 `SpeedTierPanel` 已独立拆 chunk）。
2. **真实浏览器核验**（覆盖桌面 `1440px` / 宽屏 `1920px` / 窄屏 `≤900px` 四态）：
   - 冷启动首次点击宝可梦：无「暂无数据」闪烁、无两段式跳变、左右双栏平滑到位；
   - 连续快速切换多只宝可梦（含带 Mega/道具自动切形态的宝可梦）：右侧流畅更新，左侧卡片不抖动；
   - 滚动加载多页（108+ 张）后点击与关闭：无卡顿、关闭后网格平滑恢复且滚动位置准确；
   - 点击「速度对比」：按需加载并正常展开 `SpeedTierPanel`；
   - 窄屏（`≤900px`）：`MobileDetailShell` 开关与侧滑列表正常，无布局裁切。
