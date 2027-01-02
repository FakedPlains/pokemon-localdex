import { useEffect, useRef, useState } from "react";
import { proxyImageUrl } from "../../utils/imageProxy.ts";
import { isCorsSafeImageUrl } from "../../utils/pokemonTheme.ts";

export function resolveDrawerImageAsset(images, mode) {
  return mode === "shiny"
    ? images?.shinyOfficial || images?.shinySprite || images?.shiny || images?.official || images?.sprite
    : images?.official || images?.sprite || images?.shinyOfficial || images?.shinySprite || images?.shiny;
}

/* ─── Drawer Image ─── */
export default function DrawerImage({ images, mode, onModeChange, onArtworkReady }) {
  const isShiny = mode === "shiny";
  const hasShiny = Boolean(images?.shinyOfficial?.url || images?.shinySprite?.url || images?.shiny?.url);
  const src = resolveDrawerImageAsset(images, mode);
  const proxiedUrl = src?.url ? proxyImageUrl(src.url) : "";
  const [corsDisabledUrl, setCorsDisabledUrl] = useState(null);
  const imgRef = useRef(null);

  const useCors = Boolean(proxiedUrl) && isCorsSafeImageUrl(proxiedUrl) && corsDisabledUrl !== proxiedUrl;

  useEffect(() => {
    if (!useCors || !onArtworkReady) return;
    const img = imgRef.current;
    if (img && img.complete && img.naturalWidth > 0) {
      onArtworkReady(img, proxiedUrl);
    }
  }, [proxiedUrl, useCors, onArtworkReady]);

  const handleLoad = (e) => {
    if (useCors && onArtworkReady) {
      onArtworkReady(e.currentTarget, proxiedUrl);
    }
  };

  const handleError = () => {
    if (useCors) {
      setCorsDisabledUrl(proxiedUrl);
    }
  };

  return (
    <div className="drawer-img-inner">
      <div className={`drawer-img-frame${isShiny && hasShiny ? " is-shiny" : ""}`}>
        {proxiedUrl ? (
          <img
            ref={imgRef}
            src={proxiedUrl}
            alt={src.alt || ""}
            decoding="async"
            fetchpriority="high"
            referrerPolicy="no-referrer"
            crossOrigin={useCors ? "anonymous" : undefined}
            onLoad={handleLoad}
            onError={handleError}
          />
        ) : (
          <span className="drawer-img-empty">暂无图片</span>
        )}
        {hasShiny && (
          <button
            type="button"
            className={`drawer-shiny-btn${isShiny ? " is-active" : ""}`}
            onClick={() => onModeChange(isShiny ? "official" : "shiny")}
            aria-pressed={isShiny}
            aria-label={isShiny ? "切换为普通配色" : "切换为闪光配色"}
            title={isShiny ? "当前：闪光（点击切回普通）" : "切换闪光配色"}
          >
            <svg className="drawer-shiny-icon" viewBox="0 0 24 24" aria-hidden="true">
              <path d="M11 2.5L13.1 8.4L19 10.5L13.1 12.6L11 18.5L8.9 12.6L3 10.5L8.9 8.4L11 2.5Z" />
              <path d="M18.5 3.5L19.4 6.1L22 7L19.4 7.9L18.5 10.5L17.6 7.9L15 7L17.6 6.1L18.5 3.5Z" />
            </svg>
          </button>
        )}
      </div>
    </div>
  );
}
