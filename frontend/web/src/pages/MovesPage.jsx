import { useState, useEffect, useCallback, useMemo, useRef } from "react";
import { unifiedApi } from "../utils/api.js";
import { useInfiniteApi } from "../hooks/useInfiniteApi.js";
import { TYPE_BG_COLORS, CATEGORY_COLORS } from "@pokemon-localdex/store-types/constants";
import { typeIconSrc, categoryIconSrc } from "../utils/iconPaths.js";
import { parseExpandParam } from "../utils/helpers.js";
import Loading from "../components/Loading.tsx";
import MoveDetailContent from "../components/catalog/MoveDetailContent.jsx";
import CatalogMobileList from "../components/catalog/CatalogMobileList.jsx";
import MobileDetailShell from "../components/layout/MobileDetailShell.tsx";
import { useIsNarrow } from "../hooks/useIsNarrow.ts";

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

/* ── 分类 Chip（图标 + 文字合并） ── */
function CategoryChip({ category }) {
  if (!category) return <span>—</span>;
  const colors = CATEGORY_COLORS[category] || { bg: "#999999", text: "#EEEEEE" };
  return (
    <span className="mv-cat-chip" style={{ background: colors.bg, color: colors.text }}>
      <img className="mv-chip-icon" src={categoryIconSrc(category)} alt="" />
      {category}
    </span>
  );
}

const PAGE_SIZE = 50;

export default function MovesPage({ query = "", type = "", category = "", generation = "" }) {
  const [expanded, setExpanded] = useState(null);
  const [detailCache, setDetailCache] = useState({});
  const [detailErrors, setDetailErrors] = useState({});
  const detailRequestsRef = useRef(new Set());
  const mountedRef = useRef(true);
  const isNarrow = useIsNarrow();

  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);

  // 解析 URL 中的 expand 目标（如 #/moves?expand=123）
  const expandTargetRef = useRef(parseExpandParam());
  // 起始 offset：有 expand 目标时先通过 position 接口定位，再据此从列表中间开始加载
  const [initialOffset, setInitialOffset] = useState(null); // null = 尚未确定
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
    hasMore,
    hasPrev,
    sentinelRef,
    topSentinelRef,
  } = useInfiniteApi(movesPath, { pageSize: PAGE_SIZE, initialOffset });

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
      const hash = window.location.hash || "";
      const qIdx = hash.indexOf("?");
      if (qIdx >= 0) {
        window.history.replaceState(null, "", hash.slice(0, qIdx));
      }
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

  if (initialOffset === null || (loading && moves.length === 0)) return <Loading />;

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
    <section className="mv-page">
      <div className="panel mv-panel">
        <div className="mv-header">
          <h2 className="panel-title">招式资料</h2>
          <span className="panel-subtitle">
            已加载 {moves.length} 个招式，按编号排序。点击展开查看详细效果与世代变更。
          </span>
        </div>


        {/* ── 表头 ── */}
        <div className="mv-list-head">
          <span className="mv-col-no">#</span>
          <span className="mv-col-name">招式名</span>
          <span className="mv-col-type">属性</span>
          <span className="mv-col-cat">分类</span>
          <span className="mv-col-pow">威力</span>
          <span className="mv-col-acc">命中</span>
          <span className="mv-col-pp">PP</span>
          <span className="mv-col-arrow" />
        </div>

        {moves.length === 0 && !loading && (
          <div className="mv-empty">没有找到匹配的招式。</div>
        )}

        {hasPrev && (
          <div className="mv-load-more mv-load-prev" ref={topSentinelRef}>
            <div className="pulse-dot" />
          </div>
        )}

        <div className="mv-list">
          {moves.map((move) => {
            const isExpanded = expanded === move.id;
            const detail = detailCache[move.id];
            const rowBg = move.type ? TYPE_BG_COLORS[move.type] : undefined;
            return (
              <div
                key={move.id}
                data-move-id={move.id}
                className={`mv-row-item${isExpanded ? " mv-row-expanded" : ""}`}
                style={rowBg && !isExpanded ? { background: rowBg } : undefined}
              >
                <button
                  className="mv-row-header"
                  onClick={() => toggleExpand(move.id)}
                  style={rowBg && isExpanded ? { background: rowBg } : undefined}
                >
                  <span className="mv-row-left">
                    <span className="mv-row-number">
                      {move.number ? String(move.number).padStart(3, "0") : "—"}
                    </span>
                    <span className="mv-row-name">{move.nameZh}</span>
                  </span>
                  {move.description && (
                    <span className="mv-row-desc">{move.description}</span>
                  )}
                  <span className="mv-row-right">
                    <span className="mv-row-type">
                      {move.type ? <TypeIconChip type={move.type} /> : "—"}
                    </span>
                    <span className="mv-row-cat">
                      <CategoryChip category={move.category} />
                    </span>
                    <span className="mv-row-pow">{move.power ?? "—"}</span>
                    <span className="mv-row-acc">{move.accuracy != null ? `${move.accuracy}` : "—"}</span>
                    <span className="mv-row-pp">{move.pp ?? "—"}</span>
                    <span className={`mv-row-arrow${isExpanded ? " mv-row-arrow-open" : ""}`}>▾</span>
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
