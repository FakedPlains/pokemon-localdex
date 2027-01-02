import { useEffect, useState } from "react";
import type { PokemonUsageData } from "@pokemon-localdex/store-types";
import { unifiedApi } from "../utils/api.ts";
import { isAbortError } from "../utils/latestRequest.ts";
import {
  BoundedUsageCache,
  buildUsageKey,
  readCachedPokemonUsage,
  resolveCachedPokemonUsage,
  storePokemonUsageInCache,
  type UsageFormat,
} from "../utils/usageCacheModel.ts";

export { buildUsageKey };

interface UsePokemonUsageResult {
  usage: PokemonUsageData | null;
  loading: boolean;
  error: string | null;
  /** 最近一次已落定（或乐观回退展示中）的请求键，供调用方防止切形态竞态串数据 */
  settledKey: string;
  /** 当前形态无独立使用率数据时，是否已回退为默认形态的使用率 */
  isFallback: boolean;
  /** 是否正处于「先展示默认形态乐观回退、后台仍在校验独立形态数据」的过渡态；此时不应锁死自动配装 */
  isProvisional: boolean;
}

/** 按 (pokemonId, formId, seasonId, format) 有界 LRU + TTL 缓存已获取的使用率（含 null 空结果） */
const usageCache = new BoundedUsageCache();
/** 正在进行中的无 formId 并行预取（key = :d:），供随后落定 defaultFormId 的 usePokemonUsage 复用，避免并发重复请求 */
const inFlightUnscoped = new Map<string, Promise<PokemonUsageData | null>>();

const NO_USAGE_MSG = "当前形态在此赛季暂无对战数据";

function formatUsageError(err: unknown): string {
  return err instanceof Error && err.message ? err.message : "加载对战数据失败";
}

export function getCachedPokemonUsage(
  pokemonId: number | null | undefined,
  formId: number | null | undefined,
  seasonId: string,
  format: UsageFormat,
): PokemonUsageData | null | undefined {
  return readCachedPokemonUsage(usageCache, pokemonId, formId, seasonId, format);
}

async function fetchUsage(
  pokemonId: number,
  formId: number | null | undefined,
  seasonId: string,
  format: UsageFormat,
  signal?: AbortSignal,
): Promise<PokemonUsageData | null> {
  const cached = readCachedPokemonUsage(usageCache, pokemonId, formId, seasonId, format);
  if (cached !== undefined) return cached;

  const key = buildUsageKey(pokemonId, formId, seasonId, format);
  const params = new URLSearchParams({ seasonId, format });
  if (formId) params.set("formId", String(formId));
  const reqPromise = unifiedApi<PokemonUsageData | null>(
    `/pokemon/${pokemonId}/usage?${params.toString()}`,
    { signal },
  ).then((resp) => {
    const data = resp.data ?? null;
    storePokemonUsageInCache(usageCache, pokemonId, formId, seasonId, format, data);
    return data;
  });

  if (!formId && key) {
    inFlightUnscoped.set(key, reqPromise);
    reqPromise.finally(() => {
      if (inFlightUnscoped.get(key) === reqPromise) {
        inFlightUnscoped.delete(key);
      }
    });
  }
  return reqPromise;
}

/**
 * Prefetches usage data into `usageCache` in parallel with Pokémon summary fetch
 * so item-driven forms (Mega/Primal/Masks/etc.) resolve before first paint without flashing.
 */
export function prefetchPokemonUsage(
  pokemonId: number,
  formId: number | null | undefined,
  seasonId: string,
  format: UsageFormat,
  signal?: AbortSignal,
): Promise<PokemonUsageData | null> {
  if (!pokemonId || !seasonId) return Promise.resolve(null);
  return fetchUsage(pokemonId, formId, seasonId, format, signal);
}

/**
 * 按赛季、赛制、形态读取单只宝可梦的 Champions 使用率。未选赛季时不请求。
 * 若传入 `fallbackFormId` 且目标形态查不到使用率，自动回退读取默认形态的使用率；
 * 当默认形态已缓存而目标形态首次查询时，先无缝展示回退数据（`isProvisional: true`）
 * 并在后台静默校验独立形态数据，消除二次加载闪动且避免过早锁死异形态自动配装。
 */
export function usePokemonUsage(
  pokemonId: number | null | undefined,
  formId: number | null | undefined,
  seasonId: string,
  format: UsageFormat,
  fallbackFormId?: number | null,
): UsePokemonUsageResult {
  const [usage, setUsage] = useState<PokemonUsageData | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [settledKey, setSettledKey] = useState("");
  const [isFallback, setIsFallback] = useState(false);
  const [isProvisional, setIsProvisional] = useState(false);

  useEffect(() => {
    const resolved = resolveCachedPokemonUsage(
      usageCache,
      pokemonId,
      formId,
      seasonId,
      format,
      fallbackFormId,
    );

    if (resolved.kind === "empty" || !pokemonId) {
      setUsage(null);
      setError(null);
      setLoading(false);
      setSettledKey("");
      setIsFallback(false);
      setIsProvisional(false);
      return;
    }

    // Resolve synchronously from cache (including cached null -> cached fallback form or species-wide null).
    if (resolved.kind === "hit") {
      setUsage(resolved.usage);
      setError(resolved.usage ? null : NO_USAGE_MSG);
      setLoading(false);
      setSettledKey(resolved.key);
      setIsFallback(resolved.isFallback);
      setIsProvisional(false);
      return;
    }

    const controller = new AbortController();
    let cancelled = false;
    const { key, canFallback } = resolved;
    const warmFallbackData = resolved.kind === "provisional" ? resolved.warmFallback : null;
    const hasWarmFallback = Boolean(warmFallbackData);

    // When switching to an alternate/item-bound form whose base form usage is already warm in cache,
    // display the fallback immediately with loading=false & isProvisional=true and verify form-specific
    // usage silently in the background so charts don't blink while auto-loadout waits for final data.
    if (hasWarmFallback) {
      setUsage(warmFallbackData);
      setError(null);
      setLoading(false);
      setSettledKey(key);
      setIsFallback(true);
      setIsProvisional(true);
    } else {
      setError(null);
      setLoading(true);
      setIsFallback(false);
      setIsProvisional(false);
    }

    (async () => {
      try {
        // If a non-`-f` card launched a parallel unscoped prefetch that is still in flight
        // while `summary` resolved `defaultFormId`, await it before firing a second request.
        const unscopedKey = buildUsageKey(pokemonId, null, seasonId, format);
        const pendingUnscoped = unscopedKey ? inFlightUnscoped.get(unscopedKey) : undefined;
        if (pendingUnscoped && !canFallback) {
          await pendingUnscoped.catch(() => null);
          if (cancelled) return;
          const afterPrefetch = resolveCachedPokemonUsage(
            usageCache,
            pokemonId,
            formId,
            seasonId,
            format,
            fallbackFormId,
          );
          if (afterPrefetch.kind === "hit") {
            setUsage(afterPrefetch.usage);
            setError(afterPrefetch.usage ? null : NO_USAGE_MSG);
            setLoading(false);
            setSettledKey(key);
            setIsFallback(afterPrefetch.isFallback);
            setIsProvisional(false);
            return;
          }
        }

        const data = await fetchUsage(pokemonId, formId, seasonId, format, controller.signal);
        if (data) {
          if (!cancelled) {
            setUsage(data);
            setError(null);
            setLoading(false);
            setSettledKey(key);
            setIsFallback(false);
            setIsProvisional(false);
          }
          return;
        }

        if (canFallback) {
          const fallbackData =
            warmFallbackData ??
            await fetchUsage(pokemonId, fallbackFormId, seasonId, format, controller.signal);
          if (fallbackData) {
            if (!cancelled) {
              setUsage(fallbackData);
              setError(null);
              setLoading(false);
              setSettledKey(key);
              setIsFallback(true);
              setIsProvisional(false);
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
          setIsProvisional(false);
        }
      } catch (err: unknown) {
        if (cancelled || controller.signal.aborted || isAbortError(err)) return;
        if (hasWarmFallback) {
          // Keep warm fallback data on transient verification error, but settle `isProvisional`
          // so auto-fill loadout is not stuck waiting indefinitely.
          setIsProvisional(false);
        } else {
          setUsage(null);
          setError(formatUsageError(err));
          setLoading(false);
          setSettledKey(key);
          setIsFallback(false);
          setIsProvisional(false);
        }
      }
    })();

    return () => {
      cancelled = true;
      controller.abort();
    };
  }, [pokemonId, formId, seasonId, format, fallbackFormId]);

  // Render-time synchronous cache resolution: when pokemonId/formId/season/format just changed
  // and `usageCache` already holds the prefetched or fallback entry, return it on the very first
  // paint instead of waiting one commit for useEffect (eliminates 1-frame UsageRankSkeleton flash).
  const expectedKey = buildUsageKey(pokemonId, formId, seasonId, format);
  if (expectedKey && pokemonId && settledKey !== expectedKey) {
    const resolved = resolveCachedPokemonUsage(
      usageCache,
      pokemonId,
      formId,
      seasonId,
      format,
      fallbackFormId,
    );
    if (resolved.kind === "hit") {
      return {
        usage: resolved.usage,
        loading: false,
        error: resolved.usage ? null : NO_USAGE_MSG,
        settledKey: resolved.key,
        isFallback: resolved.isFallback,
        isProvisional: false,
      };
    }
    if (resolved.kind === "provisional") {
      return {
        usage: resolved.warmFallback,
        loading: false,
        error: null,
        settledKey: resolved.key,
        isFallback: true,
        isProvisional: true,
      };
    }
  }

  return { usage, loading, error, settledKey, isFallback, isProvisional };
}
