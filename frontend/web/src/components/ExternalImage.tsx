import { useState, type ImgHTMLAttributes } from "react";
import { proxyImageUrl } from "../utils/imageProxy.js";

interface ExternalImageProps extends Omit<ImgHTMLAttributes<HTMLImageElement>, "onError"> {
  /** 图片 URL */
  src: string | undefined;
  /** 加载失败时展示的文字占位符，默认 "?" */
  fallbackText?: string;
  /** 占位符额外类名 */
  fallbackClassName?: string;
}

/**
 * 通用外部图片组件。
 * - 自动将 52Poké 等受防盗链保护的图片 URL 走后端 `/api/image-proxy` 代理
 * - 加载失败时渲染文字占位符（src 变化时自动重置失败状态）
 * - 支持所有 <img> 标准属性透传
 */
export default function ExternalImage({
  src,
  alt = "",
  fallbackText = "?",
  fallbackClassName = "",
  className,
  ...rest
}: ExternalImageProps) {
  const proxiedSrc = proxyImageUrl(src);
  const [failedSrc, setFailedSrc] = useState<string | null>(null);

  if (!proxiedSrc || failedSrc === proxiedSrc) {
    return (
      <span className={`external-img-fallback ${fallbackClassName}`.trim()}>
        {fallbackText}
      </span>
    );
  }

  return (
    <img
      src={proxiedSrc}
      alt={alt}
      loading="lazy"
      decoding="async"
      className={className}
      onError={() => setFailedSrc(proxiedSrc)}
      {...rest}
    />
  );
}
