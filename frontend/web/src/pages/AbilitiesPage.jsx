import { useState, useEffect, useCallback, useMemo, useRef } from "react";
import { unifiedApi } from "../utils/api.ts";
import { useInfiniteApi } from "../hooks/useInfiniteApi.js";
import { GENERATION_OPTIONS } from "@pokemon-localdex/store-types/constants";
import { formatGenerationLabel, parseExpandParam } from "../utils/helpers.ts";
import { clearLocationSearch } from "../utils/router.ts";
import { CatalogListSkeleton } from "../components/Skeleton.tsx";
import CustomSelect from "../components/CustomSelect.jsx";
import PageSearchInput from "../components/PageSearchInput.tsx";
import AbilityDetailContent from "../components/catalog/AbilityDetailContent.jsx";
import CatalogMobileList from "../components/catalog/CatalogMobileList.jsx";
import MobileDetailShell from "../components/layout/MobileDetailShell.tsx";
import { useIsNarrow } from "../hooks/useIsNarrow.ts";
import { useDelayedLoading } from "../hooks/useDelayedLoading.ts";

const PAGE_SIZE = 50;

export default function AbilitiesPage() {
  const [query, setQuery] = useState("");
  const [generation, setGeneration] = useState("");
  const [expanded, setExpanded] = useState(null);
  const [detailCache, setDetailCache] = useState({});
  const [detailErrors, setDetailErrors] = useState({});
  const detailRequestsRef = useRef(new Set());
  const mountedRef = useRef(true);
  const isNarrow = useIsNarrow();

  const generationSelectOptions = useMemo(() => ([
    { value: "", label: "全部世代" },
    ...GENERATION_OPTIONS.filter((g) => g >= 3).map((g) => ({
      value: String(g),
      label: formatGenerationLabel(g),
    })),
    { value: "99", label: "Champions" },
  ]), []);

  const hasActiveFilters = Boolean(query || generation);

  const handleResetFilters = useCallback(() => {
    setQuery("");
    setGeneration("");
  }, []);

  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);

  // 解析 URL 中的 expand 目标
  const expandTargetRef = useRef(parseExpandParam());
  const [initialOffset, setInitialOffset] = useState(() => (expandTargetRef.current ? null : 0));
  const didExpandRef = useRef(false);

  // Reset expanded when filters change
  useEffect(() => { setExpanded(null); }, [query, generation]);

  // 构建分页请求路径
  const abilitiesPath = useMemo(() => {
    const params = new URLSearchParams();
    if (query) params.set("q", query);
    if (generation) params.set("generation", generation);
    const qs = params.toString();
    return qs ? `/abilities?${qs}` : "/abilities";
  }, [query, generation]);

  // 确定起始 offset
  useEffect(() => {
    const expandId = expandTargetRef.current;
    if (!expandId) {
      setInitialOffset(0);
      return;
    }
    let cancelled = false;
    const params = new URLSearchParams();
    if (query) params.set("q", query);
    if (generation) params.set("generation", generation);
    const qs = params.toString();
    const url = `/abilities/${expandId}/position${qs ? `?${qs}` : ""}`;
    unifiedApi(url)
      .then((r) => {
        if (cancelled) return;
        const pos = r?.data?.position ?? 0;
        const start = Math.max(0, pos - Math.floor(PAGE_SIZE / 2));
        setInitialOffset(start);
      })
      .catch(() => {
        if (cancelled) return;
        expandTargetRef.current = null;
        setInitialOffset(0);
      });
    return () => { cancelled = true; };
  }, [query, generation]);

  const {
    data: abilities,
    total,
    loading,
    isRefreshing,
    hasMore,
    hasPrev,
    sentinelRef,
    topSentinelRef,
  } = useInfiniteApi(abilitiesPath, { pageSize: PAGE_SIZE, initialOffset });
  const showRefreshPill = useDelayedLoading(isRefreshing, 150);

  const loadAbilityDetail = useCallback((id) => {
    if (detailCache[id] || detailRequestsRef.current.has(id)) return;
    detailRequestsRef.current.add(id);
    setDetailErrors((prev) => {
      if (!prev[id]) return prev;
      const next = { ...prev };
      delete next[id];
      return next;
    });
    unifiedApi(`/abilities/${id}`)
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

  // 首屏加载完后定位展开目标（仅一次）
  useEffect(() => {
    const expandId = expandTargetRef.current;
    if (!expandId || didExpandRef.current) return;
    if (loading || abilities.length === 0) return;

    const numId = Number(expandId);
    const target = abilities.find((a) => a.id === numId || String(a.id) === expandId);
    if (target) {
      didExpandRef.current = true;
      expandTargetRef.current = null;
      const key = target.id;
      setExpanded(key);
      loadAbilityDetail(key);
      requestAnimationFrame(() => {
        const el = document.querySelector(`[data-ability-id="${key}"]`);
        if (el) el.scrollIntoView({ block: "center", behavior: "instant" });
      });
      clearLocationSearch();
    }
  }, [abilities, loading, loadAbilityDetail]);

  // 宝可梦区域展开状态（独立于特性详情的展开）
  const [pokemonExpanded, setPokemonExpanded] = useState({});

  const toggleExpand = useCallback((id) => {
    if (!isNarrow && expanded === id) {
      setExpanded(null);
      return;
    }
    setExpanded(id);
    loadAbilityDetail(id);
  }, [expanded, loadAbilityDetail, isNarrow]);

  const togglePokemonSection = useCallback((id) => {
    setPokemonExpanded((prev) => ({ ...prev, [id]: !prev[id] }));
  }, []);

  const isInitialLoading = initialOffset === null || (loading && abilities.length === 0);
  const expandedAbility = abilities.find((a) => a.id === expanded) || null;

  if (isNarrow && expanded != null) {
    return (
      <MobileDetailShell
        title={expandedAbility?.nameZh || "特性详情"}
        onClose={() => setExpanded(null)}
        listTitle="特性列表"
        listContent={(
          <CatalogMobileList
            items={abilities}
            selectedId={expanded}
            onSelect={toggleExpand}
            renderItem={(ability) => <strong>{ability.nameZh}</strong>}
          />
        )}
      >
        <div className="panel catalog-mobile-detail">
          <AbilityDetailContent
            detail={detailCache[expanded]}
            error={detailErrors[expanded]}
            onRetry={() => loadAbilityDetail(expanded)}
            abilityId={expanded}
            pokemonExpanded={!!pokemonExpanded[expanded]}
            onTogglePokemon={togglePokemonSection}
          />
        </div>
      </MobileDetailShell>
    );
  }

  return (
    <section className="ab-page catalog-page">
      <div className="catalog-hero">
        <div className="catalog-hero-top">
          <div className="catalog-title-group">
            <h2 className="catalog-title">特性资料</h2>
            <span className="catalog-count-pill">
              共 {total > 0 ? total : abilities.length} 个
            </span>
          </div>
          <span className="catalog-subtitle">
            按编号排序 · 点击条目展开查看详细效果、世代变更与持有宝可梦
          </span>
        </div>

        <div className="catalog-control-bar">
          <PageSearchInput
            className="catalog-search-input"
            value={query}
            onChange={setQuery}
            placeholder="搜索特性名（中 / 英 / 日）…"
          />

          <div className="catalog-inline-filters">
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

      <div className={`panel ab-panel catalog-list-surface shared-refresh-wrap${isRefreshing ? " is-refreshing" : ""}`}>
        {showRefreshPill && (
          <div className="shared-refresh-pill" role="status" aria-live="polite">
            <span className="pulse-dot" />
            <span>更新特性列表…</span>
          </div>
        )}
        {isInitialLoading && <CatalogListSkeleton variant="abilities" />}

        {!isInitialLoading && abilities.length === 0 && (
          <div className="ab-empty">没有找到匹配的特性。</div>
        )}

        {hasPrev && (
          <div className="ab-load-more ab-load-prev" ref={topSentinelRef}>
            <div className="pulse-dot" />
          </div>
        )}

        <div className="ab-list shared-refresh-body">
          {abilities.map((ability) => {
            const key = ability.id;
            const isExpanded = expanded === key;
            const detail = detailCache[key];
            return (
              <div key={ability.id} data-ability-id={ability.id} className={`ab-row${isExpanded ? " ab-row-expanded" : ""}`}>
                <button
                  type="button"
                  className="ab-row-header"
                  aria-expanded={isExpanded}
                  onClick={() => toggleExpand(key)}
                >
                  <span className="ab-row-number">
                    {ability.number ? String(ability.number).padStart(3, "0") : "—"}
                  </span>
                  <span className="ab-row-name-wrap">
                    <span className="ab-row-name">{ability.nameZh}</span>
                    {ability.nameEn && <span className="ab-row-name-en">{ability.nameEn}</span>}
                  </span>
                  <span className="ab-row-desc">
                    {ability.description || "暂无说明"}
                  </span>
                  <span className={`ab-row-arrow${isExpanded ? " ab-row-arrow-open" : ""}`} aria-hidden="true">
                    <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                      <path d="M3 4.5L6 7.5L9 4.5" />
                    </svg>
                  </span>
                </button>

                {isExpanded && (
                  <div className="ab-row-detail">
                    <AbilityDetailContent
                      detail={detail}
                      error={detailErrors[key]}
                      onRetry={() => loadAbilityDetail(key)}
                      abilityId={key}
                      pokemonExpanded={!!pokemonExpanded[key]}
                      onTogglePokemon={togglePokemonSection}
                    />
                  </div>
                )}
              </div>
            );
          })}
        </div>

        {hasMore && (
          <div className="ab-load-more" ref={sentinelRef}>
            <div className="pulse-dot" />
          </div>
        )}
      </div>
    </section>
  );
}
