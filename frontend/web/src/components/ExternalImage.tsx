import { useState, type ImgHTMLAttributes } from "react";
import { proxyImageUrl } from "../utils/imageProxy.ts";
import { isCorsSafeImageUrl } from "../utils/pokemonTheme.ts";

interface ExternalImageProps extends Omit<ImgHTMLAttributes<HTMLImageElement>, "onError"> {
  /** 图片 URL */
  src: string | undefined;
  /** 加载失败时展示的文字占位符，默认 "?"；传空串 "" 时加载失败直接不渲染占位元素 */
  fallbackText?: string;
  /** 占位符额外类名 */
  fallbackClassName?: string;
}

/**
 * 通用外部图片组件。
 * - 自动将 52Poké 等受防盗链保护的图片 URL 走后端 `/api/image-proxy` 代理
 * - 对受控代理/同源地址默认启用 `crossOrigin="anonymous"`，与详情页主图共享同一份浏览器缓存分区；
 *   若在无匹配 ACAO 头的预览域加载失败则自动降级去掉 `crossOrigin` 重试一次
 * - 加载失败时渲染文字占位符（src 变化时自动重置失败状态）
 * - 支持所有 <img> 标准属性透传（含 loading / decoding / fetchPriority / width / height）
 */
export default function ExternalImage({
  src,
  alt = "",
  fallbackText = "?",
  fallbackClassName = "",
  className,
  loading = "lazy",
  decoding = "async",
  referrerPolicy = "no-referrer",
  crossOrigin,
  fetchPriority,
  ...rest
}: ExternalImageProps) {
  const proxiedSrc = proxyImageUrl(src);
  const [corsDisabledUrl, setCorsDisabledUrl] = useState<string | null>(null);
  const [failedSrc, setFailedSrc] = useState<string | null>(null);

  if (!proxiedSrc || failedSrc === proxiedSrc) {
    if (!fallbackText) return null;
    return (
      <span className={`external-img-fallback ${fallbackClassName}`.trim()}>
        {fallbackText}
      </span>
    );
  }

  // Keep proxied thumbnails in the same CORS cache partition as DrawerImage and
  // teamCardImage (which need crossOrigin="anonymous" for canvas pixel reads).
  const effectiveCrossOrigin =
    crossOrigin !== undefined
      ? crossOrigin
      : isCorsSafeImageUrl(proxiedSrc) && corsDisabledUrl !== proxiedSrc
        ? "anonymous"
        : undefined;

  const handleError = () => {
    if (crossOrigin === undefined && effectiveCrossOrigin === "anonymous") {
      setCorsDisabledUrl(proxiedSrc);
      return;
    }
    setFailedSrc(proxiedSrc);
  };

  // React 18 DOM does not yet map camelCase `fetchPriority` without a dev warning,
  // so emit the lowercase HTML attribute `fetchpriority` directly.
  const priorityAttr = fetchPriority
    ? ({ fetchpriority: fetchPriority } as Record<string, string>)
    : undefined;

  return (
    <img
      src={proxiedSrc}
      alt={alt}
      loading={loading}
      decoding={decoding}
      referrerPolicy={referrerPolicy}
      crossOrigin={effectiveCrossOrigin}
      className={className}
      onError={handleError}
      {...priorityAttr}
      {...rest}
    />
  );
}
