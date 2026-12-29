import { useState, useEffect, useCallback, useMemo, useRef } from "react";
import { unifiedApi } from "../utils/api.js";
import { useInfiniteApi } from "../hooks/useInfiniteApi.js";
import {
  CATEGORY_OPTIONS,
  GENERATION_OPTIONS,
  TYPE_COLORS,
  TYPE_OPTIONS,
} from "@pokemon-localdex/store-types/constants";
import { typeIconSrc, categoryIconSrc } from "../utils/iconPaths.js";
import { formatGenerationLabel, parseExpandParam } from "../utils/helpers.js";
import { clearLocationSearch } from "../utils/router.ts";
import { CatalogListSkeleton } from "../components/Skeleton.tsx";
import CustomSelect from "../components/CustomSelect.jsx";
import PageSearchInput from "../components/PageSearchInput.tsx";
import MoveDetailContent from "../components/catalog/MoveDetailContent.jsx";
import CatalogMobileList from "../components/catalog/CatalogMobileList.jsx";
import MobileDetailShell from "../components/layout/MobileDetailShell.tsx";
import { useIsNarrow } from "../hooks/useIsNarrow.ts";
import { useDelayedLoading } from "../hooks/useDelayedLoading.ts";

/* ── 属性 Chip（图标 + 文字合并） ── */
function TypeIconChip({ type }) {
  if (!type) return null;
  return (
    <span className={`type-chip type-${type} mv-icon-chip`}>
      <img className="mv-chip-icon" src={typeIconSrc(type)} alt="" />
      {type}
    </span>
  );
}

/* ── 分类 Chip（图标 + 文字合并，兼顾语义色与 WCAG 对比度） ── */
const MOVE_CATEGORY_CHIP_STYLES = {
  物理: { bg: "#C83219", text: "#FFFFFF" },
  特殊: { bg: "#1E5BB8", text: "#FFFFFF" },
  变化: { bg: "#5B6472", text: "#FFFFFF" },
};

function CategoryChip({ category }) {
  if (!category) return <span>—</span>;
  const style = MOVE_CATEGORY_CHIP_STYLES[category] || { bg: "#5B6472", text: "#FFFFFF" };
  return (
    <span className="mv-cat-chip" style={{ background: style.bg, color: style.text }}>
      <img className="mv-chip-icon" src={categoryIconSrc(category)} alt="" />
      {category}
    </span>
  );
}

const PAGE_SIZE = 50;

export default function MovesPage() {
  const [query, setQuery] = useState("");
  const [type, setType] = useState("");
  const [category, setCategory] = useState("");
  const [generation, setGeneration] = useState("");
  const [expanded, setExpanded] = useState(null);
  const [detailCache, setDetailCache] = useState({});
  const [detailErrors, setDetailErrors] = useState({});
  const detailRequestsRef = useRef(new Set());
  const mountedRef = useRef(true);
  const isNarrow = useIsNarrow();

  const typeSelectOptions = useMemo(() => ([
    { value: "", label: "全部属性" },
    ...TYPE_OPTIONS.map((t) => ({ value: t.nameZh, label: t.nameZh })),
  ]), []);

  const categorySelectOptions = useMemo(() => ([
    { value: "", label: "全部分类" },
    ...CATEGORY_OPTIONS.map((c) => ({ value: c.nameZh, label: c.nameZh })),
  ]), []);

  const generationSelectOptions = useMemo(() => ([
    { value: "", label: "全部世代" },
    ...GENERATION_OPTIONS.map((g) => ({ value: String(g), label: formatGenerationLabel(g) })),
  ]), []);

  const hasActiveFilters = Boolean(query || type || category || generation);

  const handleResetFilters = useCallback(() => {
    setQuery("");
    setType("");
    setCategory("");
    setGeneration("");
  }, []);

  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);

  // 解析 URL 中的 expand 目标（如 /moves?expand=123）
  const expandTargetRef = useRef(parseExpandParam());
  // 起始 offset：仅在存在 expand 目标时暂置 null 等待 position 定位，常规访问直接从 0 启动以命中同步缓存
  const [initialOffset, setInitialOffset] = useState(() => (expandTargetRef.current ? null : 0));
  const didExpandRef = useRef(false); // 是否已完成首次定位展开

  // Reset expanded when filters change
  useEffect(() => { setExpanded(null); }, [query, type, category, generation]);

  // 构建分页请求路径（所有筛选条件都由服务端处理）
  const movesPath = useMemo(() => {
    const params = new URLSearchParams();
    if (query) params.set("q", query);
    if (type) params.set("type", type);
    if (category) params.set("category", category);
    if (generation) params.set("generation", generation);
    const qs = params.toString();
    return qs ? `/moves?${qs}` : "/moves";
  }, [query, type, category, generation]);

  // 先确定起始 offset：有 expand 目标 → 请求 position 接口；否则从 0 开始。
  useEffect(() => {
    const expandId = expandTargetRef.current;
    if (!expandId) {
      setInitialOffset(0);
      return;
    }
    let cancelled = false;
    const params = new URLSearchParams();
    if (query) params.set("q", query);
    if (type) params.set("type", type);
    if (category) params.set("category", category);
    if (generation) params.set("generation", generation);
    const qs = params.toString();
    const url = `/moves/${expandId}/position${qs ? `?${qs}` : ""}`;
    unifiedApi(url)
      .then((r) => {
        if (cancelled) return;
        const pos = r?.data?.position ?? 0;
        // 让目标出现在首屏中部偏上：直接往前取半页，不对齐边界，确保目标一定在加载范围内
        const start = Math.max(0, pos - Math.floor(PAGE_SIZE / 2));
        setInitialOffset(start);
      })
      .catch(() => {
        if (cancelled) return;
        // position 查询失败（目标不在当前筛选结果中），退回从头加载
        expandTargetRef.current = null;
        setInitialOffset(0);
      });
    return () => { cancelled = true; };
  }, [query, type, category, generation]);

  const {
    data: moves,
    loading,
    isRefreshing,
    hasMore,
    hasPrev,
    sentinelRef,
    topSentinelRef,
  } = useInfiniteApi(movesPath, { pageSize: PAGE_SIZE, initialOffset });
  const showRefreshPill = useDelayedLoading(isRefreshing, 150);

  const loadMoveDetail = useCallback((id) => {
    if (detailCache[id] || detailRequestsRef.current.has(id)) return;
    detailRequestsRef.current.add(id);
    setDetailErrors((prev) => {
      if (!prev[id]) return prev;
      const next = { ...prev };
      delete next[id];
      return next;
    });
    unifiedApi(`/moves/${id}`)
      .then((r) => {
        if (!mountedRef.current) return;
        setDetailCache((prev) => ({ ...prev, [id]: r.data }));
      })
      .catch((err) => {
        detailRequestsRef.current.delete(id);
        if (!mountedRef.current) return;
        setDetailErrors((prev) => ({
          ...prev,
          [id]: err instanceof Error ? err.message : "请求失败",
        }));
      });
  }, [detailCache]);

  // 首屏数据加载完成后，定位并展开 expand 目标（只执行一次）
  useEffect(() => {
    const expandId = expandTargetRef.current;
    if (!expandId || didExpandRef.current) return;
    if (loading || moves.length === 0) return;

    const target = moves.find((m) => String(m.id) === expandId);
    if (target) {
      didExpandRef.current = true;
      expandTargetRef.current = null;
      setExpanded(target.id);
      loadMoveDetail(target.id);
      requestAnimationFrame(() => {
        const el = document.querySelector(`[data-move-id="${target.id}"]`);
        if (el) el.scrollIntoView({ block: "center", behavior: "instant" });
      });
      // 清理 URL 中的 expand 参数
      clearLocationSearch();
    }
  }, [moves, loading, loadMoveDetail]);

  // 宝可梦区域展开状态（独立于招式详情的展开）
  const [pokemonExpanded, setPokemonExpanded] = useState({});

  const toggleExpand = useCallback((id) => {
    if (!isNarrow && expanded === id) {
      setExpanded(null);
      return;
    }
    setExpanded(id);
    loadMoveDetail(id);
  }, [expanded, loadMoveDetail, isNarrow]);

  const togglePokemonSection = useCallback((id) => {
    setPokemonExpanded((prev) => ({ ...prev, [id]: !prev[id] }));
  }, []);

  const isInitialLoading = initialOffset === null || (loading && moves.length === 0);
  const expandedMove = moves.find((m) => m.id === expanded) || null;

  if (isNarrow && expanded != null) {
    return (
      <MobileDetailShell
        title={expandedMove?.nameZh || "招式详情"}
        subtitle={expandedMove?.number ? `#${String(expandedMove.number).padStart(3, "0")}` : undefined}
        onClose={() => setExpanded(null)}
        listTitle="招式列表"
        listContent={(
          <CatalogMobileList
            items={moves}
            selectedId={expanded}
            onSelect={toggleExpand}
            renderItem={(move) => (
              <>
                <strong>{move.nameZh}</strong>
                <span> {move.type || ""} {move.power != null ? `· ${move.power}` : ""}</span>
              </>
            )}
          />
        )}
      >
        <div className="panel catalog-mobile-detail">
          <MoveDetailContent
            detail={detailCache[expanded]}
            error={detailErrors[expanded]}
            onRetry={() => loadMoveDetail(expanded)}
            moveId={expanded}
            pokemonExpanded={!!pokemonExpanded[expanded]}
            onTogglePokemon={togglePokemonSection}
          />
        </div>
      </MobileDetailShell>
    );
  }

  return (
    <section className="mv-page catalog-page">
      <div className="catalog-hero">
        <div className="catalog-hero-top">
          <div className="catalog-title-group">
            <h2 className="catalog-title">招式资料</h2>
            <span className="catalog-count-pill">已加载 {moves.length}</span>
          </div>
          <span className="catalog-subtitle">
            按编号排序 · 点击条目展开查看效果、世代变更与可习得宝可梦
          </span>
        </div>

        <div className="catalog-control-bar">
          <PageSearchInput
            className="catalog-search-input"
            value={query}
            onChange={setQuery}
            placeholder="搜索招式名（中 / 英 / 日）…"
          />

          <div className="catalog-inline-filters">
            <CustomSelect
              className={`catalog-filter-select${type ? " is-active" : ""}`}
              value={type}
              options={typeSelectOptions}
              onChange={setType}
            />
            <CustomSelect
              className={`catalog-filter-select${category ? " is-active" : ""}`}
              value={category}
              options={categorySelectOptions}
              onChange={setCategory}
            />
            <CustomSelect
              className={`catalog-filter-select${generation ? " is-active" : ""}`}
              value={generation}
              options={generationSelectOptions}
              onChange={setGeneration}
            />
            {hasActiveFilters && (
              <button
                type="button"
                className="catalog-reset-btn"
                onClick={handleResetFilters}
              >
                清空
              </button>
            )}
          </div>
        </div>
      </div>

      <div className={`panel mv-panel catalog-list-surface shared-refresh-wrap${isRefreshing ? " is-refreshing" : ""}`}>
        {showRefreshPill && (
          <div className="shared-refresh-pill" role="status" aria-live="polite">
            <span className="pulse-dot" />
            <span>更新招式列表…</span>
          </div>
        )}
        {/* ── 表头 ── */}
        <div className="mv-list-head">
          <span className="mv-col-no">#</span>
          <span className="mv-col-name">招式</span>
          <span className="mv-col-type">属性</span>
          <span className="mv-col-cat">分类</span>
          <span className="mv-col-pow">威力</span>
          <span className="mv-col-acc">命中</span>
          <span className="mv-col-pp">PP</span>
          <span className="mv-col-arrow" />
        </div>

        {isInitialLoading && <CatalogListSkeleton variant="moves" />}

        {!isInitialLoading && moves.length === 0 && (
          <div className="mv-empty">没有找到匹配的招式。</div>
        )}

        {hasPrev && (
          <div className="mv-load-more mv-load-prev" ref={topSentinelRef}>
            <div className="pulse-dot" />
          </div>
        )}

        <div className="mv-list shared-refresh-body">
          {moves.map((move) => {
            const isExpanded = expanded === move.id;
            const detail = detailCache[move.id];
            const accentColor = move.type ? TYPE_COLORS[move.type] : undefined;
            return (
              <div
                key={move.id}
                data-move-id={move.id}
                className={`mv-row-item${isExpanded ? " mv-row-expanded" : ""}`}
                style={accentColor ? { "--mv-accent": accentColor } : undefined}
              >
                <button
                  type="button"
                  className="mv-row-header"
                  aria-expanded={isExpanded}
                  onClick={() => toggleExpand(move.id)}
                >
                  <span className="mv-row-number">
                    {move.number ? String(move.number).padStart(3, "0") : "—"}
                  </span>

                  <span className="mv-row-main">
                    <span className="mv-row-name">{move.nameZh}</span>
                    {move.description && (
                      <span className="mv-row-desc">{move.description}</span>
                    )}
                  </span>

                  <span className="mv-row-type">
                    {move.type ? <TypeIconChip type={move.type} /> : "—"}
                  </span>
                  <span className="mv-row-cat">
                    <CategoryChip category={move.category} />
                  </span>
                  <span className="mv-row-stat mv-row-pow" data-label="威力">
                    {move.power ?? "—"}
                  </span>
                  <span className="mv-row-stat mv-row-acc" data-label="命中">
                    {move.accuracy != null ? `${move.accuracy}` : "—"}
                  </span>
                  <span className="mv-row-stat mv-row-pp" data-label="PP">
                    {move.pp ?? "—"}
                  </span>
                  <span className={`mv-row-arrow${isExpanded ? " mv-row-arrow-open" : ""}`} aria-hidden="true">
                    <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                      <path d="M3 4.5L6 7.5L9 4.5" />
                    </svg>
                  </span>
                </button>

                {isExpanded && (
                  <div className="mv-row-detail">
                    <MoveDetailContent
                      detail={detail}
                      error={detailErrors[move.id]}
                      onRetry={() => loadMoveDetail(move.id)}
                      moveId={move.id}
                      pokemonExpanded={!!pokemonExpanded[move.id]}
                      onTogglePokemon={togglePokemonSection}
                    />
                  </div>
                )}
              </div>
            );
          })}
        </div>

        {hasMore && (
          <div className="mv-load-more" ref={sentinelRef}>
            <div className="pulse-dot" />
          </div>
        )}
      </div>
    </section>
  );
}
