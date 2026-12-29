import type { CSSProperties } from "react";
import { useDelayedLoading } from "../hooks/useDelayedLoading.ts";

interface LoadingProps {
  /** 显示文本，默认 "加载中…" */
  text?: string;
  /**
   * 展示变体：
   * - "full"：全页玻璃面板居中（用于 Suspense 与整页首屏加载）
   * - "surface"：无嵌套边框的内容区占位（用于列表/详情容器首屏加载，避免高度骤缩）
   * - "inline"：小型居中，用于展开详情 / 局部区块加载
   * - "text"：仅文本，无动画圆点
   */
  variant?: "full" | "surface" | "inline" | "text";
  /** 显式覆盖占位最小高度，防止加载态与内容态之间高度塌陷 */
  minHeight?: number | string;
  /** 延迟显示动画与文案的毫秒数（默认 120ms），容器本身仍保留占位高度避免闪屏 */
  delayMs?: number;
  /** 自定义 className，追加到容器上 */
  className?: string;
  /** 自定义 style，追加到容器上 */
  style?: CSSProperties;
}

export default function Loading({
  text = "加载中…",
  variant = "full",
  minHeight,
  delayMs = 120,
  className = "",
  style,
}: LoadingProps) {
  const showIndicator = useDelayedLoading(true, delayMs);
  const mergedStyle: CSSProperties | undefined =
    minHeight !== undefined
      ? { minHeight: typeof minHeight === "number" ? `${minHeight}px` : minHeight, ...style }
      : style;

  if (variant === "text") {
    return (
      <div
        className={`loading-text${showIndicator ? " is-visible" : ""} ${className}`.trim()}
        style={mergedStyle}
        role="status"
        aria-live="polite"
      >
        <span className="loading-indicator-fade">{text}</span>
      </div>
    );
  }

  const baseClass =
    variant === "full"
      ? "panel loading-panel"
      : variant === "surface"
        ? "loading-surface"
        : "loading-inline";
  const wrapperClass = `${baseClass}${showIndicator ? " is-visible" : ""} ${className}`.trim();

  return (
    <div className={wrapperClass} style={mergedStyle} role="status" aria-live="polite">
      <div className="loading-indicator-inner">
        <div className="pulse-dot" />
        <span>{text}</span>
      </div>
    </div>
  );
}
