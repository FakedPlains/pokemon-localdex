import { useEffect, useState } from "react";
import type { PokemonUsageData } from "@pokemon-localdex/store-types";
import { unifiedApi } from "../utils/api.js";

export function buildUsageKey(
  pokemonId: number | null | undefined,
  formId: number | null | undefined,
  seasonId: string,
  format: "double" | "single",
): string {
  if (!pokemonId || !seasonId) return "";
  return `${pokemonId}:${formId ?? "d"}:${seasonId}:${format}`;
}

interface UsePokemonUsageResult {
  usage: PokemonUsageData | null;
  loading: boolean;
  error: string | null;
  /** 最近一次已落定（成功或失败）的请求键，供调用方防止切形态竞态串数据 */
  settledKey: string;
  /** 当前形态无独立使用率数据时，是否已回退为默认形态的使用率 */
  isFallback: boolean;
}

/** 按 (pokemonId, formId, seasonId, format) 缓存已获取的使用率（含 null 空结果），切形态回退默认形态时免重复请求 */
const usageCache = new Map<string, PokemonUsageData | null>();

const NO_USAGE_MSG = "当前形态在此赛季暂无对战数据";

function formatUsageError(err: unknown): string {
  return err instanceof Error && err.message ? err.message : "加载对战数据失败";
}

export function getCachedPokemonUsage(
  pokemonId: number | null | undefined,
  formId: number | null | undefined,
  seasonId: string,
  format: "double" | "single",
): PokemonUsageData | null | undefined {
  const key = buildUsageKey(pokemonId, formId, seasonId, format);
  if (!key || !usageCache.has(key)) return undefined;
  return usageCache.get(key) ?? null;
}

async function fetchUsage(
  pokemonId: number,
  formId: number | null | undefined,
  seasonId: string,
  format: "double" | "single",
  signal?: AbortSignal,
): Promise<PokemonUsageData | null> {
  const key = buildUsageKey(pokemonId, formId, seasonId, format);
  if (usageCache.has(key)) return usageCache.get(key) ?? null;
  const params = new URLSearchParams({ seasonId, format });
  if (formId) params.set("formId", String(formId));
  const resp = await unifiedApi<PokemonUsageData | null>(`/pokemon/${pokemonId}/usage?${params.toString()}`, { signal });
  const data = resp.data ?? null;
  usageCache.set(key, data);
  return data;
}

/**
 * Prefetches usage data into `usageCache` in parallel with Pokémon summary fetch
 * so item-driven forms (Mega/Primal/Masks/etc.) resolve before first paint without flashing.
 */
export function prefetchPokemonUsage(
  pokemonId: number,
  formId: number | null | undefined,
  seasonId: string,
  format: "double" | "single",
  signal?: AbortSignal,
): Promise<PokemonUsageData | null> {
  if (!pokemonId || !seasonId) return Promise.resolve(null);
  return fetchUsage(pokemonId, formId, seasonId, format, signal);
}

/**
 * 按赛季、赛制、形态读取单只宝可梦的 Champions 使用率。未选赛季时不请求。
 * 若传入 `fallbackFormId` 且目标形态查不到使用率，自动回退读取默认形态的使用率；
 * 当默认形态已缓存而目标形态首次查询时，先无缝展示回退数据并在后台静默校验独立形态数据，消除二次加载闪动。
 */
export function usePokemonUsage(
  pokemonId: number | null | undefined,
  formId: number | null | undefined,
  seasonId: string,
  format: "double" | "single",
  fallbackFormId?: number | null,
): UsePokemonUsageResult {
  const [usage, setUsage] = useState<PokemonUsageData | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [settledKey, setSettledKey] = useState("");
  const [isFallback, setIsFallback] = useState(false);

  useEffect(() => {
    const key = buildUsageKey(pokemonId, formId, seasonId, format);
    if (!key || !pokemonId) {
      setUsage(null);
      setError(null);
      setLoading(false);
      setSettledKey("");
      setIsFallback(false);
      return;
    }

    let cancelled = false;
    const canFallback =
      fallbackFormId != null &&
      Number(fallbackFormId) !== Number(formId);
    const fallbackKey = canFallback ? buildUsageKey(pokemonId, fallbackFormId, seasonId, format) : "";
    const defaultUnscopedKey = canFallback ? buildUsageKey(pokemonId, null, seasonId, format) : "";
    const warmFallbackData =
      (fallbackKey && usageCache.has(fallbackKey) ? usageCache.get(fallbackKey) : undefined) ??
      (defaultUnscopedKey && usageCache.has(defaultUnscopedKey) ? usageCache.get(defaultUnscopedKey) : undefined);

    // Resolve synchronously from cache (including cached null -> cached fallback form) to avoid a 1-frame loading flash.
    if (usageCache.has(key)) {
      const cached = usageCache.get(key) ?? null;
      if (cached) {
        setUsage(cached);
        setError(null);
        setLoading(false);
        setSettledKey(key);
        setIsFallback(false);
        return;
      }
      if (!canFallback) {
        setUsage(null);
        setError(NO_USAGE_MSG);
        setLoading(false);
        setSettledKey(key);
        setIsFallback(false);
        return;
      }
      if (warmFallbackData !== undefined) {
        setUsage(warmFallbackData);
        setError(warmFallbackData ? null : NO_USAGE_MSG);
        setLoading(false);
        setSettledKey(key);
        setIsFallback(Boolean(warmFallbackData));
        return;
      }
    }

    // When switching to an item-bound/Mega form whose base form usage is already warm in cache,
    // display the fallback immediately with loading=false and verify form-specific usage silently
    // in the background so the rank chart and loadout presets never blink back to skeletons.
    const hasWarmFallback = Boolean(warmFallbackData);
    if (hasWarmFallback) {
      setUsage(warmFallbackData ?? null);
      setError(null);
      setLoading(false);
      setSettledKey(key);
      setIsFallback(true);
    } else {
      setError(null);
      setLoading(true);
      setIsFallback(false);
    }

    (async () => {
      try {
        const data = await fetchUsage(pokemonId, formId, seasonId, format);
        if (data) {
          if (!cancelled) {
            setUsage(data);
            setError(null);
            setLoading(false);
            setSettledKey(key);
            setIsFallback(false);
          }
          return;
        }

        if (canFallback) {
          const fallbackData = warmFallbackData ?? await fetchUsage(pokemonId, fallbackFormId, seasonId, format);
          if (fallbackData) {
            if (!cancelled) {
              setUsage(fallbackData);
              setError(null);
              setLoading(false);
              setSettledKey(key);
              setIsFallback(true);
            }
            return;
          }
        }

        if (!cancelled) {
          setUsage(null);
          setError(NO_USAGE_MSG);
          setLoading(false);
          setSettledKey(key);
          setIsFallback(false);
        }
      } catch (err: unknown) {
        if (!cancelled && !hasWarmFallback) {
          setUsage(null);
          setError(formatUsageError(err));
          setLoading(false);
          setSettledKey(key);
          setIsFallback(false);
        }
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [pokemonId, formId, seasonId, format, fallbackFormId]);

  // Render-time synchronous cache resolution: when pokemonId/formId/season/format just changed
  // and `usageCache` already holds the prefetched or fallback entry, return it on the very first
  // paint instead of waiting one commit for useEffect (eliminates 1-frame UsageRankSkeleton flash).
  const expectedKey = buildUsageKey(pokemonId, formId, seasonId, format);
  if (expectedKey && pokemonId && settledKey !== expectedKey) {
    const canFallback =
      fallbackFormId != null &&
      Number(fallbackFormId) !== Number(formId);
    const fallbackKey = canFallback ? buildUsageKey(pokemonId, fallbackFormId, seasonId, format) : "";
    const defaultUnscopedKey = canFallback ? buildUsageKey(pokemonId, null, seasonId, format) : "";
    const warmFallbackData =
      (fallbackKey && usageCache.has(fallbackKey) ? usageCache.get(fallbackKey) : undefined) ??
      (defaultUnscopedKey && usageCache.has(defaultUnscopedKey) ? usageCache.get(defaultUnscopedKey) : undefined);

    if (usageCache.has(expectedKey)) {
      const cached = usageCache.get(expectedKey) ?? null;
      if (cached) {
        return { usage: cached, loading: false, error: null, settledKey: expectedKey, isFallback: false };
      }
      if (!canFallback) {
        return { usage: null, loading: false, error: NO_USAGE_MSG, settledKey: expectedKey, isFallback: false };
      }
      if (warmFallbackData !== undefined) {
        return {
          usage: warmFallbackData,
          loading: false,
          error: warmFallbackData ? null : NO_USAGE_MSG,
          settledKey: expectedKey,
          isFallback: Boolean(warmFallbackData),
        };
      }
    } else if (warmFallbackData) {
      return {
        usage: warmFallbackData,
        loading: false,
        error: null,
        settledKey: expectedKey,
        isFallback: true,
      };
    }
  }

  return { usage, loading, error, settledKey, isFallback };
}
