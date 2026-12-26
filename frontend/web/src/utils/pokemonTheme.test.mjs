import test from "node:test";
import assert from "node:assert/strict";
import {
  DEFAULT_POKEMON_THEME,
  buildTypeThemePalette,
  contrastRatio,
  deriveThemePalette,
  extractColorsFromPixels,
  isCorsSafeImageUrl,
  normalizeReadableAccent,
  pokemonThemeToCssVars,
} from "./pokemonTheme.ts";

const LIGHT_GLASS_BG = { r: 239, g: 244, b: 248 };
const WHITE = { r: 255, g: 255, b: 255 };

function hexToRgb(hex) {
  const clean = hex.replace("#", "");
  return {
    r: parseInt(clean.slice(0, 2), 16),
    g: parseInt(clean.slice(2, 4), 16),
    b: parseInt(clean.slice(4, 6), 16),
  };
}

function makeSolidBuffer(width, height, r, g, b, a = 255) {
  const buf = new Uint8ClampedArray(width * height * 4);
  for (let i = 0; i < width * height; i++) {
    buf[i * 4] = r;
    buf[i * 4 + 1] = g;
    buf[i * 4 + 2] = b;
    buf[i * 4 + 3] = a;
  }
  return buf;
}

test("normalizeReadableAccent enforces WCAG AA contrast on light glass for bright hues", () => {
  const brightSamples = [
    { name: "electric yellow", rgb: { r: 255, g: 214, b: 40 } },
    { name: "ice cyan", rgb: { r: 120, g: 225, b: 255 } },
    { name: "fairy pink", rgb: { r: 255, g: 170, b: 255 } },
    { name: "grass lime", rgb: { r: 120, g: 215, b: 85 } },
    { name: "normal beige", rgb: { r: 187, g: 187, b: 170 } },
  ];

  for (const sample of brightSamples) {
    const normalized = normalizeReadableAccent(sample.rgb);
    const onLight = contrastRatio(normalized, LIGHT_GLASS_BG);
    const whiteOnAccent = contrastRatio(normalized, WHITE);
    assert.ok(onLight >= 4.5, `${sample.name} contrast on light glass (${onLight.toFixed(2)}) < 4.5`);
    assert.ok(whiteOnAccent >= 4.5, `${sample.name} white-on-accent contrast (${whiteOnAccent.toFixed(2)}) < 4.5`);
  }
});

test("buildTypeThemePalette maps single and dual types and falls back to default", () => {
  const fireFly = buildTypeThemePalette("火", "飞行");
  assert.equal(fireFly.source, "type");
  assert.notEqual(fireFly.glowPrimaryRgb, fireFly.glowSecondaryRgb);
  assert.ok(contrastRatio(hexToRgb(fireFly.accent), LIGHT_GLASS_BG) >= 4.5);

  const electric = buildTypeThemePalette("电", null);
  assert.equal(electric.source, "type");
  assert.ok(contrastRatio(hexToRgb(electric.accent), LIGHT_GLASS_BG) >= 4.5);

  const fallback = buildTypeThemePalette("", null);
  assert.deepEqual(fallback, DEFAULT_POKEMON_THEME);
});

test("extractColorsFromPixels picks dominant and distinct secondary hue while ignoring white/transparent", () => {
  const width = 16;
  const height = 16;
  const buf = new Uint8ClampedArray(width * height * 4);

  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const idx = (y * width + x) * 4;
      if (y < 4) {
        // Transparent margin
        buf[idx + 3] = 0;
      } else if (y < 6) {
        // Pure white highlight
        buf[idx] = 255;
        buf[idx + 1] = 255;
        buf[idx + 2] = 255;
        buf[idx + 3] = 255;
      } else if (x < 11) {
        // Dominant emerald green (Rayquaza-like)
        buf[idx] = 42;
        buf[idx + 1] = 178;
        buf[idx + 2] = 92;
        buf[idx + 3] = 255;
      } else {
        // Distinct golden yellow accent
        buf[idx] = 242;
        buf[idx + 1] = 196;
        buf[idx + 2] = 44;
        buf[idx + 3] = 255;
      }
    }
  }

  const extracted = extractColorsFromPixels(buf, width, height);
  assert.ok(extracted, "expected extracted palette");
  assert.ok(extracted.primary.g > extracted.primary.r && extracted.primary.g > extracted.primary.b);
  assert.ok(extracted.secondary, "expected secondary accent");
  assert.ok(extracted.secondary.r > 200 && extracted.secondary.g > 150);
});

test("extractColorsFromPixels returns null for monochrome black/white/gray artwork", () => {
  const whiteBuf = makeSolidBuffer(12, 12, 245, 245, 245, 255);
  const grayBuf = makeSolidBuffer(12, 12, 128, 130, 126, 255);
  const darkBuf = makeSolidBuffer(12, 12, 22, 22, 24, 255);

  assert.equal(extractColorsFromPixels(whiteBuf, 12, 12), null);
  assert.equal(extractColorsFromPixels(grayBuf, 12, 12), null);
  assert.equal(extractColorsFromPixels(darkBuf, 12, 12), null);
});

test("pokemonThemeToCssVars produces complete scoped CSS variable map", () => {
  const palette = deriveThemePalette({ r: 230, g: 90, b: 40 }, { r: 80, g: 145, b: 245 }, "artwork");
  const vars = pokemonThemeToCssVars(palette);
  assert.equal(vars["--dex-theme"], palette.accent);
  assert.equal(vars["--dex-theme-strong"], palette.accentStrong);
  assert.equal(vars["--dex-theme-bright"], palette.accentBright);
  assert.equal(vars["--dex-theme-rgb"], palette.accentRgb);
  assert.equal(vars["--dex-theme-glow-1"], palette.glowPrimaryRgb);
  assert.equal(vars["--dex-theme-glow-2"], palette.glowSecondaryRgb);
  assert.ok(vars["--dex-theme-soft"].startsWith("rgba("));
  assert.ok(vars["--dex-theme-border"].startsWith("rgba("));
});

test("isCorsSafeImageUrl allows proxied, relative, and data URLs while skipping arbitrary third-party hosts", () => {
  assert.equal(isCorsSafeImageUrl("/api/image-proxy?url=https%3A%2F%2Fs1.52poke.com%2Fa.png", ""), true);
  assert.equal(isCorsSafeImageUrl("https://api.example.com/api/image-proxy?url=abc", "https://api.example.com"), true);
  assert.equal(isCorsSafeImageUrl("data:image/png;base64,abc", ""), true);
  assert.equal(isCorsSafeImageUrl("https://other-cdn.example.net/pic.png", "https://api.example.com"), false);
});
