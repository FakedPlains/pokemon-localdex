import {
  buildCanonicalUrl,
  getSeoEntry,
} from "../seo/routes.js";

export type RouteKey =
  | "pokedex"
  | "moves"
  | "abilities"
  | "items"
  | "field-effects"
  | "teams"
  | "damage";

export interface PokemonRouteTarget {
  id: string | null;
  formId: number | null;
}

export interface ParsedLocationState {
  route: RouteKey;
  isRoot: boolean;
  isUnknownPath: boolean;
  legacyTypeChart: boolean;
  pokemonTarget: PokemonRouteTarget;
}

export const ROUTE_CHANGE_EVENT = "localdex-route-change";

const VALID_ROUTE_KEYS = new Set<RouteKey>([
  "pokedex",
  "moves",
  "abilities",
  "items",
  "field-effects",
  "teams",
  "damage",
]);

function splitPathAndSearch(rawPath: string): { pathname: string; search: string } {
  const qIdx = rawPath.indexOf("?");
  if (qIdx < 0) {
    return { pathname: rawPath, search: "" };
  }
  return {
    pathname: rawPath.slice(0, qIdx),
    search: rawPath.slice(qIdx),
  };
}

function normalizePathname(pathname: string): string {
  const trimmed = (pathname || "/").trim();
  // Collapse leading slashes so protocol-relative paths like "//evil.com" cannot
  // survive legacy "#//evil.com" migration and trigger history.replaceState SecurityError.
  const withSingleLeadingSlash = `/${trimmed}`.replace(/^\/+/, "/");
  // Strip trailing slashes except for root "/" so /damage/ and /damage resolve identically.
  const normalized =
    withSingleLeadingSlash.length > 1
      ? withSingleLeadingSlash.replace(/\/+$/, "")
      : withSingleLeadingSlash;
  return normalized || "/";
}

function parsePokemonTargetFromSearch(search: string): PokemonRouteTarget {
  if (!search) return { id: null, formId: null };
  const params = new URLSearchParams(search);
  const id = params.get("id") || null;
  const rawFormId = params.get("formId");
  const formId = rawFormId && /^\d+$/.test(rawFormId) ? Number(rawFormId) : null;
  return { id, formId };
}

/**
 * Resolves a legacy hash URL (e.g. "#/pokemon?id=812&formId=1", "#/ko", "#/typechart")
 * into its normalized History path + query string. Returns null for non-route hashes.
 */
export function resolveLegacyHashUrl(hash: string): {
  targetUrl: string;
  legacyTypeChart: boolean;
} | null {
  if (!hash || !hash.startsWith("#/")) return null;
  const raw = hash.slice(1); // Keep leading "/"
  const { pathname, search } = splitPathAndSearch(raw);
  const normalized = normalizePathname(pathname);
  const firstSegment = normalized.slice(1).split("/")[0];

  if (!firstSegment) {
    return { targetUrl: `/${search}`, legacyTypeChart: false };
  }
  if (firstSegment === "typechart") {
    return { targetUrl: "/pokedex", legacyTypeChart: true };
  }
  if (firstSegment === "ko") {
    return { targetUrl: `/damage${search}`, legacyTypeChart: false };
  }
  return { targetUrl: `${normalized}${search}`, legacyTypeChart: false };
}

/**
 * Pure location parser used by both runtime routing and unit tests.
 * Prefers legacy "#/" hash when present so initial mount stays consistent before replaceState.
 */
export function parseLocationState(
  pathname: string,
  search = "",
  hash = "",
): ParsedLocationState {
  let effectivePath = normalizePathname(pathname);
  let effectiveSearch = search || "";
  let legacyTypeChart = false;

  const legacy = resolveLegacyHashUrl(hash);
  if (legacy) {
    const split = splitPathAndSearch(legacy.targetUrl);
    effectivePath = normalizePathname(split.pathname);
    effectiveSearch = split.search;
    legacyTypeChart = legacy.legacyTypeChart;
  }

  if (effectivePath === "/" || effectivePath === "/index.html") {
    return {
      route: "pokedex",
      isRoot: true,
      isUnknownPath: false,
      legacyTypeChart,
      pokemonTarget: { id: null, formId: null },
    };
  }

  const segments = effectivePath.slice(1).split("/").filter(Boolean);
  const key = segments[0] || "";
  const hasExtraSegments = segments.length > 1;

  if (key === "typechart" && !hasExtraSegments) {
    return {
      route: "pokedex",
      isRoot: false,
      isUnknownPath: false,
      legacyTypeChart: true,
      pokemonTarget: { id: null, formId: null },
    };
  }

  if (key === "ko" && !hasExtraSegments) {
    return {
      route: "damage",
      isRoot: false,
      isUnknownPath: false,
      legacyTypeChart: false,
      pokemonTarget: { id: null, formId: null },
    };
  }

  if (key === "pokemon" && !hasExtraSegments) {
    return {
      route: "pokedex",
      isRoot: false,
      isUnknownPath: false,
      legacyTypeChart: false,
      pokemonTarget: parsePokemonTargetFromSearch(effectiveSearch),
    };
  }

  if (VALID_ROUTE_KEYS.has(key as RouteKey) && !hasExtraSegments) {
    return {
      route: key as RouteKey,
      isRoot: false,
      isUnknownPath: false,
      legacyTypeChart: false,
      pokemonTarget: { id: null, formId: null },
    };
  }

  return {
    route: "pokedex",
    isRoot: false,
    isUnknownPath: true,
    legacyTypeChart: false,
    pokemonTarget: { id: null, formId: null },
  };
}

export function getCurrentLocationState(): ParsedLocationState {
  if (typeof window === "undefined") {
    return parseLocationState("/");
  }
  return parseLocationState(
    window.location.pathname,
    window.location.search,
    window.location.hash,
  );
}

function safeReplaceState(targetUrl: string): boolean {
  try {
    window.history.replaceState(null, "", targetUrl);
    return true;
  } catch {
    // Guard against restricted WebViews or unexpected cross-origin URL rejections.
    return false;
  }
}

/**
 * Migrates legacy "#/..." hash links and "/ko" / "/typechart" aliases into canonical
 * History paths via history.replaceState without reloading the page.
 */
export function migrateLegacyUrl(): { migrated: boolean; legacyTypeChart: boolean } {
  if (typeof window === "undefined") {
    return { migrated: false, legacyTypeChart: false };
  }

  const legacyHash = resolveLegacyHashUrl(window.location.hash);
  if (legacyHash) {
    const ok = safeReplaceState(legacyHash.targetUrl);
    return { migrated: ok, legacyTypeChart: legacyHash.legacyTypeChart };
  }

  const normalized = normalizePathname(window.location.pathname);
  if (normalized === "/ko") {
    const ok = safeReplaceState(`/damage${window.location.search}`);
    return { migrated: ok, legacyTypeChart: false };
  }
  if (normalized === "/typechart") {
    const ok = safeReplaceState("/pokedex");
    return { migrated: ok, legacyTypeChart: true };
  }
  if (normalized === "/index.html") {
    const ok = safeReplaceState(`/${window.location.search}`);
    return { migrated: ok, legacyTypeChart: false };
  }

  return { migrated: false, legacyTypeChart: false };
}

export function parseExpandFromLocation(search = "", hash = ""): string | null {
  if (search) {
    const val = new URLSearchParams(search).get("expand");
    if (val) return val;
  }
  if (hash) {
    const qIdx = hash.indexOf("?");
    if (qIdx >= 0) {
      const val = new URLSearchParams(hash.slice(qIdx)).get("expand");
      if (val) return val;
    }
  }
  return null;
}

export function parseExpandParam(): string | null {
  if (typeof window === "undefined") return null;
  return parseExpandFromLocation(window.location.search, window.location.hash);
}

export function parsePokemonTargetFromLocation(): PokemonRouteTarget {
  if (typeof window === "undefined") return { id: null, formId: null };
  return getCurrentLocationState().pokemonTarget;
}

export function buildPokemonPath(
  pokemonId: string | number | null | undefined,
  formId?: string | number | null,
): string {
  if (!pokemonId) return "/pokedex";
  const base = `/pokemon?id=${encodeURIComponent(String(pokemonId))}`;
  return formId ? `${base}&formId=${encodeURIComponent(String(formId))}` : base;
}

export function buildExpandPath(
  routeKey: Extract<RouteKey, "moves" | "abilities" | "items" | "field-effects">,
  id?: string | number | null,
): string {
  return id ? `/${routeKey}?expand=${encodeURIComponent(String(id))}` : `/${routeKey}`;
}

export function normalizeTargetUrl(to: string): string {
  const legacy = resolveLegacyHashUrl(to);
  if (legacy) return legacy.targetUrl;
  const { pathname, search } = splitPathAndSearch(to);
  return `${normalizePathname(pathname)}${search}`;
}

/**
 * Navigates inside the SPA using the History API and notifies route subscribers.
 */
export function navigate(to: string, options: { replace?: boolean } = {}): void {
  if (typeof window === "undefined") return;
  const targetUrl = normalizeTargetUrl(to);
  const currentUrl = `${window.location.pathname}${window.location.search}${window.location.hash}`;
  if (targetUrl === currentUrl) {
    return;
  }
  if (options.replace) {
    window.history.replaceState(null, "", targetUrl);
  } else {
    window.history.pushState(null, "", targetUrl);
  }
  window.dispatchEvent(new Event(ROUTE_CHANGE_EVENT));
}

/**
 * Replaces the current URL without broadcasting a route-change event
 * (used when cleaning one-shot query params such as ?expand= or /pokemon?id=).
 */
export function replaceLocationPath(path: string): void {
  if (typeof window === "undefined") return;
  const targetUrl = normalizeTargetUrl(path);
  const currentUrl = `${window.location.pathname}${window.location.search}${window.location.hash}`;
  if (targetUrl !== currentUrl) {
    window.history.replaceState(null, "", targetUrl);
  }
}

export function clearLocationSearch(): void {
  if (typeof window === "undefined") return;
  if (window.location.search || window.location.hash.includes("?")) {
    window.history.replaceState(null, "", normalizePathname(window.location.pathname));
  }
}

export function subscribeRouteChange(listener: () => void): () => void {
  if (typeof window === "undefined") return () => {};
  window.addEventListener("popstate", listener);
  window.addEventListener("hashchange", listener);
  window.addEventListener(ROUTE_CHANGE_EVENT, listener);
  return () => {
    window.removeEventListener("popstate", listener);
    window.removeEventListener("hashchange", listener);
    window.removeEventListener(ROUTE_CHANGE_EVENT, listener);
  };
}

/**
 * Intercepts unmodified primary-button clicks on same-origin SPA links (<a href="/...">)
 * so semantic anchor tags navigate without full page reloads while preserving native
 * new-tab / copy-link behavior and crawler link discovery.
 */
export function handleSpaLinkClick(event: {
  defaultPrevented: boolean;
  button: number;
  metaKey: boolean;
  ctrlKey: boolean;
  shiftKey: boolean;
  altKey: boolean;
  target: EventTarget | null;
  preventDefault: () => void;
}): void {
  if (
    event.defaultPrevented ||
    event.button !== 0 ||
    event.metaKey ||
    event.ctrlKey ||
    event.shiftKey ||
    event.altKey
  ) {
    return;
  }

  const targetEl = event.target as HTMLElement | null;
  const anchor = targetEl?.closest?.("a[href]") as HTMLAnchorElement | null;
  if (!anchor) return;

  const targetAttr = anchor.getAttribute("target");
  if ((targetAttr && targetAttr !== "_self") || anchor.hasAttribute("download")) {
    return;
  }

  const rawHref = anchor.getAttribute("href");
  if (!rawHref) return;

  // Legacy "#/..." anchors are transparently routed via History API.
  if (rawHref.startsWith("#/")) {
    event.preventDefault();
    navigate(rawHref);
    return;
  }

  // Leave pure fragment anchors (#section), mailto:, tel:, and javascript: untouched.
  if (rawHref.startsWith("#") || /^[a-z][a-z0-9+.-]*:/i.test(rawHref)) {
    // Same-origin http(s) links still get checked below; non-http schemes exit early.
    if (!/^https?:/i.test(rawHref)) return;
  }

  let parsed: URL;
  try {
    parsed = new URL(anchor.href, window.location.origin);
  } catch {
    return;
  }

  if (parsed.origin !== window.location.origin) return;
  // Never hijack static asset or API endpoints.
  if (parsed.pathname.startsWith("/api/") || parsed.pathname.startsWith("/assets/")) {
    return;
  }

  event.preventDefault();
  navigate(`${parsed.pathname}${parsed.search}`);
}

function upsertMetaTag(attr: "name" | "property", key: string, content: string): void {
  let el = document.head.querySelector(`meta[${attr}="${key}"]`) as HTMLMetaElement | null;
  if (!el) {
    el = document.createElement("meta");
    el.setAttribute(attr, key);
    document.head.appendChild(el);
  }
  el.setAttribute("content", content);
}

function removeMetaTag(attr: "name" | "property", key: string): void {
  const el = document.head.querySelector(`meta[${attr}="${key}"]`);
  if (el) el.remove();
}

function upsertCanonicalLink(href: string): void {
  let el = document.head.querySelector('link[rel="canonical"]') as HTMLLinkElement | null;
  if (!el) {
    el = document.createElement("link");
    el.setAttribute("rel", "canonical");
    document.head.appendChild(el);
  }
  el.setAttribute("href", href);
}

/**
 * Synchronizes document title, meta description, canonical URL, Open Graph tags,
 * and robots directives with the active route. Marks unknown paths as noindex
 * to prevent Soft 404 index pollution on SPA fallback routes.
 */
export function applyRouteSeoMeta(
  route: RouteKey,
  options: { isRoot?: boolean; isUnknownPath?: boolean } = {},
): void {
  if (typeof document === "undefined") return;
  const entry = getSeoEntry(route, Boolean(options.isRoot));
  const canonicalUrl = buildCanonicalUrl(entry.path);
  const ogTitle = entry.ogTitle || entry.title;
  const ogDescription = entry.ogDescription || entry.description;

  document.title = entry.title;
  upsertMetaTag("name", "description", entry.description);
  upsertMetaTag("name", "keywords", entry.keywords);
  upsertCanonicalLink(canonicalUrl);
  upsertMetaTag("property", "og:title", ogTitle);
  upsertMetaTag("property", "og:description", ogDescription);
  upsertMetaTag("property", "og:url", canonicalUrl);
  upsertMetaTag("name", "twitter:title", ogTitle);
  upsertMetaTag("name", "twitter:description", ogDescription);

  if (options.isUnknownPath) {
    upsertMetaTag("name", "robots", "noindex, follow");
  } else {
    removeMetaTag("name", "robots");
  }
}
