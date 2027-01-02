import { useState, useEffect, useCallback, useRef } from "react";
import { getCachedApiData, unifiedApi } from "../utils/api.ts";
import { createBidirectionalCoordinator, isAbortError } from "../utils/latestRequest.ts";

function buildPagedUrl(basePath, pageSize, offset) {
  const sep = basePath.includes("?") ? "&" : "?";
  return `${basePath}${sep}limit=${pageSize}&offset=${offset}`;
}

/**
 * 瀑布流分页 hook —— 基于 offset/limit 的无限滚动加载。
 * 支持双向加载：从任意 offset 开始，向下追加 + 向上 prepend。
 *
 * 内置首屏同步缓存水合与 keepPreviousData：
 * - 切回已访问页面或常用筛选时直接从 unifiedApi 内存缓存同步初始化，零 Loading 闪屏；
 * - 切换筛选条件触发刷新时默认保留上一份列表（isRefreshing = true），避免容器高度瞬间塌陷。
 *
 * @param {string} basePath  API 路径（不含分页参数），如 "/pokemon?q=皮卡丘&type=电"
 * @param {object} options
 * @param {number} [options.pageSize=40]  每页条数
 * @param {number} [options.initialOffset=0]  起始 offset（用于从列表中间开始加载）
 * @param {string} [options.rootMargin="400px"]  IntersectionObserver 提前触发距离
 * @param {boolean} [options.keepPreviousData=true]  切换筛选时是否保留上一份列表直到新结果返回
 * @returns {{ data, total, loading, isRefreshing, loadingMore, loadingPrev, hasMore, hasPrev, sentinelRef, topSentinelRef, reset, loadMore, loadPrev }}
 */
export function useInfiniteApi(basePath, options = {}) {
  // initialOffset 为 null/undefined 表示「起始位置尚未确定」（如需先查询搜索结果在列表中的位置）。
  // 此时 hook 不发起任何请求，保持 loading 状态，直到外部传入一个真实的数字 offset。
  const {
    pageSize = 40,
    rootMargin = "400px",
    initialOffset = 0,
    keepPreviousData = true,
  } = options;

  const initialCache = initialOffset != null
    ? getCachedApiData(buildPagedUrl(basePath, pageSize, initialOffset))
    : undefined;
  const initialList = Array.isArray(initialCache?.list) ? initialCache.list : null;

  const [data, setData] = useState(() => (initialList ? initialList : []));
  const [total, setTotal] = useState(() => (initialCache ? (initialCache.total ?? 0) : 0));
  const [loading, setLoading] = useState(() => initialList === null);          // 首屏或筛选刷新加载
  const [loadingMore, setLoadingMore] = useState(false);  // 向下追加
  const [loadingPrev, setLoadingPrev] = useState(false);  // 向上追加
  const [hasMore, setHasMore] = useState(() => (initialCache ? Boolean(initialCache.hasMore) : false));
  const [hasPrev, setHasPrev] = useState(() => (initialOffset != null ? initialOffset > 0 : false));
  const [error, setError] = useState(null);

  const sentinelRef = useRef(null);     // 底部哨兵
  const topSentinelRef = useRef(null);  // 顶部哨兵
  const nextOffsetRef = useRef(initialList ? initialOffset + initialList.length : (initialOffset ?? 0));
  const prevOffsetRef = useRef(initialOffset ?? 0);
  const coordinatorRef = useRef(null);  // 会话代际 + 方向独立锁，避免上下并发互锁
  if (!coordinatorRef.current) {
    coordinatorRef.current = createBidirectionalCoordinator();
  }

  // 构建带分页参数的完整 URL
  const buildUrl = useCallback((offset) => {
    return buildPagedUrl(basePath, pageSize, offset);
  }, [basePath, pageSize]);

  // 加载一页数据（向下或首屏）
  const fetchPageDown = useCallback(async (offset, isFirstLoad, expectedEpoch) => {
    const coordinator = coordinatorRef.current;
    const ticket = isFirstLoad
      ? coordinator.startFirst(expectedEpoch)
      : coordinator.startDown();
    if (!ticket) return;

    if (isFirstLoad) setLoading(true);
    else setLoadingMore(true);
    setError(null);

    try {
      const result = await unifiedApi(buildUrl(offset), { signal: ticket.signal });
      if (!ticket.isCurrent()) return;

      const payload = result.data || {};
      const newItems = Array.isArray(payload.list) ? payload.list : [];
      const newTotal = payload.total ?? 0;
      const newHasMore = payload.hasMore ?? false;

      if (isFirstLoad) {
        setData(newItems);
      } else {
        setData((prev) => [...prev, ...newItems]);
      }
      setTotal(newTotal);
      setHasMore(newHasMore);
      nextOffsetRef.current = offset + newItems.length;
    } catch (err) {
      if (!ticket.isCurrent() || isAbortError(err)) return;
      setError(err);
    } finally {
      ticket.finish();
      if (ticket.isCurrent()) {
        if (isFirstLoad) {
          setLoading(false);
        } else {
          setLoadingMore(false);
        }
      }
    }
  }, [buildUrl]);

  // 加载一页数据（向上 prepend）
  const fetchPageUp = useCallback(async () => {
    if (prevOffsetRef.current <= 0) return;

    const ticket = coordinatorRef.current.startUp();
    if (!ticket) return;

    setLoadingPrev(true);
    setError(null);

    // 计算向上加载的范围：从 prevOffset 往前取 pageSize 条
    const end = prevOffsetRef.current;
    const start = Math.max(0, end - pageSize);
    const count = end - start;

    try {
      const sep = basePath.includes("?") ? "&" : "?";
      const url = `${basePath}${sep}limit=${count}&offset=${start}`;
      const result = await unifiedApi(url, { signal: ticket.signal });
      if (!ticket.isCurrent()) return;

      const newItems = Array.isArray(result.data?.list) ? result.data.list : [];

      // 向上 prepend 会把已有内容往下推，导致 window 滚动位置视觉跳动。
      // 记录插入前的 scrollHeight，插入后用高度差补偿 scrollTop，保持视口稳定。
      const prevScrollHeight = document.documentElement.scrollHeight;
      const prevScrollTop = window.scrollY;

      setData((prev) => [...newItems, ...prev]);
      prevOffsetRef.current = start;
      setHasPrev(start > 0);

      // 在下一帧（DOM 更新后）补偿滚动位置
      requestAnimationFrame(() => {
        const delta = document.documentElement.scrollHeight - prevScrollHeight;
        if (delta > 0) {
          window.scrollTo({ top: prevScrollTop + delta, behavior: "instant" });
        }
      });
    } catch (err) {
      if (!ticket.isCurrent() || isAbortError(err)) return;
      setError(err);
    } finally {
      ticket.finish();
      if (ticket.isCurrent()) {
        setLoadingPrev(false);
      }
    }
  }, [basePath, pageSize]);

  // basePath 或 initialOffset 变化时重置并加载首页。
  // 当 initialOffset 尚未确定（null/undefined）时不发起请求，避免多打一次 offset=0 的列表查询。
  useEffect(() => {
    const coordinator = coordinatorRef.current;
    const epoch = coordinator.beginSession();
    setLoadingMore(false);
    setLoadingPrev(false);

    if (initialOffset == null) {
      // 起始位置未就绪：保持首屏 loading，不发请求
      setLoading(true);
      return () => {
        coordinator.beginSession();
      };
    }

    nextOffsetRef.current = initialOffset;
    prevOffsetRef.current = initialOffset;
    setHasPrev(initialOffset > 0);

    // Hydrate synchronously when the first page is already in unifiedApi's short-lived GET cache.
    const cached = getCachedApiData(buildUrl(initialOffset));
    if (cached && Array.isArray(cached.list)) {
      const cachedItems = cached.list;
      setData(cachedItems);
      setTotal(cached.total ?? 0);
      setHasMore(Boolean(cached.hasMore));
      setError(null);
      setLoading(false);
      nextOffsetRef.current = initialOffset + cachedItems.length;
      return () => {
        coordinator.beginSession();
      };
    }

    if (!keepPreviousData) {
      setData([]);
      setTotal(0);
      setHasMore(false);
    }
    fetchPageDown(initialOffset, true, epoch);

    return () => {
      coordinator.beginSession();
    };
  }, [fetchPageDown, buildUrl, initialOffset, keepPreviousData]);

  // 加载更多（向下）
  const loadMore = useCallback(() => {
    if (loadingMore || loading || !hasMore) return;
    fetchPageDown(nextOffsetRef.current, false);
  }, [fetchPageDown, loadingMore, loading, hasMore]);

  // 加载更多（向上）
  const loadPrev = useCallback(() => {
    if (loadingPrev || loading || !hasPrev) return;
    fetchPageUp();
  }, [fetchPageUp, loadingPrev, loading, hasPrev]);

  // IntersectionObserver 自动触发向下加载
  useEffect(() => {
    const el = sentinelRef.current;
    if (!el) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries[0].isIntersecting) {
          loadMore();
        }
      },
      { rootMargin }
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, [loadMore, rootMargin]);

  // IntersectionObserver 自动触发向上加载
  // 延迟启用：首次加载完成后需要等 DOM 稳定（布局动画、scrollIntoView），
  // 避免 topSentinel 在视口内时立刻触发 loadPrev 破坏初始定位。
  useEffect(() => {
    const el = topSentinelRef.current;
    if (!el) return;
    let observer;
    const timer = setTimeout(() => {
      observer = new IntersectionObserver(
        (entries) => {
          if (entries[0].isIntersecting) {
            loadPrev();
          }
        },
        { rootMargin }
      );
      observer.observe(el);
    }, 500);
    return () => {
      clearTimeout(timer);
      if (observer) observer.disconnect();
    };
  }, [loadPrev, rootMargin]);

  // 手动重置
  const reset = useCallback(() => {
    const epoch = coordinatorRef.current.beginSession();
    setLoadingMore(false);
    setLoadingPrev(false);
    nextOffsetRef.current = 0;
    prevOffsetRef.current = 0;
    setData([]);
    setTotal(0);
    setHasMore(false);
    setHasPrev(false);
    fetchPageDown(0, true, epoch);
  }, [fetchPageDown]);

  const isRefreshing = loading && data.length > 0;

  return {
    data,
    total,
    loading,
    isRefreshing,
    loadingMore,
    loadingPrev,
    hasMore,
    hasPrev,
    error,
    sentinelRef,
    topSentinelRef,
    loadMore,
    loadPrev,
    reset,
  };
}
