import { useState, useCallback, useMemo, useEffect, useRef } from "react";
import { unifiedApi } from "../utils/api.ts";
import { useApi } from "../hooks/useApi.ts";
import { CatalogListSkeleton } from "../components/Skeleton.tsx";
import PageSearchInput from "../components/PageSearchInput.tsx";
import FieldEffectDetailContent from "../components/catalog/FieldEffectDetailContent.jsx";
import CatalogMobileList from "../components/catalog/CatalogMobileList.jsx";
import MobileDetailShell from "../components/layout/MobileDetailShell.tsx";
import { useIsNarrow } from "../hooks/useIsNarrow.ts";
import { clearLocationSearch, parseExpandParam } from "../utils/router.ts";
import { FIELD_EFFECT_KIND_LABELS } from "@pokemon-localdex/store-types/battle-effects";

const KIND_ALL = 0;
const KIND_OPTIONS = [
  { id: KIND_ALL, label: "全部" },
  { id: 1, label: "天气" },
  { id: 2, label: "场地" },
  { id: 3, label: "异常状态" },
  { id: 4, label: "场侧效果" },
  { id: 5, label: "全场效果" },
];

function getExpandIdFromLocation() {
  const raw = parseExpandParam();
  return raw && /^\d+$/.test(raw) ? Number(raw) : null;
}

export default function FieldEffectsPage() {
  const [query, setQuery] = useState("");
  const [activeKind, setActiveKind] = useState(KIND_ALL);
  const [expanded, setExpanded] = useState(null);
  const [detailCache, setDetailCache] = useState({});
  const [detailErrors, setDetailErrors] = useState({});
  const detailRequestsRef = useRef(new Set());
  const mountedRef = useRef(true);
  const initialExpandHandled = useRef(false);
  const isNarrow = useIsNarrow();

  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);

  // 加载列表数据（useApi 接受路径字符串）
  const { data: allEffectsData, loading } = useApi("/field-effects");
  const allEffects = allEffectsData?.list || null;

  const loadFieldEffectDetail = useCallback((id) => {
    if (detailCache[id] || detailRequestsRef.current.has(id)) return;
    detailRequestsRef.current.add(id);
    setDetailErrors((prev) => {
      if (!prev[id]) return prev;
      const next = { ...prev };
      delete next[id];
      return next;
    });
    unifiedApi(`/field-effects/${id}`)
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

  // 处理 URL 中的 expand 参数（从全局搜索跳转过来时）
  useEffect(() => {
    if (initialExpandHandled.current || !allEffects || allEffects.length === 0) return;
    initialExpandHandled.current = true;
    const expandId = getExpandIdFromLocation();
    if (expandId != null) {
      const target = allEffects.find((e) => e.id === expandId);
      if (target) {
        // 切换到对应的 kind tab
        setActiveKind(target.kind);
        setExpanded(expandId);
        // 预加载详情
        loadFieldEffectDetail(expandId);
        // 延迟滚动到目标元素
        setTimeout(() => {
          const el = document.getElementById(`fe-item-${expandId}`);
          if (el) el.scrollIntoView({ behavior: "smooth", block: "center" });
        }, 100);
        clearLocationSearch();
      }
    }
  }, [allEffects, loadFieldEffectDetail]);

  // 按分类与关键词筛选（全量前端数据即时过滤）
  const filteredEffects = useMemo(() => {
    if (!allEffects) return [];
    const byKind = activeKind === KIND_ALL
      ? allEffects
      : allEffects.filter((e) => e.kind === activeKind);
    const q = query.trim().toLowerCase();
    if (!q) return byKind;
    return byKind.filter((e) => {
      const hay = `${e.nameZh || ""} ${e.nameEn || ""} ${e.description || ""}`.toLowerCase();
      return hay.includes(q);
    });
  }, [allEffects, activeKind, query]);

  // 计算每种分类的数量
  const kindCounts = useMemo(() => {
    if (!allEffects) return {};
    const counts = {};
    for (const e of allEffects) {
      counts[e.kind] = (counts[e.kind] || 0) + 1;
    }
    counts[KIND_ALL] = allEffects.length;
    return counts;
  }, [allEffects]);

  const toggleExpand = useCallback((id) => {
    if (!isNarrow && expanded === id) {
      setExpanded(null);
      return;
    }
    setExpanded(id);
    loadFieldEffectDetail(id);
  }, [expanded, loadFieldEffectDetail, isNarrow]);

  const expandedEffect = (allEffects || []).find((e) => e.id === expanded) || null;
  const hasActiveFilters = Boolean(query || activeKind !== KIND_ALL);

  if (isNarrow && expanded != null) {
    return (
      <MobileDetailShell
        title={expandedEffect?.nameZh || "场地效果详情"}
        onClose={() => setExpanded(null)}
        listTitle="场地效果列表"
        listContent={(
          <CatalogMobileList
            items={filteredEffects}
            selectedId={expanded}
            onSelect={toggleExpand}
            renderItem={(effect) => <strong>{effect.nameZh}</strong>}
          />
        )}
      >
        <div className="panel catalog-mobile-detail">
          <FieldEffectDetailContent
            detail={detailCache[expanded]}
            error={detailErrors[expanded]}
            onRetry={() => loadFieldEffectDetail(expanded)}
          />
        </div>
      </MobileDetailShell>
    );
  }

  return (
    <section className="fe-page catalog-page">
      <div className="catalog-hero">
        <div className="catalog-hero-top">
          <div className="catalog-title-group">
            <h2 className="catalog-title">场地效果</h2>
            <span className="catalog-count-pill">
              {filteredEffects.length} / {allEffects ? allEffects.length : 0}
            </span>
          </div>
          <span className="catalog-subtitle">
            天气、场地、异常状态、场侧与全场效果一览 · 点击展开查看触发来源与修正倍率
          </span>
        </div>

        <div className="catalog-control-bar fe-control-bar">
          <PageSearchInput
            className="catalog-search-input"
            value={query}
            onChange={setQuery}
            debounceMs={0}
            placeholder="搜索场地效果名称 / 描述…"
          />

          <div className="fe-kind-seg" role="tablist" aria-label="场地效果分类">
            {KIND_OPTIONS.map((opt) => (
              <button
                key={opt.id}
                type="button"
                role="tab"
                aria-selected={activeKind === opt.id}
                className={`fe-tab${activeKind === opt.id ? " fe-tab-active" : ""}`}
                onClick={() => setActiveKind(opt.id)}
              >
                <span>{opt.label}</span>
                {kindCounts[opt.id] != null && (
                  <span className="fe-tab-count">{kindCounts[opt.id]}</span>
                )}
              </button>
            ))}
          </div>

          {hasActiveFilters && (
            <button
              type="button"
              className="catalog-reset-btn"
              onClick={() => {
                setQuery("");
                setActiveKind(KIND_ALL);
              }}
            >
              清空
            </button>
          )}
        </div>
      </div>

      <div className="panel fe-panel catalog-list-surface">
        {loading && <CatalogListSkeleton variant="field-effects" />}

        {!loading && filteredEffects.length === 0 && (
          <div className="fe-empty">没有找到匹配的场地效果。</div>
        )}

        {!loading && filteredEffects.length > 0 && (
          <div key={activeKind} className="fe-list shared-tab-pane">
            {filteredEffects.map((effect) => {
              const isExpanded = expanded === effect.id;
              const detail = detailCache[effect.id];
              return (
                <div key={effect.id} id={`fe-item-${effect.id}`} className={`fe-row${isExpanded ? " fe-row-expanded" : ""}`}>
                  <button
                    type="button"
                    className="fe-row-header"
                    aria-expanded={isExpanded}
                    onClick={() => toggleExpand(effect.id)}
                  >
                    <span className="fe-row-kind-badge" data-kind={effect.kind}>
                      {FIELD_EFFECT_KIND_LABELS[effect.kind] || "未知"}
                    </span>
                    <span className="fe-row-name-wrap">
                      <span className="fe-row-name">{effect.nameZh}</span>
                      {effect.nameEn && <span className="fe-row-name-en">{effect.nameEn}</span>}
                    </span>
                    <span className="fe-row-desc">{effect.description || ""}</span>
                    <span className="fe-row-meta">
                      {effect.maxTurns && <span className="fe-row-meta-tag">{effect.maxTurns}回合</span>}
                      {effect.maxLayers && <span className="fe-row-meta-tag">最多{effect.maxLayers}层</span>}
                    </span>
                    <span className={`fe-row-arrow${isExpanded ? " fe-row-arrow-open" : ""}`} aria-hidden="true">
                      <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                        <path d="M3 4.5L6 7.5L9 4.5" />
                      </svg>
                    </span>
                  </button>

                  {isExpanded && (
                    <div className="fe-row-detail">
                      <FieldEffectDetailContent
                        detail={detail}
                        error={detailErrors[effect.id]}
                        onRetry={() => loadFieldEffectDetail(effect.id)}
                      />
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    </section>
  );
}
