export interface LocalDexRuntimeConfig {
  apiBaseUrl?: string;
}

/**
 * 解析后端 API 基址（按优先级）：
 * 1. 运行时注入：`./runtime-config.js` 写入的 `window.__LOCALDEX_CONFIG__.apiBaseUrl`
 *    （便于同一份静态构建产物复用部署到 VPS / Cloudflare Pages / GitHub Pages）
 * 2. 构建时环境变量：`VITE_API_BASE_URL`
 * 3. 默认空字符串：同源部署，走 `/api/*`
 */
export function getApiBaseUrl(): string {
  const runtimeCfg = (globalThis as { __LOCALDEX_CONFIG__?: LocalDexRuntimeConfig })
    .__LOCALDEX_CONFIG__;
  const runtimeBase = typeof runtimeCfg?.apiBaseUrl === "string" ? runtimeCfg.apiBaseUrl : "";
  const envBase =
    (import.meta as { env?: Record<string, string | undefined> }).env?.VITE_API_BASE_URL || "";
  return (runtimeBase || envBase || "").trim().replace(/\/+$/, "");
}
