import { useState, useEffect, useCallback, useMemo, useRef } from "react";
import { unifiedApi } from "../utils/api.js";
import { useInfiniteApi } from "../hooks/useInfiniteApi.js";
import { parseExpandParam } from "../utils/helpers.js";
import { proxyImageUrl } from "../utils/imageProxy.js";
import Loading from "../components/Loading.tsx";
import ItemDetailContent from "../components/catalog/ItemDetailContent.jsx";
import CatalogMobileList from "../components/catalog/CatalogMobileList.jsx";
import MobileDetailShell from "../components/layout/MobileDetailShell.tsx";
import { useIsNarrow } from "../hooks/useIsNarrow.ts";

const PAGE_SIZE = 50;

export default function ItemsPage({ query = "" }) {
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
  useEffect(() => { setExpanded(null); }, [query]);

  // 构建分页请求路径
  const itemsPath = useMemo(() => {
    const params = new URLSearchParams();
    if (query) params.set("q", query);
    const qs = params.toString();
    return qs ? `/items?${qs}` : "/items";
  }, [query]);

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
    const qs = params.toString();
    const url = `/items/${expandId}/position${qs ? `?${qs}` : ""}`;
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
  }, [query]);

  const {
    data: items,
    total,
    loading,
    hasMore,
    hasPrev,
    sentinelRef,
    topSentinelRef,
  } = useInfiniteApi(itemsPath, { pageSize: PAGE_SIZE, initialOffset });

  const loadItemDetail = useCallback((key) => {
    if (detailCache[key] || detailRequestsRef.current.has(key)) return;
    detailRequestsRef.current.add(key);
    setDetailErrors((prev) => {
      if (!prev[key]) return prev;
      const next = { ...prev };
      delete next[key];
      return next;
    });
    unifiedApi(`/items/${key}`)
      .then((r) => {
        if (!mountedRef.current) return;
        setDetailCache((prev) => ({ ...prev, [key]: r.data }));
      })
      .catch((err) => {
        detailRequestsRef.current.delete(key);
        if (!mountedRef.current) return;
        setDetailErrors((prev) => ({
          ...prev,
          [key]: err instanceof Error ? err.message : "请求失败",
        }));
      });
  }, [detailCache]);

  // 首屏加载完后定位展开目标（仅一次）
  useEffect(() => {
    const expandId = expandTargetRef.current;
    if (!expandId || didExpandRef.current) return;
    if (loading || items.length === 0) return;

    const target = items.find((it) => String(it.id) === expandId || it.nameZh === expandId);
    if (target) {
      didExpandRef.current = true;
      expandTargetRef.current = null;
      const key = String(target.id);
      setExpanded(key);
      loadItemDetail(key);
      requestAnimationFrame(() => {
        const el = document.querySelector(`[data-item-id="${key}"]`);
        if (el) el.scrollIntoView({ block: "center", behavior: "instant" });
      });
      const hash = window.location.hash || "";
      const qIdx = hash.indexOf("?");
      if (qIdx >= 0) {
        window.history.replaceState(null, "", hash.slice(0, qIdx));
      }
    }
  }, [items, loading, loadItemDetail]);

  const toggleExpand = useCallback((key) => {
    if (!isNarrow && expanded === key) {
      setExpanded(null);
      return;
    }
    setExpanded(key);
    loadItemDetail(key);
  }, [expanded, loadItemDetail, isNarrow]);

  if (initialOffset === null || (loading && items.length === 0)) return <Loading />;

  const expandedItem = items.find((it) => String(it.id) === String(expanded)) || null;

  if (isNarrow && expanded != null) {
    return (
      <MobileDetailShell
        title={expandedItem?.nameZh || detailCache[expanded]?.nameZh || "道具详情"}
        onClose={() => setExpanded(null)}
        listTitle="道具列表"
        listContent={(
          <CatalogMobileList
            items={items}
            selectedId={expanded}
            onSelect={(id) => toggleExpand(String(id))}
            renderItem={(item) => <strong>{item.nameZh}</strong>}
          />
        )}
      >
        <div className="panel catalog-mobile-detail">
          <ItemDetailContent
            detail={detailCache[expanded]}
            error={detailErrors[expanded]}
            onRetry={() => loadItemDetail(expanded)}
          />
        </div>
      </MobileDetailShell>
    );
  }

  return (
    <section className="it-page">
      <div className="panel it-panel">
        <div className="it-header">
          <h2 className="panel-title">道具资料</h2>
          <span className="panel-subtitle">
            共收录 {total > 0 ? total : items.length} 个道具，按编号排序。点击展开查看详细效果与世代变更。
          </span>
        </div>

        {items.length === 0 && !loading && (
          <div className="it-empty">没有找到匹配的道具。</div>
        )}

        {hasPrev && (
          <div className="it-load-more it-load-prev" ref={topSentinelRef}>
            <div className="pulse-dot" />
          </div>
        )}

        <div className="it-list">
          {items.map((item) => {
            const key = String(item.id);
            const isExpanded = expanded === key;
            const detail = detailCache[key];
            return (
              <div key={item.id} data-item-id={key} className={`it-row${isExpanded ? " it-row-expanded" : ""}`}>
                <button className="it-row-header" onClick={() => toggleExpand(key)}>
                  <span className="it-row-thumb">
                    {item.imageUrl
                      ? <img src={proxyImageUrl(item.imageUrl)} alt="" loading="lazy" />
                      : <span className="it-row-thumb-placeholder">?</span>}
                  </span>
                  <span className="it-row-name">{item.nameZh}</span>
                  {item.nameEn && <span className="it-row-name-en">{item.nameEn}</span>}
                  <span className="it-row-cat">
                    <span className="chip">{item.category || "未分类"}</span>
                  </span>
                  <span className="it-row-desc">
                    {item.effectSummary || "暂无说明"}
                  </span>
                  <span className={`it-row-arrow${isExpanded ? " it-row-arrow-open" : ""}`}>
                    ▾
                  </span>
                </button>

                {isExpanded && (
                  <div className="it-row-detail">
                    <ItemDetailContent
                      detail={detail}
                      error={detailErrors[key]}
                      onRetry={() => loadItemDetail(key)}
                    />
                  </div>
                )}
              </div>
            );
          })}
        </div>

        {hasMore && (
          <div className="it-load-more" ref={sentinelRef}>
            <div className="pulse-dot" />
          </div>
        )}
      </div>
    </section>
  );
}
