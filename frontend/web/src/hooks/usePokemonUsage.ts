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

async function fetchUsage(
  pokemonId: number,
  formId: number | null | undefined,
  seasonId: string,
  format: "double" | "single",
): Promise<PokemonUsageData | null> {
  const key = buildUsageKey(pokemonId, formId, seasonId, format);
  if (usageCache.has(key)) return usageCache.get(key) ?? null;
  const params = new URLSearchParams({ seasonId, format });
  if (formId) params.set("formId", String(formId));
  const resp = await unifiedApi<PokemonUsageData | null>(`/pokemon/${pokemonId}/usage?${params.toString()}`);
  const data = resp.data ?? null;
  usageCache.set(key, data);
  return data;
}

/**
 * 按赛季、赛制、形态读取单只宝可梦的 Champions 使用率。未选赛季时不请求。
 * 若传入 `fallbackFormId` 且目标形态查不到使用率，自动回退读取默认形态的使用率。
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
      const fallbackKey = buildUsageKey(pokemonId, fallbackFormId, seasonId, format);
      if (fallbackKey && usageCache.has(fallbackKey)) {
        const cachedFallback = usageCache.get(fallbackKey) ?? null;
        setUsage(cachedFallback);
        setError(cachedFallback ? null : NO_USAGE_MSG);
        setLoading(false);
        setSettledKey(key);
        setIsFallback(Boolean(cachedFallback));
        return;
      }
    }

    setError(null);
    setLoading(true);
    setIsFallback(false);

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
          const fallbackData = await fetchUsage(pokemonId, fallbackFormId, seasonId, format);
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
        if (!cancelled) {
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

  return { usage, loading, error, settledKey, isFallback };
}
