/**
 * 统一 API 层 —— 对接 Go API 统一响应信封（ARCH-08）。
 *
 * 约定：
 * - 业务代码（页面、组件、hooks）一律使用 unifiedApi 作为统一入口，不要直接调用底层 fetch/rawApi。
 * - 除二进制流（/image-proxy）和健康探针（/health）外，后端统一返回 HTTP 200 与三字段信封：
 *   `{ code: number, msg: string, data: T }`
 * - `code === 0` 表示成功；非 `0` 表示失败，由本层统一拦截并抛出 ApiError，业务页面无需重复解包判断。
 * - 所有列表接口 `data` 均为对象包装 `{ list: Item[], offset?, limit?, hasMore?, total? }`（严禁裸数组）。
 */

import { API_CODE } from "@pokemon-localdex/store-types/constants";
import { getApiBaseUrl } from "./runtimeConfig.ts";

export { API_CODE };

/** 列表接口标准 data 结构（无分页时仅含 list） */
export interface ListData<T = unknown> {
  list: T[];
}

/** 分页列表接口标准 data 结构（传入 limit 时返回分页元数据） */
export interface PaginatedListData<T = unknown> extends ListData<T> {
  total?: number;
  offset?: number;
  limit?: number;
  hasMore?: boolean;
}

/**
 * 标准 API 响应信封（ARCH-08）。
 * @template T data 的载荷类型，默认 unknown，由调用方通过泛型显式指定。
 */
export interface ApiResponse<T = unknown> {
  code: number;
  msg: string;
  data: T;
}

/** 统一业务错误对象：携带后端自定义业务码与面向用户的中文提示 */
export class ApiError extends Error {
  code: number;
  status: number;

  constructor(message: string, code: number = API_CODE.INTERNAL_ERROR, status = 200) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.status = status;
  }
}

/**
 * 标准 API 请求扩展配置（在原生 RequestInit 基础上补充轻量只读缓存控制）。
 */
export interface ApiRequestOptions extends RequestInit {
  /** 覆盖默认 GET 内存缓存有效期（毫秒），传 0 表示不缓存 */
  cacheTtlMs?: number;
  /** 跳过读缓存并强制走网络请求（如用户手动点击重试） */
  bypassCache?: boolean;
}

interface ApiCacheEntry<T = unknown> {
  response: ApiResponse<T>;
  expiresAt: number;
}

interface InflightEntry<T = unknown> {
  controller: AbortController;
  promise: Promise<ApiResponse<T>>;
  subscribers: number;
}

const DEFAULT_GET_CACHE_TTL_MS = 45_000;
const MAX_GET_CACHE_ENTRIES = 200;

const responseCache = new Map<string, ApiCacheEntry>();
const inflightRequests = new Map<string, InflightEntry>();

function buildCacheKey(path: string): string {
  return `${getApiBaseUrl()}/api${path}`;
}

function createAbortError(): Error {
  if (typeof DOMException !== "undefined") {
    return new DOMException("Aborted", "AbortError");
  }
  const err = new Error("Aborted");
  err.name = "AbortError";
  return err;
}

function isCacheableGet(options?: ApiRequestOptions): boolean {
  const method = (options?.method || "GET").toUpperCase();
  if (method !== "GET") return false;
  if (options?.body != null) return false;
  if (options?.bypassCache || options?.cache === "no-store") return false;
  if (options?.cacheTtlMs !== undefined && options.cacheTtlMs <= 0) return false;
  return true;
}

function readFreshCache<T>(cacheKey: string): ApiResponse<T> | undefined {
  const entry = responseCache.get(cacheKey);
  if (!entry) return undefined;
  if (Date.now() > entry.expiresAt) {
    responseCache.delete(cacheKey);
    return undefined;
  }
  // Refresh LRU recency so hot endpoints stay resident under MAX_GET_CACHE_ENTRIES.
  responseCache.delete(cacheKey);
  responseCache.set(cacheKey, entry);
  return entry.response as ApiResponse<T>;
}

function writeCache<T>(cacheKey: string, response: ApiResponse<T>, ttlMs: number): void {
  if (ttlMs <= 0) return;
  if (responseCache.has(cacheKey)) {
    responseCache.delete(cacheKey);
  } else if (responseCache.size >= MAX_GET_CACHE_ENTRIES) {
    const oldestKey = responseCache.keys().next().value;
    if (oldestKey !== undefined) {
      responseCache.delete(oldestKey);
    }
  }
  responseCache.set(cacheKey, {
    response,
    expiresAt: Date.now() + ttlMs,
  });
}

/**
 * 同步读取未过期的 GET 内存缓存载荷（未命中或已过期返回 undefined）。
 * 供 useApi / useInfiniteApi 在挂载与切页时零延迟水合首屏，消除短暂 Loading 闪屏。
 */
export function getCachedApiData<T = unknown>(path: string): T | undefined {
  const cached = readFreshCache<T>(buildCacheKey(path));
  return cached ? cached.data : undefined;
}

/**
 * 清理前端只读 GET 内存缓存。传 pathPrefix 时仅清理以该前缀开头的路径缓存。
 */
export function clearApiCache(pathPrefix?: string): void {
  if (!pathPrefix) {
    responseCache.clear();
    return;
  }
  const fullPrefix = buildCacheKey(pathPrefix);
  for (const key of responseCache.keys()) {
    if (key.startsWith(fullPrefix)) {
      responseCache.delete(key);
    }
  }
}

/**
 * 底层 fetch 实现：拼接 /api 前缀、仅在带 body 时设置 JSON 请求头、
 * 统一解析并拦截非 0 业务码。仅供 unifiedApi 内部使用。
 */
async function rawApi<T>(path: string, options?: ApiRequestOptions): Promise<ApiResponse<T>> {
  const apiBase = getApiBaseUrl();
  const { cacheTtlMs: _ttl, bypassCache: _bypass, ...fetchOptions } = options || {};
  const headers = new Headers(fetchOptions.headers);
  // Only attach Content-Type when sending a request body; setting application/json
  // on GET requests breaks CORS simple-request rules and doubles requests via OPTIONS preflight.
  if (fetchOptions.body != null && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  const response = await fetch(`${apiBase}/api${path}`, {
    ...fetchOptions,
    headers,
  });

  if (!response.ok) {
    const text = await response.text();
    throw new ApiError(text || `请求失败 (${response.status})`, API_CODE.INTERNAL_ERROR, response.status);
  }

  const envelope = (await response.json()) as Partial<ApiResponse<T>>;
  if (typeof envelope?.code === "number" && envelope.code !== API_CODE.OK) {
    throw new ApiError(envelope.msg || "请求失败", envelope.code, response.status);
  }

  return {
    code: typeof envelope?.code === "number" ? envelope.code : API_CODE.OK,
    msg: typeof envelope?.msg === "string" ? envelope.msg : "success",
    data: envelope?.data as T,
  };
}

/**
 * 将单个调用方的 AbortSignal 绑定到共享的在途 GET 请求：
 * 仅当最后一个订阅方都取消时才中止底层 fetch，避免并发去重时一方卸载误伤另一方。
 */
function subscribeInflight<T>(
  entry: InflightEntry<T>,
  signal?: AbortSignal | null,
): Promise<ApiResponse<T>> {
  if (signal?.aborted) {
    return Promise.reject(createAbortError());
  }

  entry.subscribers += 1;

  return new Promise<ApiResponse<T>>((resolve, reject) => {
    let settled = false;

    const cleanup = () => {
      if (signal) {
        signal.removeEventListener("abort", onAbort);
      }
    };

    const onAbort = () => {
      if (settled) return;
      settled = true;
      cleanup();
      entry.subscribers = Math.max(0, entry.subscribers - 1);
      if (entry.subscribers === 0) {
        entry.controller.abort();
      }
      reject(createAbortError());
    };

    if (signal) {
      signal.addEventListener("abort", onAbort, { once: true });
    }

    entry.promise.then(
      (res) => {
        if (settled) return;
        settled = true;
        cleanup();
        entry.subscribers = Math.max(0, entry.subscribers - 1);
        resolve(res);
      },
      (err) => {
        if (settled) return;
        settled = true;
        cleanup();
        entry.subscribers = Math.max(0, entry.subscribers - 1);
        reject(err);
      },
    );
  });
}

/**
 * 统一入口：所有业务请求都应经过这里。
 * 对只读 GET 请求自动提供有界 LRU 内存缓存（默认 45s）与在途并发去重。
 *
 * @template T 期望的 data 载荷类型。调用方应显式传入泛型以获得类型安全，
 *             例如 unifiedApi<PaginatedListData<PokemonCardSummary>>("/pokemon?limit=40")。
 */
export async function unifiedApi<T = unknown>(
  path: string,
  options?: ApiRequestOptions
): Promise<ApiResponse<T>> {
  if (!isCacheableGet(options)) {
    return rawApi<T>(path, options);
  }

  const cacheKey = buildCacheKey(path);
  const cached = readFreshCache<T>(cacheKey);
  if (cached) {
    if (options?.signal?.aborted) {
      throw createAbortError();
    }
    return cached;
  }

  const ttlMs = options?.cacheTtlMs ?? DEFAULT_GET_CACHE_TTL_MS;
  let inflight = inflightRequests.get(cacheKey) as InflightEntry<T> | undefined;
  if (!inflight) {
    const controller = new AbortController();
    const sharedOptions: ApiRequestOptions = {
      ...options,
      signal: controller.signal,
    };
    const promise = rawApi<T>(path, sharedOptions)
      .then((res) => {
        writeCache(cacheKey, res, ttlMs);
        return res;
      })
      .finally(() => {
        if (inflightRequests.get(cacheKey) === inflight) {
          inflightRequests.delete(cacheKey);
        }
      });
    inflight = { controller, promise, subscribers: 0 };
    inflightRequests.set(cacheKey, inflight as InflightEntry);
  }

  return subscribeInflight(inflight, options?.signal);
}

/**
 * 兼容导出：历史代码中仍以 api 命名引用统一入口。
 * 等价于 unifiedApi，新代码请直接使用 unifiedApi。
 */
export const api = unifiedApi;
