import { useState, useCallback, useMemo, useEffect, useRef } from "react";
import { unifiedApi } from "../utils/api.js";
import { useApi } from "../hooks/useApi.js";
import Loading from "../components/Loading.tsx";
import FieldEffectDetailContent from "../components/catalog/FieldEffectDetailContent.jsx";
import CatalogMobileList from "../components/catalog/CatalogMobileList.jsx";
import MobileDetailShell from "../components/layout/MobileDetailShell.tsx";
import { useIsNarrow } from "../hooks/useIsNarrow.ts";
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

function getExpandIdFromHash() {
  const hash = window.location.hash;
  const match = hash.match(/[?&]expand=(\d+)/);
  return match ? Number(match[1]) : null;
}

export default function FieldEffectsPage() {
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
    const expandId = getExpandIdFromHash();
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
      }
    }
  }, [allEffects, loadFieldEffectDetail]);

  // 按分类筛选
  const filteredEffects = useMemo(() => {
    if (!allEffects) return [];
    if (activeKind === KIND_ALL) return allEffects;
    return allEffects.filter((e) => e.kind === activeKind);
  }, [allEffects, activeKind]);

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

  if (loading) return <Loading />;

  const expandedEffect = (allEffects || []).find((e) => e.id === expanded) || null;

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
    <section className="fe-page">
      <div className="panel fe-panel">
        <div className="fe-header">
          <h2 className="panel-title">场地效果</h2>
          <span className="panel-subtitle">
            天气、场地、异常状态、场侧和全场效果一览。点击展开查看触发来源与对战修正。
          </span>
        </div>

        {/* Kind tabs */}
        <div className="fe-tabs">
          {KIND_OPTIONS.map((opt) => (
            <button
              key={opt.id}
              className={`fe-tab${activeKind === opt.id ? " fe-tab-active" : ""}`}
              onClick={() => setActiveKind(opt.id)}
            >
              {opt.label}
              {kindCounts[opt.id] != null && (
                <span className="fe-tab-count">({kindCounts[opt.id]})</span>
              )}
            </button>
          ))}
        </div>

        {/* Effect list */}
        {filteredEffects.length === 0 && !loading && (
          <div className="fe-empty">没有找到匹配的场地效果。</div>
        )}

        <div className="fe-list">
          {filteredEffects.map((effect) => {
            const isExpanded = expanded === effect.id;
            const detail = detailCache[effect.id];
            return (
              <div key={effect.id} id={`fe-item-${effect.id}`} className={`fe-row${isExpanded ? " fe-row-expanded" : ""}`}>
                <button className="fe-row-header" onClick={() => toggleExpand(effect.id)}>
                  <span className="fe-row-kind-badge" data-kind={effect.kind}>
                    {FIELD_EFFECT_KIND_LABELS[effect.kind] || "未知"}
                  </span>
                  <span className="fe-row-name">{effect.nameZh}</span>
                  {effect.nameEn && <span className="fe-row-name-en">{effect.nameEn}</span>}
                  <span className="fe-row-desc">{effect.description || ""}</span>
                  <span className="fe-row-meta">
                    {effect.maxTurns && <span className="fe-row-meta-tag">{effect.maxTurns}回合</span>}
                    {effect.maxLayers && <span className="fe-row-meta-tag">最多{effect.maxLayers}层</span>}
                  </span>
                  <span className={`fe-row-arrow${isExpanded ? " fe-row-arrow-open" : ""}`}>▾</span>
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
      </div>
    </section>
  );
}
