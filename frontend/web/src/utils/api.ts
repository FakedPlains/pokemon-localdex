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
 * 底层 fetch 实现：拼接 /api 前缀、仅在带 body 时设置 JSON 请求头、
 * 统一解析并拦截非 0 业务码。仅供 unifiedApi 内部使用。
 */
async function rawApi<T>(path: string, options?: RequestInit): Promise<ApiResponse<T>> {
  const apiBase = getApiBaseUrl();
  const headers = new Headers(options?.headers);
  // Only attach Content-Type when sending a request body; setting application/json
  // on GET requests breaks CORS simple-request rules and doubles requests via OPTIONS preflight.
  if (options?.body != null && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  const response = await fetch(`${apiBase}/api${path}`, {
    ...options,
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
 * 统一入口：所有业务请求都应经过这里。
 *
 * @template T 期望的 data 载荷类型。调用方应显式传入泛型以获得类型安全，
 *             例如 unifiedApi<PaginatedListData<PokemonCardSummary>>("/pokemon?limit=40")。
 */
export async function unifiedApi<T = unknown>(
  path: string,
  options?: RequestInit
): Promise<ApiResponse<T>> {
  return rawApi<T>(path, options);
}

/**
 * 兼容导出：历史代码中仍以 api 命名引用统一入口。
 * 等价于 unifiedApi，新代码请直接使用 unifiedApi。
 */
export const api = unifiedApi;
