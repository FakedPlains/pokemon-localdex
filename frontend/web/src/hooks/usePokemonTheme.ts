import { useCallback, useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import {
  buildTypeThemePalette,
  extractThemeFromImageElement,
  pokemonThemeToCssVars,
  type PokemonThemePalette,
} from "../utils/pokemonTheme.ts";

const MAX_CACHE_ENTRIES = 256;
const artworkThemeCache = new Map<string, PokemonThemePalette | null>();

function readCachedPalette(key: string): PokemonThemePalette | null | undefined {
  if (!artworkThemeCache.has(key)) return undefined;
  const value = artworkThemeCache.get(key) ?? null;
  // Refresh insertion order for lightweight LRU behavior
  artworkThemeCache.delete(key);
  artworkThemeCache.set(key, value);
  return value;
}

function writeCachedPalette(key: string, value: PokemonThemePalette | null): void {
  if (artworkThemeCache.has(key)) {
    artworkThemeCache.delete(key);
  } else if (artworkThemeCache.size >= MAX_CACHE_ENTRIES) {
    const oldestKey = artworkThemeCache.keys().next().value;
    if (oldestKey !== undefined) {
      artworkThemeCache.delete(oldestKey);
    }
  }
  artworkThemeCache.set(key, value);
}

export interface UsePokemonThemeOptions {
  primaryType?: string | null;
  secondaryType?: string | null;
  imageUrl?: string | null;
}

export interface UsePokemonThemeResult {
  palette: PokemonThemePalette;
  themeStyle: CSSProperties;
  handleArtworkReady: (img: HTMLImageElement, loadedUrl: string) => void;
}

/**
 * 详情页动态主题 Hook（方案 D：属性色首屏 + 立绘主色渐进增强）：
 * - 首次渲染同步返回当前形态属性色板（无闪烁）
 * - 命中缓存的图片 0ms 同步返回立绘主色
 * - 未命中缓存的图片在加载完成后通过 Canvas 提取主色并平滑过渡；低饱和或跨域受限时自动回退属性色
 */
export function usePokemonTheme({
  primaryType,
  secondaryType,
  imageUrl,
}: UsePokemonThemeOptions): UsePokemonThemeResult {
  const normalizedUrl = (imageUrl || "").trim();
  const cacheKey = normalizedUrl ? `${normalizedUrl}::${secondaryType || ""}` : "";

  const fallbackPalette = useMemo(
    () => buildTypeThemePalette(primaryType, secondaryType),
    [primaryType, secondaryType],
  );

  const [extractedEntry, setExtractedEntry] = useState<{
    key: string;
    palette: PokemonThemePalette | null;
  } | null>(null);

  const activeKeyRef = useRef(cacheKey);
  activeKeyRef.current = cacheKey;
  const cancelPendingExtractRef = useRef<(() => void) | null>(null);

  useEffect(() => {
    return () => {
      cancelPendingExtractRef.current?.();
      cancelPendingExtractRef.current = null;
    };
  }, [cacheKey]);

  const handleArtworkReady = useCallback(
    (img: HTMLImageElement, loadedUrl: string) => {
      if (!normalizedUrl || loadedUrl !== normalizedUrl || !cacheKey) return;
      if (activeKeyRef.current !== cacheKey) return;
      if (artworkThemeCache.has(cacheKey)) return;

      // Defer uncached Canvas pixel sampling to idle time so artwork load never competes
      // with the detail panel's entrance animation on the main thread.
      cancelPendingExtractRef.current?.();
      const run = () => {
        cancelPendingExtractRef.current = null;
        if (activeKeyRef.current !== cacheKey || artworkThemeCache.has(cacheKey)) return;
        const extracted = extractThemeFromImageElement(img, secondaryType);
        writeCachedPalette(cacheKey, extracted);
        if (activeKeyRef.current !== cacheKey) return;
        if (extracted) {
          setExtractedEntry({ key: cacheKey, palette: extracted });
        }
      };

      if (typeof window.requestIdleCallback === "function") {
        const idleId = window.requestIdleCallback(run, { timeout: 260 });
        cancelPendingExtractRef.current = () => window.cancelIdleCallback(idleId);
      } else {
        const timerId = window.setTimeout(run, 0);
        cancelPendingExtractRef.current = () => window.clearTimeout(timerId);
      }
    },
    [normalizedUrl, secondaryType, cacheKey],
  );

  const palette = useMemo<PokemonThemePalette>(() => {
    if (cacheKey) {
      const cached = readCachedPalette(cacheKey);
      if (cached !== undefined) {
        return cached || fallbackPalette;
      }
      if (extractedEntry && extractedEntry.key === cacheKey && extractedEntry.palette) {
        return extractedEntry.palette;
      }
    }
    return fallbackPalette;
  }, [cacheKey, extractedEntry, fallbackPalette]);

  const themeStyle = useMemo<CSSProperties>(
    () => pokemonThemeToCssVars(palette) as CSSProperties,
    [palette],
  );

  return { palette, themeStyle, handleArtworkReady };
}
