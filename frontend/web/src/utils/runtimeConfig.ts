export interface LocalDexRuntimeConfig {
  apiBaseUrl?: string;
}

/**
 * 解析后端 API 基址（按优先级）：
 * 1. 运行时注入：`window.__LOCALDEX_CONFIG__.apiBaseUrl`
 *    （Cloudflare Pages 部署阶段由 CI 直接内联写入 `index.html` 并保留 `runtime-config.js` 副本，构建产物保持环境无关）
 * 2. 构建时环境变量：`VITE_API_BASE_URL`
 * 3. 默认空字符串：本地 Vite dev proxy 走同源 `/api/*`
 */
export function getApiBaseUrl(): string {
  const runtimeCfg = (globalThis as { __LOCALDEX_CONFIG__?: LocalDexRuntimeConfig })
    .__LOCALDEX_CONFIG__;
  const runtimeBase = typeof runtimeCfg?.apiBaseUrl === "string" ? runtimeCfg.apiBaseUrl : "";
  const envBase =
    (import.meta as { env?: Record<string, string | undefined> }).env?.VITE_API_BASE_URL || "";
  return (runtimeBase || envBase || "").trim().replace(/\/+$/, "");
}
