import { useState, useEffect, useCallback, useRef } from "react";
import { getCachedApiData, unifiedApi } from "../utils/api.js";
import { createLatestRequestGuard, isAbortError } from "../utils/latestRequest.ts";
import { useDelayedLoading } from "../hooks/useDelayedLoading.ts";
import { TYPE_BG_COLORS_CARD } from "@pokemon-localdex/store-types/constants";
import { typeIconSrc } from "../utils/iconPaths.js";
import { proxyImageUrl } from "../utils/imageProxy.js";
import { getShortFormName } from "./pokedex/formUtils.ts";
import Loading from "./Loading.tsx";

const POKEMON_PAGE_SIZE = 20;

/**
 * 宝可梦网格组件（后端分页）
 * 通用于招式页和特性页，通过 apiPath 参数区分数据来源
 *
 * @param {string} apiPath - API 路径，如 "/moves/123/pokemon" 或 "/abilities/456/pokemon"
 * @param {string} [emptyText="暂无数据"] - 空数据提示文字
 * @param {Function} [labelFn] - 可选的标签渲染函数，接收 pokemon 对象
 */
export default function PokemonGrid({ apiPath, emptyText = "暂无数据", labelFn }) {
  const initialPath = `${apiPath}?limit=${POKEMON_PAGE_SIZE}&offset=0`;
  const initialCache = getCachedApiData(initialPath);
  const [pokemon, setPokemon] = useState(() => (Array.isArray(initialCache?.list) ? initialCache.list : []));
  const [hasMore, setHasMore] = useState(() => Boolean(initialCache?.hasMore));
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(() => !Array.isArray(initialCache?.list));
  const [error, setError] = useState(null);
  const requestGuardRef = useRef(null);
  if (!requestGuardRef.current) requestGuardRef.current = createLatestRequestGuard();

  const fetchPage = useCallback((newOffset) => {
    const pagePath = `${apiPath}?limit=${POKEMON_PAGE_SIZE}&offset=${newOffset}`;
    const cached = getCachedApiData(pagePath);
    if (cached && Array.isArray(cached.list)) {
      requestGuardRef.current.invalidate();
      setPokemon(cached.list);
      setHasMore(Boolean(cached.hasMore));
      setOffset(newOffset);
      setError(null);
      setLoading(false);
      return;
    }
    const token = requestGuardRef.current.next();
    setLoading(true);
    setError(null);
    unifiedApi(pagePath, {
      signal: token.signal,
    })
      .then((r) => {
        if (!token.isCurrent()) return;
        setPokemon(r.data?.list || []);
        setHasMore(r.data?.hasMore ?? false);
        setOffset(newOffset);
      })
      .catch((err) => {
        if (!token.isCurrent() || isAbortError(err)) return;
        setError(err instanceof Error ? err.message : "加载失败");
      })
      .finally(() => {
        if (token.isCurrent()) {
          setLoading(false);
        }
      });
  }, [apiPath]);

  useEffect(() => {
    fetchPage(0);
    return () => {
      requestGuardRef.current.invalidate();
    };
  }, [fetchPage]);

  const showPageRefreshPill = useDelayedLoading(loading && pokemon.length > 0, 140);

  if (loading && pokemon.length === 0) {
    return <Loading variant="inline" text="加载中…" minHeight={120} />;
  }

  if (error && pokemon.length === 0) {
    return (
      <div className="detail-error-state detail-error-state-compact" role="alert">
        <span className="detail-error-text">加载失败：{error}</span>
        <button type="button" className="detail-retry-btn" onClick={() => fetchPage(offset)}>
          重试
        </button>
      </div>
    );
  }

  if (!loading && pokemon.length === 0) {
    return <div className="shared-pokemon-empty">{emptyText}</div>;
  }

  const page = Math.floor(offset / POKEMON_PAGE_SIZE);
  const showPager = page > 0 || hasMore;

  return (
    <div className={`shared-refresh-wrap${loading ? " is-refreshing" : ""}`}>
      {showPageRefreshPill && (
        <div className="shared-refresh-pill" role="status" aria-live="polite">
          <span className="pulse-dot" />
          <span>翻页加载中…</span>
        </div>
      )}
      <div className="shared-pokemon-grid shared-refresh-body">
        {pokemon.map((p) => {
          const shortFormName = p.formName ? getShortFormName(p.formName) : "";
          const href = p.formName && p.formId
            ? `/pokemon?id=${p.id}&formId=${p.formId}`
            : `/pokemon?id=${p.id}`;
          return (
          <a
            key={p.formId ? `${p.id}-f${p.formId}` : p.id}
            className="shared-pokemon-card"
            href={href}
            style={{ background: TYPE_BG_COLORS_CARD[p.primaryType] || "rgba(200,200,200,0.12)" }}
          >
            {p.image && (
              <img
                className="shared-pokemon-card-img"
                src={proxyImageUrl(p.image)}
                alt={p.formName || p.nameZh}
                loading="lazy"
                onError={(e) => { e.target.style.display = "none"; e.target.insertAdjacentHTML("afterend", '<span class="shared-pokemon-card-img-fallback">?</span>'); }}
              />
            )}
            <span className="shared-pokemon-card-dex">#{String(p.dexNumber).padStart(4, "0")}</span>
            <span className="shared-pokemon-card-name">{p.nameZh}</span>
            {shortFormName && (
              <span className="shared-pokemon-card-form" title={p.formName}>{shortFormName}</span>
            )}
            <span className="shared-pokemon-card-types">
              {p.primaryType && (
                <span className={`shared-pokemon-card-type-icon type-${p.primaryType}`} title={p.primaryType}>
                  <img src={typeIconSrc(p.primaryType)} alt={p.primaryType} />
                </span>
              )}
              {p.secondaryType && (
                <span className={`shared-pokemon-card-type-icon type-${p.secondaryType}`} title={p.secondaryType}>
                  <img src={typeIconSrc(p.secondaryType)} alt={p.secondaryType} />
                </span>
              )}
            </span>
            {labelFn && <span className="shared-pokemon-card-label">{labelFn(p)}</span>}
          </a>
          );
        })}
      </div>
      {showPager && (
        <div className="shared-pokemon-pager">
          <button
            className="shared-pokemon-pager-btn"
            disabled={page === 0 || loading}
            onClick={() => fetchPage((page - 1) * POKEMON_PAGE_SIZE)}
          >
            ‹ 上一页
          </button>
          <span className="shared-pokemon-pager-info">
            {offset + 1}–{offset + pokemon.length}
          </span>
          <button
            className="shared-pokemon-pager-btn"
            disabled={!hasMore || loading}
            onClick={() => fetchPage((page + 1) * POKEMON_PAGE_SIZE)}
          >
            下一页 ›
          </button>
        </div>
      )}
    </div>
  );
}
