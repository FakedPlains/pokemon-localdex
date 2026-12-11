import { getApiBaseUrl } from "./runtimeConfig.ts";

const PROXY_HOSTS = new Set([
  "s1.52poke.com",
  "s2.52poke.com",
  "media.52poke.com",
  "wiki.52poke.com",
]);

/**
 * 将需要绕过防盗链的外链图片 URL 转为后端图片代理地址 `/api/image-proxy?url=...`
 * （支持 `./runtime-config.js` 运行时注入或 `VITE_API_BASE_URL` 构建时注入独立后端域名）。
 * 本地静态资源、data/blob URL 或已代理的 URL 原样返回。
 */
export function proxyImageUrl(url?: string | null, apiBase: string = getApiBaseUrl()): string {
  if (!url) return "";
  const trimmed = url.trim();
  if (!trimmed) return "";
  if (
    trimmed.startsWith("/api/image-proxy") ||
    trimmed.startsWith("/image-proxy") ||
    trimmed.startsWith("data:") ||
    trimmed.startsWith("blob:")
  ) {
    return trimmed;
  }
  try {
    const parsed = new URL(trimmed);
    if (PROXY_HOSTS.has(parsed.hostname.toLowerCase())) {
      const normalizedBase = apiBase.replace(/\/+$/, "");
      return `${normalizedBase}/api/image-proxy?url=${encodeURIComponent(trimmed)}`;
    }
  } catch {
    // 相对路径或非完整 URL 原样返回
  }
  return trimmed;
}
