import { useState, useEffect, useCallback, useMemo, useRef } from "react";
import { unifiedApi } from "../utils/api.js";
import { useInfiniteApi } from "../hooks/useInfiniteApi.js";
import { parseExpandParam } from "../utils/helpers.js";
import Loading from "../components/Loading.tsx";
import AbilityDetailContent from "../components/catalog/AbilityDetailContent.jsx";
import CatalogMobileList from "../components/catalog/CatalogMobileList.jsx";
import MobileDetailShell from "../components/layout/MobileDetailShell.tsx";
import { useIsNarrow } from "../hooks/useIsNarrow.ts";

const PAGE_SIZE = 50;

export default function AbilitiesPage({ query = "", generation = "" }) {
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

  // 解析 URL 中的 expand 目标
  const expandTargetRef = useRef(parseExpandParam());
  const [initialOffset, setInitialOffset] = useState(null);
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
    hasMore,
    hasPrev,
    sentinelRef,
    topSentinelRef,
  } = useInfiniteApi(abilitiesPath, { pageSize: PAGE_SIZE, initialOffset });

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
      const hash = window.location.hash || "";
      const qIdx = hash.indexOf("?");
      if (qIdx >= 0) {
        window.history.replaceState(null, "", hash.slice(0, qIdx));
      }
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

  if (initialOffset === null || (loading && abilities.length === 0)) return <Loading />;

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
    <section className="ab-page">
      <div className="panel ab-panel">
        <div className="ab-header">
          <h2 className="panel-title">特性资料</h2>
          <span className="panel-subtitle">
            共收录 {total > 0 ? total : abilities.length} 个特性，按编号排序。点击展开查看详细效果与世代变更。
          </span>
        </div>


        {abilities.length === 0 && !loading && (
          <div className="ab-empty">没有找到匹配的特性。</div>
        )}

        {hasPrev && (
          <div className="ab-load-more ab-load-prev" ref={topSentinelRef}>
            <div className="pulse-dot" />
          </div>
        )}

        <div className="ab-list">
          {abilities.map((ability) => {
            const key = ability.id;
            const isExpanded = expanded === key;
            const detail = detailCache[key];
            return (
              <div key={ability.id} data-ability-id={ability.id} className={`ab-row${isExpanded ? " ab-row-expanded" : ""}`}>
                <button className="ab-row-header" onClick={() => toggleExpand(key)}>
                  <span className="ab-row-number">
                    {ability.number ? String(ability.number).padStart(3, "0") : "—"}
                  </span>
                  <span className="ab-row-name">{ability.nameZh}</span>
                  {ability.nameEn && <span className="ab-row-name-en">{ability.nameEn}</span>}
                  <span className="ab-row-desc">
                    {ability.description || "暂无说明"}
                  </span>
                  <span className={`ab-row-arrow${isExpanded ? " ab-row-arrow-open" : ""}`}>
                    ▾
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
