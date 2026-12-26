import { useEffect, useRef, useState } from "react";
import { proxyImageUrl } from "../../utils/imageProxy.js";
import { isCorsSafeImageUrl } from "../../utils/pokemonTheme.ts";

export function resolveDrawerImageAsset(images, mode) {
  return mode === "shiny"
    ? images?.shinyOfficial || images?.shinySprite || images?.official || images?.sprite
    : images?.official || images?.sprite || images?.shinyOfficial || images?.shinySprite;
}

/* ─── Drawer Image ─── */
export default function DrawerImage({ images, mode, onModeChange, onArtworkReady }) {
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
      {proxiedUrl ? (
        <img
          ref={imgRef}
          src={proxiedUrl}
          alt={src.alt || ""}
          crossOrigin={useCors ? "anonymous" : undefined}
          onLoad={handleLoad}
          onError={handleError}
        />
      ) : (
        <span className="drawer-img-empty">暂无图片</span>
      )}
      <div className="drawer-img-toggle">
        <button className={mode === "official" ? "active" : ""} onClick={() => onModeChange("official")}>普通</button>
        <button className={mode === "shiny" ? "active" : ""} onClick={() => onModeChange("shiny")}>闪光</button>
      </div>
    </div>
  );
}
