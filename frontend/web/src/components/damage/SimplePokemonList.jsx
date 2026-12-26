import { useCallback, useEffect, useRef, useState } from "react";
import { unifiedApi } from "../../utils/api.js";
import { createLatestRequestGuard, isAbortError } from "../../utils/latestRequest.ts";
import { getPokemonPreviewImage } from "../../utils/helpers.js";
import ExternalImage from "../ExternalImage.tsx";
import TypeChip from "../TypeChip.jsx";
import Loading from "../Loading.tsx";

const PAGE_SIZE = 40;

//  子组件：紧凑宝可梦选择列表（与盒子新建一致：默认按当前赛季使用率排行，支持形态级选中与「+ 主流」）
// ══════════════════════════════════════════════════════════════

export default function SimplePokemonList({
  search = "",
  onSelect,
  onQuickAddUsage,
  quickAddingKey = null,
  seasonId = "",
  isUsageMode = false,
  battleFormat = "double",
  seasonsLoading = false,
  awaitingSeasons = false,
}) {
  const [data, setData] = useState([]);
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [offset, setOffset] = useState(0);
  const [hasMore, setHasMore] = useState(true);
  const listRef = useRef(null);
  const requestGuardRef = useRef(null);
  if (!requestGuardRef.current) requestGuardRef.current = createLatestRequestGuard();

  const filterRef = useRef({ search, seasonId, isUsageMode, battleFormat });
  filterRef.current = { search, seasonId, isUsageMode, battleFormat };

  const loadPage = useCallback(async (currentOffset, filters, reset = false) => {
    const token = requestGuardRef.current.next();
    if (reset) setLoading(true);
    else setLoadingMore(true);
    try {
      const params = new URLSearchParams({
        limit: String(PAGE_SIZE),
        offset: String(currentOffset),
      });
      if (filters.search.trim()) params.set("q", filters.search.trim());
      if (filters.isUsageMode && filters.seasonId) {
        params.set("seasonId", filters.seasonId);
        params.set("format", filters.battleFormat);
        params.set("sort", "usage");
      }
      const r = await unifiedApi(`/pokemon?${params.toString()}`, { signal: token.signal });
      if (!token.isCurrent()) return;
      const list = r.data?.list || [];
      if (reset) setData(list);
      else setData((prev) => [...prev, ...list]);
      setHasMore(r.data?.hasMore ?? list.length >= PAGE_SIZE);
      setOffset(currentOffset + list.length);
    } catch (err) {
      if (!token.isCurrent() || isAbortError(err)) return;
      setHasMore(false);
    } finally {
      if (token.isCurrent()) {
        setLoading(false);
        setLoadingMore(false);
      }
    }
  }, []);

  // Wait until seasons bootstrap settles before firing the first query to avoid a double fetch.
  useEffect(() => {
    if (seasonsLoading && awaitingSeasons) {
      setLoading(true);
      return;
    }
    const timer = window.setTimeout(() => {
      setData([]);
      setOffset(0);
      setHasMore(true);
      setLoading(true);
      if (listRef.current) listRef.current.scrollTop = 0;
      loadPage(0, { search, seasonId, isUsageMode, battleFormat }, true);
    }, search.trim() ? 160 : 0);

    return () => {
      window.clearTimeout(timer);
      requestGuardRef.current.invalidate();
    };
  }, [search, seasonId, isUsageMode, battleFormat, seasonsLoading, awaitingSeasons, loadPage]);

  useEffect(() => {
    const el = listRef.current;
    if (!el) return;
    const onScroll = () => {
      if (!hasMore || loading || loadingMore) return;
      if (el.scrollTop + el.clientHeight >= el.scrollHeight - 60) {
        loadPage(offset, filterRef.current, false);
      }
    };
    el.addEventListener("scroll", onScroll, { passive: true });
    return () => el.removeEventListener("scroll", onScroll);
  }, [offset, hasMore, loading, loadingMore, loadPage]);

  const showQuickAdd = Boolean(isUsageMode && seasonId && onQuickAddUsage);

  return (
    <div className="dc-simple-list" ref={listRef}>
      {data.map((p) => {
        const img = getPokemonPreviewImage(p);
        const rowKey = `${p.id}-${p.formId || "d"}`;
        const isBusy = quickAddingKey === rowKey;
        const showFormBadge = Boolean(
          p.formName &&
          p.formType &&
          p.formType !== "default" &&
          p.formName !== p.nameZh,
        );

        return (
          <div
            key={rowKey}
            role="button"
            tabIndex={0}
            className={`dc-simple-list-item${isUsageMode ? " is-usage-row" : ""}`}
            onClick={() => onSelect(p)}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                onSelect(p);
              }
            }}
          >
            {isUsageMode && (
              <span className="dc-list-rank">
                {p.usageRank != null ? (
                  <>
                    <span className={`dc-list-rank-num${p.usageRank <= 10 ? " is-top" : ""}`}>#{p.usageRank}</span>
                    {p.usageRankChange != null && p.usageRankChange !== 0 && (
                      <span className={`dc-list-rank-delta${p.usageRankChange > 0 ? " is-up" : " is-down"}`}>
                        {p.usageRankChange > 0 ? `▲${p.usageRankChange}` : `▼${Math.abs(p.usageRankChange)}`}
                      </span>
                    )}
                  </>
                ) : (
                  <span className="dc-list-rank-none">—</span>
                )}
              </span>
            )}

            <ExternalImage
              className="dc-simple-list-img"
              fallbackClassName="dc-simple-list-img dc-simple-list-img-fallback"
              src={img?.url}
              alt={p.nameZh || ""}
              fallbackText="?"
            />

            <span className="dc-simple-list-info">
              <span className="dc-simple-list-name" title={showFormBadge ? `${p.nameZh} · ${p.formName}` : p.nameZh}>
                {p.nameZh || ""}
              </span>
              {showFormBadge && (
                <span className="dc-simple-list-form" title={p.formName}>{p.formName}</span>
              )}
            </span>

            <span className="dc-simple-list-types">
              {p.primaryType && <TypeChip type={p.primaryType} size="xs" iconOnly={isUsageMode} />}
              {p.secondaryType && <TypeChip type={p.secondaryType} size="xs" iconOnly={isUsageMode} />}
            </span>

            {showQuickAdd && (
              <button
                type="button"
                className="dc-quick-add-btn"
                disabled={Boolean(quickAddingKey)}
                onClick={(e) => {
                  e.stopPropagation();
                  onQuickAddUsage(p, { seasonId, format: battleFormat, rowKey });
                }}
                title="按当前赛季主流配置直接载入"
              >
                {isBusy ? "载入中" : "+ 主流"}
              </button>
            )}
          </div>
        );
      })}

      {loading && <Loading variant="text" text="加载中…" className="dc-simple-list-hint" />}
      {!loading && data.length === 0 && <div className="dc-simple-list-hint">没有找到匹配的宝可梦</div>}
      {loadingMore && !loading && <Loading variant="text" text="加载更多…" className="dc-simple-list-hint" />}
    </div>
  );
}
