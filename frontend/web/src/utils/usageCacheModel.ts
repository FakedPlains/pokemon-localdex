import type { PokemonUsageData } from "@pokemon-localdex/store-types";

export type UsageFormat = "double" | "single";

export const DEFAULT_USAGE_CACHE_MAX_ENTRIES = 200;
export const DEFAULT_USAGE_CACHE_TTL_MS = 5 * 60_000;

export interface UsageCacheReader {
  has(key: string): boolean;
  get(key: string): PokemonUsageData | null | undefined;
}

export interface UsageCacheStore extends UsageCacheReader {
  set(key: string, value: PokemonUsageData | null): unknown;
}

interface TimedUsageEntry {
  value: PokemonUsageData | null;
  expiresAt: number;
}

/**
 * Bounded LRU + TTL cache for Champions usage lookups.
 * Implements the minimal `has`/`get`/`set` contract shared with `Map` so pure tests
 * and runtime callers share identical lookup logic without unbounded memory growth.
 */
export class BoundedUsageCache implements UsageCacheStore {
  private readonly entries = new Map<string, TimedUsageEntry>();
  private readonly maxEntries: number;
  private readonly ttlMs: number;
  private readonly now: () => number;

  constructor(
    maxEntries = DEFAULT_USAGE_CACHE_MAX_ENTRIES,
    ttlMs = DEFAULT_USAGE_CACHE_TTL_MS,
    now: () => number = Date.now,
  ) {
    this.maxEntries = Math.max(1, maxEntries);
    this.ttlMs = Math.max(1, ttlMs);
    this.now = now;
  }

  get size(): number {
    this.pruneExpired();
    return this.entries.size;
  }

  private pruneExpired(): void {
    const current = this.now();
    for (const [k, entry] of this.entries) {
      if (entry.expiresAt <= current) {
        this.entries.delete(k);
      }
    }
  }

  has(key: string): boolean {
    const entry = this.entries.get(key);
    if (!entry) return false;
    if (entry.expiresAt <= this.now()) {
      this.entries.delete(key);
      return false;
    }
    return true;
  }

  get(key: string): PokemonUsageData | null | undefined {
    const entry = this.entries.get(key);
    if (!entry) return undefined;
    if (entry.expiresAt <= this.now()) {
      this.entries.delete(key);
      return undefined;
    }
    // Promote on hit to preserve LRU eviction order.
    this.entries.delete(key);
    this.entries.set(key, entry);
    return entry.value;
  }

  set(key: string, value: PokemonUsageData | null): this {
    if (this.entries.has(key)) {
      this.entries.delete(key);
    }
    this.entries.set(key, {
      value,
      expiresAt: this.now() + this.ttlMs,
    });
    if (this.entries.size > this.maxEntries) {
      this.pruneExpired();
      while (this.entries.size > this.maxEntries) {
        const oldestKey = this.entries.keys().next().value;
        if (oldestKey === undefined) break;
        this.entries.delete(oldestKey);
      }
    }
    return this;
  }

  clear(): void {
    this.entries.clear();
  }
}

export function buildUsageKey(
  pokemonId: number | null | undefined,
  formId: number | null | undefined,
  seasonId: string,
  format: UsageFormat,
): string {
  if (!pokemonId || !seasonId) return "";
  return `${pokemonId}:${formId ?? "d"}:${seasonId}:${format}`;
}

/**
 * Writes fetched usage data into `cache`. When an unscoped prefetch (`formId == null`)
 * resolves with a concrete `data.formId`, mirrors the entry under the form-scoped key so
 * non-`-f` cards hit cache synchronously once `detail` resolves `defaultFormId`.
 */
export function storePokemonUsageInCache(
  cache: UsageCacheStore,
  pokemonId: number,
  formId: number | null | undefined,
  seasonId: string,
  format: UsageFormat,
  data: PokemonUsageData | null,
): void {
  const key = buildUsageKey(pokemonId, formId, seasonId, format);
  if (key) {
    cache.set(key, data);
  }
  if (!formId && data?.formId) {
    const concreteKey = buildUsageKey(pokemonId, data.formId, seasonId, format);
    if (concreteKey && concreteKey !== key) {
      cache.set(concreteKey, data);
    }
  }
}

/**
 * Reads a cached usage entry for `(pokemonId, formId, seasonId, format)`.
 * Returns `undefined` on cache miss, `null` when confirmed empty, or `PokemonUsageData`.
 * Also recognizes a species-wide cached `null` at the unscoped `:d:` key so unranked
 * species opened from non-`-f` cards never fire a duplicate form-scoped lookup.
 */
export function readCachedPokemonUsage(
  cache: UsageCacheReader,
  pokemonId: number | null | undefined,
  formId: number | null | undefined,
  seasonId: string,
  format: UsageFormat,
): PokemonUsageData | null | undefined {
  const key = buildUsageKey(pokemonId, formId, seasonId, format);
  if (!key) return undefined;
  // Single-step get() avoids TTL TOCTOU between has() and get() on BoundedUsageCache
  // (cached values are always PokemonUsageData | null, never undefined).
  const direct = cache.get(key);
  if (direct !== undefined) return direct;

  if (formId != null) {
    const unscopedKey = buildUsageKey(pokemonId, null, seasonId, format);
    if (unscopedKey) {
      const unscoped = cache.get(unscopedKey);
      if (unscoped !== undefined) {
        // Species-wide empty result proves no form of this species has usage in this season/format.
        if (unscoped === null) return null;
        if (unscoped.formId && Number(unscoped.formId) === Number(formId)) {
          return unscoped;
        }
      }
    }
  }
  return undefined;
}

function lookupFallbackCache(
  cache: UsageCacheReader,
  pokemonId: number,
  fallbackFormId: number,
  seasonId: string,
  format: UsageFormat,
): { found: true; value: PokemonUsageData | null } | { found: false; value: undefined } {
  const fallbackKey = buildUsageKey(pokemonId, fallbackFormId, seasonId, format);
  if (fallbackKey) {
    const cached = cache.get(fallbackKey);
    if (cached !== undefined) {
      return { found: true, value: cached };
    }
  }
  const unscopedKey = buildUsageKey(pokemonId, null, seasonId, format);
  if (unscopedKey) {
    const unscoped = cache.get(unscopedKey);
    if (unscoped !== undefined) {
      if (unscoped === null) {
        return { found: true, value: null };
      }
      // Only treat unscoped data as fallback for `fallbackFormId` if it actually belongs to
      // `fallbackFormId` (or omits `formId` on legacy payloads), preventing multi-form leakage.
      if (!unscoped.formId || Number(unscoped.formId) === Number(fallbackFormId)) {
        return { found: true, value: unscoped };
      }
    }
  }
  return { found: false, value: undefined };
}

export type CachedUsageResolution =
  | { kind: "empty" }
  | {
      kind: "hit";
      key: string;
      usage: PokemonUsageData | null;
      isFallback: boolean;
      isProvisional: false;
    }
  | {
      kind: "provisional";
      key: string;
      warmFallback: PokemonUsageData;
      canFallback: true;
      isFallback: true;
      isProvisional: true;
    }
  | {
      kind: "miss";
      key: string;
      canFallback: boolean;
      warmFallback: null;
      isFallback: false;
      isProvisional: false;
    };

/**
 * Pure cache resolution shared by `usePokemonUsage`'s effect and render-time fast path.
 * Distinguishes confirmed cache hits (`isProvisional: false`) from optimistic warm-fallback
 * placeholders while background verification of an alternate form is still in flight
 * (`isProvisional: true`), so callers can avoid skeleton flashes without prematurely locking
 * form-specific auto-fill loadouts.
 */
export function resolveCachedPokemonUsage(
  cache: UsageCacheReader,
  pokemonId: number | null | undefined,
  formId: number | null | undefined,
  seasonId: string,
  format: UsageFormat,
  fallbackFormId?: number | null,
): CachedUsageResolution {
  const key = buildUsageKey(pokemonId, formId, seasonId, format);
  if (!key || !pokemonId) return { kind: "empty" };

  const canFallback =
    fallbackFormId != null &&
    Number(fallbackFormId) !== Number(formId);

  const cached = cache.get(key);
  if (cached !== undefined) {
    if (cached) {
      return { kind: "hit", key, usage: cached, isFallback: false, isProvisional: false };
    }
    if (!canFallback) {
      return { kind: "hit", key, usage: null, isFallback: false, isProvisional: false };
    }
    const fb = lookupFallbackCache(cache, pokemonId, fallbackFormId!, seasonId, format);
    if (fb.found) {
      return {
        kind: "hit",
        key,
        usage: fb.value,
        isFallback: Boolean(fb.value),
        isProvisional: false,
      };
    }
    return { kind: "miss", key, canFallback: true, warmFallback: null, isFallback: false, isProvisional: false };
  }

  // Species-wide empty result cached at `:d:` means no form has usage in this season/format.
  const unscopedKey = buildUsageKey(pokemonId, null, seasonId, format);
  if (unscopedKey && cache.get(unscopedKey) === null) {
    return { kind: "hit", key, usage: null, isFallback: false, isProvisional: false };
  }

  if (canFallback) {
    const fb = lookupFallbackCache(cache, pokemonId, fallbackFormId!, seasonId, format);
    if (fb.found && fb.value) {
      return {
        kind: "provisional",
        key,
        warmFallback: fb.value,
        canFallback: true,
        isFallback: true,
        isProvisional: true,
      };
    }
  }

  return { kind: "miss", key, canFallback, warmFallback: null, isFallback: false, isProvisional: false };
}
