import { TYPE_BG_RGB, typeIdToName, typeNameToId } from "@pokemon-localdex/store-types/constants";
import { getApiBaseUrl } from "./runtimeConfig.ts";

export interface RgbColor {
  r: number;
  g: number;
  b: number;
}

export interface HslColor {
  h: number;
  s: number;
  l: number;
}

export type PokemonThemeSource = "artwork" | "type" | "default";

export interface PokemonThemePalette {
  source: PokemonThemeSource;
  accent: string;
  accentStrong: string;
  accentBright: string;
  accentRgb: string;
  glowPrimaryRgb: string;
  glowSecondaryRgb: string;
}

export interface ExtractedArtworkColors {
  primary: RgbColor;
  secondary: RgbColor | null;
}

/** 浅色毛玻璃卡片等效底色，用于保证主题强调色 WCAG AA 对比度 */
const LIGHT_GLASS_BG: RgbColor = { r: 239, g: 244, b: 248 };
const TARGET_CONTRAST = 4.6;
const SAMPLE_SIZE = 48;
const HUE_BINS = 24;
const MIN_OPAQUE_PIXELS = 16;
const MIN_CHROMATIC_PIXELS = 8;
const MIN_CHROMATIC_RATIO = 0.06;

const DEFAULT_PRIMARY_RGB: RgbColor = { r: 15, g: 118, b: 110 };
const DEFAULT_SECONDARY_RGB: RgbColor = { r: 20, g: 184, b: 166 };

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

export function parseRgbString(raw?: string | null): RgbColor | null {
  if (!raw) return null;
  const parts = raw.split(",").map((part) => Number(part.trim()));
  if (parts.length !== 3 || parts.some((n) => !Number.isFinite(n))) return null;
  return {
    r: clamp(Math.round(parts[0]), 0, 255),
    g: clamp(Math.round(parts[1]), 0, 255),
    b: clamp(Math.round(parts[2]), 0, 255),
  };
}

export function formatRgbTriplet(rgb: RgbColor): string {
  return `${clamp(Math.round(rgb.r), 0, 255)}, ${clamp(Math.round(rgb.g), 0, 255)}, ${clamp(Math.round(rgb.b), 0, 255)}`;
}

export function rgbToHex(rgb: RgbColor): string {
  const toHex = (n: number) => clamp(Math.round(n), 0, 255).toString(16).padStart(2, "0");
  return `#${toHex(rgb.r)}${toHex(rgb.g)}${toHex(rgb.b)}`;
}

export function rgbToHsl(rgb: RgbColor): HslColor {
  const r = clamp(rgb.r, 0, 255) / 255;
  const g = clamp(rgb.g, 0, 255) / 255;
  const b = clamp(rgb.b, 0, 255) / 255;
  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  const delta = max - min;
  const l = (max + min) / 2;

  if (delta === 0) {
    return { h: 0, s: 0, l };
  }

  const s = l > 0.5 ? delta / (2 - max - min) : delta / (max + min);
  let h = 0;
  if (max === r) {
    h = ((g - b) / delta + (g < b ? 6 : 0)) * 60;
  } else if (max === g) {
    h = ((b - r) / delta + 2) * 60;
  } else {
    h = ((r - g) / delta + 4) * 60;
  }
  return { h: ((h % 360) + 360) % 360, s, l };
}

export function hslToRgb(hsl: HslColor): RgbColor {
  const h = (((hsl.h % 360) + 360) % 360) / 360;
  const s = clamp(hsl.s, 0, 1);
  const l = clamp(hsl.l, 0, 1);

  if (s === 0) {
    const v = Math.round(l * 255);
    return { r: v, g: v, b: v };
  }

  const q = l < 0.5 ? l * (1 + s) : l + s - l * s;
  const p = 2 * l - q;
  const hue2rgb = (t: number) => {
    let x = t;
    if (x < 0) x += 1;
    if (x > 1) x -= 1;
    if (x < 1 / 6) return p + (q - p) * 6 * x;
    if (x < 1 / 2) return q;
    if (x < 2 / 3) return p + (q - p) * (2 / 3 - x) * 6;
    return p;
  };

  return {
    r: Math.round(hue2rgb(h + 1 / 3) * 255),
    g: Math.round(hue2rgb(h) * 255),
    b: Math.round(hue2rgb(h - 1 / 3) * 255),
  };
}

export function relativeLuminance(rgb: RgbColor): number {
  const linear = (channel: number) => {
    const v = clamp(channel, 0, 255) / 255;
    return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
  };
  return 0.2126 * linear(rgb.r) + 0.7152 * linear(rgb.g) + 0.0722 * linear(rgb.b);
}

export function contrastRatio(a: RgbColor, b: RgbColor): number {
  const la = relativeLuminance(a);
  const lb = relativeLuminance(b);
  const lighter = Math.max(la, lb);
  const darker = Math.min(la, lb);
  return (lighter + 0.05) / (darker + 0.05);
}

/**
 * 将任意基色归一化为浅色玻璃卡片上可读（WCAG AA >= 4.6:1）的强调色，
 * 同时保留其色相，并让低饱和色（如一般/钢系）保持克制质感。
 */
export function normalizeReadableAccent(rgb: RgbColor): RgbColor {
  const hsl = rgbToHsl(rgb);
  const sat = hsl.s < 0.24
    ? clamp(Math.max(hsl.s * 1.4, 0.16), 0.16, 0.34)
    : clamp(hsl.s, 0.44, 0.82);

  let high = clamp(hsl.l, 0.22, 0.56);
  const initial = hslToRgb({ h: hsl.h, s: sat, l: high });
  if (contrastRatio(initial, LIGHT_GLASS_BG) >= TARGET_CONTRAST) {
    return initial;
  }

  let low = 0.14;
  let best = hslToRgb({ h: hsl.h, s: sat, l: low });
  for (let i = 0; i < 14; i++) {
    const mid = (low + high) / 2;
    const candidate = hslToRgb({ h: hsl.h, s: sat, l: mid });
    if (contrastRatio(candidate, LIGHT_GLASS_BG) >= TARGET_CONTRAST) {
      best = candidate;
      low = mid;
    } else {
      high = mid;
    }
  }
  return best;
}

/**
 * 为 Hero 氛围光晕生成明亮柔和的色彩（避免黄色/浅蓝压暗发脏）。
 */
export function normalizeGlowColor(rgb: RgbColor): RgbColor {
  const hsl = rgbToHsl(rgb);
  if (hsl.s < 0.24) {
    return hslToRgb({
      h: hsl.h,
      s: clamp(Math.max(hsl.s * 1.35, 0.18), 0.18, 0.34),
      l: clamp(hsl.l, 0.52, 0.66),
    });
  }
  return hslToRgb({
    h: hsl.h,
    s: clamp(hsl.s, 0.5, 0.86),
    l: clamp(hsl.l, 0.48, 0.64),
  });
}

export function deriveThemePalette(
  primary: RgbColor,
  secondary: RgbColor | null,
  source: PokemonThemeSource,
): PokemonThemePalette {
  const accent = normalizeReadableAccent(primary);
  const accentHsl = rgbToHsl(accent);
  const strong = hslToRgb({
    h: accentHsl.h,
    s: clamp(accentHsl.s + 0.04, 0, 0.9),
    l: clamp(accentHsl.l - 0.06, 0.14, 0.46),
  });
  const bright = hslToRgb({
    h: accentHsl.h,
    s: clamp(accentHsl.s + 0.06, 0, 0.9),
    l: clamp(accentHsl.l + 0.12, 0.36, 0.58),
  });

  const primaryHsl = rgbToHsl(primary);
  const fallbackSecondary = hslToRgb({
    h: (primaryHsl.h + 24) % 360,
    s: primaryHsl.s,
    l: primaryHsl.l,
  });

  const glowPrimary = normalizeGlowColor(primary);
  const glowSecondary = normalizeGlowColor(secondary || fallbackSecondary);

  return {
    source,
    accent: rgbToHex(accent),
    accentStrong: rgbToHex(strong),
    accentBright: rgbToHex(bright),
    accentRgb: formatRgbTriplet(accent),
    glowPrimaryRgb: formatRgbTriplet(glowPrimary),
    glowSecondaryRgb: formatRgbTriplet(glowSecondary),
  };
}

export const DEFAULT_POKEMON_THEME: PokemonThemePalette = deriveThemePalette(
  DEFAULT_PRIMARY_RGB,
  DEFAULT_SECONDARY_RGB,
  "default",
);

export function resolveTypeRgb(typeName?: string | null): RgbColor | null {
  if (!typeName) return null;
  const trimmed = String(typeName).trim();
  if (!trimmed) return null;
  const direct = parseRgbString(TYPE_BG_RGB[trimmed]);
  if (direct) return direct;
  const id = typeNameToId(trimmed);
  if (!id) return null;
  const canonical = typeIdToName(id);
  return parseRgbString(TYPE_BG_RGB[canonical]);
}

export function buildTypeThemePalette(
  primaryType?: string | null,
  secondaryType?: string | null,
): PokemonThemePalette {
  const primaryRgb = resolveTypeRgb(primaryType);
  const secondaryRgb = resolveTypeRgb(secondaryType);
  if (!primaryRgb && !secondaryRgb) {
    return DEFAULT_POKEMON_THEME;
  }
  return deriveThemePalette(primaryRgb || secondaryRgb!, primaryRgb ? secondaryRgb : null, "type");
}

function circularBinDistance(a: number, b: number, total: number): number {
  const diff = Math.abs(a - b);
  return Math.min(diff, total - diff);
}

/**
 * 从 RGBA 像素缓冲区提取宝可梦立绘的主色与可选次色。
 * 当立绘近乎全透明或为黑白灰低饱和度图像时返回 null，交由属性色兜底。
 */
export function extractColorsFromPixels(
  data: Uint8ClampedArray | number[],
  width: number,
  height: number,
): ExtractedArtworkColors | null {
  const totalPixels = Math.min(Math.floor(data.length / 4), Math.max(0, width * height));
  if (totalPixels <= 0) return null;

  const bins = Array.from({ length: HUE_BINS }, () => ({
    weight: 0,
    rSum: 0,
    gSum: 0,
    bSum: 0,
  }));

  let opaqueCount = 0;
  let chromaticCount = 0;

  for (let i = 0; i < totalPixels; i++) {
    const offset = i * 4;
    const a = data[offset + 3];
    if (a < 140) continue;
    opaqueCount += 1;

    const r = data[offset];
    const g = data[offset + 1];
    const b = data[offset + 2];
    const hsl = rgbToHsl({ r, g, b });
    if (hsl.l < 0.12 || hsl.l > 0.9 || hsl.s < 0.18) continue;

    chromaticCount += 1;
    const binIdx = Math.floor(hsl.h / (360 / HUE_BINS)) % HUE_BINS;
    const weight = (0.35 + 0.65 * hsl.s) * Math.max(0.2, 1 - Math.abs(hsl.l - 0.52) * 1.15);
    const bucket = bins[binIdx];
    bucket.weight += weight;
    bucket.rSum += r * weight;
    bucket.gSum += g * weight;
    bucket.bSum += b * weight;
  }

  if (
    opaqueCount < MIN_OPAQUE_PIXELS ||
    chromaticCount < MIN_CHROMATIC_PIXELS ||
    chromaticCount / opaqueCount < MIN_CHROMATIC_RATIO
  ) {
    return null;
  }

  const smoothed = bins.map((_, idx) => {
    const prev = bins[(idx - 1 + HUE_BINS) % HUE_BINS].weight;
    const curr = bins[idx].weight;
    const next = bins[(idx + 1) % HUE_BINS].weight;
    return curr + (prev + next) * 0.5;
  });

  let bestBin = 0;
  let bestScore = -1;
  for (let i = 0; i < HUE_BINS; i++) {
    if (smoothed[i] > bestScore) {
      bestScore = smoothed[i];
      bestBin = i;
    }
  }
  if (bestScore <= 0) return null;

  const averageCluster = (center: number): RgbColor | null => {
    const indices = [
      (center - 1 + HUE_BINS) % HUE_BINS,
      center,
      (center + 1) % HUE_BINS,
    ];
    let wTotal = 0;
    let rSum = 0;
    let gSum = 0;
    let bSum = 0;
    for (const idx of indices) {
      const factor = idx === center ? 1 : 0.45;
      const bucket = bins[idx];
      if (bucket.weight <= 0) continue;
      wTotal += bucket.weight * factor;
      rSum += bucket.rSum * factor;
      gSum += bucket.gSum * factor;
      bSum += bucket.bSum * factor;
    }
    if (wTotal <= 0) return null;
    return {
      r: Math.round(rSum / wTotal),
      g: Math.round(gSum / wTotal),
      b: Math.round(bSum / wTotal),
    };
  };

  const primary = averageCluster(bestBin);
  if (!primary) return null;

  let secondBin = -1;
  let secondScore = 0;
  for (let i = 0; i < HUE_BINS; i++) {
    if (circularBinDistance(i, bestBin, HUE_BINS) < 3) continue;
    if (smoothed[i] > secondScore) {
      secondScore = smoothed[i];
      secondBin = i;
    }
  }

  const secondary =
    secondBin >= 0 && secondScore >= bestScore * 0.18 ? averageCluster(secondBin) : null;

  return { primary, secondary };
}

/**
 * 浏览器端从已加载的 <img> 提取主题色板。
 * 遇到跨域污染、空图或低饱和度图时安全返回 null。
 */
export function extractThemeFromImageElement(
  img: HTMLImageElement | null,
  fallbackSecondaryType?: string | null,
): PokemonThemePalette | null {
  if (!img || !img.complete || img.naturalWidth <= 0 || img.naturalHeight <= 0) {
    return null;
  }
  if (typeof document === "undefined") return null;

  try {
    const canvas = document.createElement("canvas");
    canvas.width = SAMPLE_SIZE;
    canvas.height = SAMPLE_SIZE;
    const ctx = canvas.getContext("2d", { willReadFrequently: true });
    if (!ctx) return null;

    ctx.clearRect(0, 0, SAMPLE_SIZE, SAMPLE_SIZE);
    const scale = Math.min(SAMPLE_SIZE / img.naturalWidth, SAMPLE_SIZE / img.naturalHeight);
    const drawW = Math.max(1, Math.round(img.naturalWidth * scale));
    const drawH = Math.max(1, Math.round(img.naturalHeight * scale));
    const offsetX = Math.floor((SAMPLE_SIZE - drawW) / 2);
    const offsetY = Math.floor((SAMPLE_SIZE - drawH) / 2);
    ctx.drawImage(img, offsetX, offsetY, drawW, drawH);

    const imageData = ctx.getImageData(0, 0, SAMPLE_SIZE, SAMPLE_SIZE);
    const extracted = extractColorsFromPixels(imageData.data, SAMPLE_SIZE, SAMPLE_SIZE);
    if (!extracted) return null;

    const fallbackSecondary = resolveTypeRgb(fallbackSecondaryType);
    return deriveThemePalette(
      extracted.primary,
      extracted.secondary || fallbackSecondary,
      "artwork",
    );
  } catch {
    return null;
  }
}

export function pokemonThemeToCssVars(palette: PokemonThemePalette): Record<string, string> {
  return {
    "--dex-theme": palette.accent,
    "--dex-theme-strong": palette.accentStrong,
    "--dex-theme-bright": palette.accentBright,
    "--dex-theme-rgb": palette.accentRgb,
    "--dex-theme-soft": `rgba(${palette.accentRgb}, 0.10)`,
    "--dex-theme-border": `rgba(${palette.accentRgb}, 0.28)`,
    "--dex-theme-glow-1": palette.glowPrimaryRgb,
    "--dex-theme-glow-2": palette.glowSecondaryRgb,
  };
}

/**
 * 判断图片 URL 是否适合开启 crossOrigin="anonymous" 做 Canvas 取色：
 * 同源地址、data/blob URL 或后端图片代理地址均受控支持 CORS，其余外链不强加 crossOrigin 避免裂图。
 */
export function isCorsSafeImageUrl(url?: string | null, apiBase: string = getApiBaseUrl()): boolean {
  if (!url) return false;
  const trimmed = url.trim();
  if (!trimmed) return false;
  if (
    trimmed.startsWith("/") ||
    trimmed.startsWith("data:") ||
    trimmed.startsWith("blob:")
  ) {
    return true;
  }
  try {
    const parsed = new URL(trimmed);
    if (typeof window !== "undefined" && parsed.origin === window.location.origin) {
      return true;
    }
    const normalizedBase = apiBase.replace(/\/+$/, "");
    if (normalizedBase && trimmed.startsWith(`${normalizedBase}/`)) {
      return true;
    }
    if (parsed.pathname === "/api/image-proxy" || parsed.pathname === "/image-proxy") {
      return true;
    }
  } catch {
    return false;
  }
  return false;
}
