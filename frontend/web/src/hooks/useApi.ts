import { useState, useEffect, useCallback, useRef } from "react";
import { getCachedApiData, unifiedApi, type ApiRequestOptions } from "../utils/api.ts";
import { isAbortError } from "../utils/latestRequest.ts";

/** useApi 的返回结构 */
export interface UseApiResult<T> {
  data: T | null;
  loading: boolean;
  /** 已有旧数据时的静默/半透明刷新状态 */
  refreshing: boolean;
  error: Error | null;
}

function canReadSyncCache(options?: ApiRequestOptions): boolean {
  const method = (options?.method || "GET").toUpperCase();
  return (
    method === "GET" &&
    options?.body == null &&
    !options?.bypassCache &&
    options?.cache !== "no-store"
  );
}

function serializeHeaders(headers?: HeadersInit): [string, string][] {
  if (!headers) return [];
  try {
    const pairs: [string, string][] = [];
    new Headers(headers).forEach((value, key) => {
      pairs.push([key.toLowerCase(), value]);
    });
    pairs.sort((a, b) => a[0].localeCompare(b[0]));
    return pairs;
  } catch {
    return [];
  }
}

function serializeBody(body?: BodyInit | null): string | null {
  if (body == null) return null;
  if (typeof body === "string") return body;
  if (typeof URLSearchParams !== "undefined" && body instanceof URLSearchParams) {
    return `urlsearchparams:${body.toString()}`;
  }
  try {
    return JSON.stringify(body);
  } catch {
    return Object.prototype.toString.call(body);
  }
}

/**
 * Builds a stable dependency key for ApiRequestOptions without throwing on non-JSON
 * values (AbortSignal, Headers, FormData) and while preserving Headers content changes.
 */
function serializeRequestOptions(options?: ApiRequestOptions): string {
  if (!options) return "";
  return JSON.stringify({
    method: (options.method || "GET").toUpperCase(),
    headers: serializeHeaders(options.headers),
    body: serializeBody(options.body),
    cache: options.cache ?? "",
    credentials: options.credentials ?? "",
    mode: options.mode ?? "",
    redirect: options.redirect ?? "",
    referrerPolicy: options.referrerPolicy ?? "",
    integrity: options.integrity ?? "",
    keepalive: Boolean(options.keepalive),
    bypassCache: Boolean(options.bypassCache),
    cacheTtlMs: options.cacheTtlMs ?? null,
  });
}

/**
 * 单次请求 hook：在 path/options 变化时自动请求并返回 data/loading/refreshing/error。
 * 优先同步命中 unifiedApi 只读内存缓存，避免切回已访问页面时闪屏。
 *
 * @template T 期望的 data 载荷类型。调用方应显式传入泛型以获得类型安全，
 *             例如 useApi<ChampionsSeasonSummary[]>("/champions/seasons")，
 *             避免在调用处使用 as 断言。
 */
export function useApi<T = unknown>(path: string, options?: ApiRequestOptions): UseApiResult<T> {
  const syncCacheAllowed = canReadSyncCache(options);
  const initialCached = syncCacheAllowed ? getCachedApiData<T>(path) : undefined;

  const [data, setData] = useState<T | null>(() => (initialCached !== undefined ? initialCached : null));
  const [loading, setLoading] = useState(() => initialCached === undefined);
  const [error, setError] = useState<Error | null>(null);

  const externalSignal = options?.signal;
  const optionsKey = serializeRequestOptions(options);
  const optionsRef = useRef(options);
  optionsRef.current = options;

  useEffect(() => {
    if (syncCacheAllowed) {
      const cached = getCachedApiData<T>(path);
      if (cached !== undefined) {
        setData(cached);
        setError(null);
        setLoading(false);
        return;
      }
    }

    if (externalSignal?.aborted) {
      setLoading(false);
      return;
    }

    let cancelled = false;
    const controller = new AbortController();
    const onExternalAbort = () => controller.abort();
    if (externalSignal) {
      externalSignal.addEventListener("abort", onExternalAbort, { once: true });
    }

    setLoading(true);
    setError(null);

    const requestInit: ApiRequestOptions = {
      ...optionsRef.current,
      signal: controller.signal,
    };

    unifiedApi<T>(path, requestInit)
      .then((result) => {
        if (!cancelled) {
          setData(result.data);
          setLoading(false);
        }
      })
      .catch((err: unknown) => {
        if (cancelled) return;
        if (isAbortError(err)) {
          // External AbortSignal fired while still mounted: clear loading instead of hanging forever.
          setLoading(false);
          return;
        }
        setError(err instanceof Error ? err : new Error(String(err)));
        setLoading(false);
      });

    return () => {
      cancelled = true;
      if (externalSignal) {
        externalSignal.removeEventListener("abort", onExternalAbort);
      }
      controller.abort();
    };
  }, [path, optionsKey, syncCacheAllowed, externalSignal]);

  return { data, loading, refreshing: loading && data !== null, error };
}

/** useApiCallback 的返回结构 */
export interface UseApiCallbackResult {
  call: <T = unknown>(path: string, options?: ApiRequestOptions) => Promise<T>;
  loading: boolean;
}

/**
 * 命令式请求 hook：返回一个可手动调用的 call 函数，并跟踪 loading 状态。
 * call 支持按调用传入泛型以指定返回的 data 类型。
 */
export function useApiCallback(): UseApiCallbackResult {
  const [loading, setLoading] = useState(false);
  const inflightRef = useRef(0);

  const call = useCallback(async <T = unknown>(path: string, options?: ApiRequestOptions): Promise<T> => {
    inflightRef.current += 1;
    setLoading(true);
    try {
      const result = await unifiedApi<T>(path, options);
      return result.data;
    } finally {
      inflightRef.current = Math.max(0, inflightRef.current - 1);
      if (inflightRef.current === 0) {
        setLoading(false);
      }
    }
  }, []);

  return { call, loading };
}
