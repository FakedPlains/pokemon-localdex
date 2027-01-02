import { useEffect, useMemo, useState } from "react";
import type { ChampionsSeasonSummary, ChampionsSpeedMetaEntry, PokemonTableSummary } from "@pokemon-localdex/store-types";
import { getCachedApiData, unifiedApi, type ListData } from "../utils/api.ts";
import { getPokemonPreviewImage } from "../utils/helpers.ts";
import { isAbortError } from "../utils/latestRequest.ts";
import { getCachedChampionsSeasons, loadChampionsSeasons, pickDefaultChampionsSeason } from "../utils/usagePreset.ts";
import { getShortFormName } from "../components/pokedex/formUtils";
import type { SpeedPoolEntry } from "../utils/speedTierModel";

export type SpeedPoolSource = "season" | "dex";

interface UseSpeedTierPoolOptions {
  enabled: boolean;
  championsSeasonId?: string;
  battleFormat?: "double" | "single";
  poolSource: SpeedPoolSource;
}

interface UseSpeedTierPoolResult {
  entries: SpeedPoolEntry[];
  hasMeta: boolean;
  loading: boolean;
  error: string | null;
  effectiveSeasonId: string;
  effectiveSeasonLabel: string;
}

function mapSpeedMetaToPoolEntries(items: ChampionsSpeedMetaEntry[]): SpeedPoolEntry[] {
  const out: SpeedPoolEntry[] = [];
  for (const item of items) {
    if (!item.baseSpe || item.baseSpe <= 0) continue;
    const shortForm = item.formName ? getShortFormName(item.formName) : "";
    const key = item.formId ? `${item.pokemonId}-f${item.formId}` : String(item.pokemonId);
    out.push({
      key,
      pokemonId: item.pokemonId,
      formId: item.formId,
      dexNumber: item.dexNumber,
      nameZh: item.nameZh,
      formName: shortForm || undefined,
      baseSpe: item.baseSpe,
      usageRank: item.usageRank,
      imageUrl: item.imageUrl || undefined,
      abilities: (item.speedAbilities || []).map((a) => a.nameZh),
      hasMeta: true,
      topNature: item.topNature,
      topNatureSpeDir: item.topNatureSpeDir,
      plusNaturePct: item.plusNaturePct,
      neutralNaturePct: item.neutralNaturePct,
      minusNaturePct: item.minusNaturePct,
      topSpreads: item.topSpreads || [],
      scarfPct: item.scarfPct,
      boosterPct: item.boosterPct,
      ironBallPct: item.ironBallPct,
      speedAbilities: item.speedAbilities || [],
      resolvedItemName: item.resolvedItemName,
      itemUsagePct: item.itemUsagePct,
      isSecondaryForm: item.isSecondaryForm,
    });
  }
  return out;
}

function mapTableSummaryToPoolEntries(items: PokemonTableSummary[]): SpeedPoolEntry[] {
  const out: SpeedPoolEntry[] = [];
  for (const item of items) {
    const baseSpe = item.baseStats?.spe;
    if (baseSpe == null || baseSpe <= 0) continue;
    const img = getPokemonPreviewImage(item);
    const shortForm = item.formName ? getShortFormName(item.formName) : "";
    const key = item.formId ? `${item.id}-f${item.formId}` : String(item.id);
    out.push({
      key,
      pokemonId: item.id,
      formId: item.formId,
      dexNumber: item.dexNumber,
      nameZh: item.nameZh,
      formName: shortForm || undefined,
      baseSpe,
      usageRank: item.usageRank,
      imageUrl: img?.url || undefined,
      abilities: item.abilities || [],
      hiddenAbility: item.hiddenAbility || undefined,
      hasMeta: false,
    });
  }
  return out;
}

/**
 * Loads and caches the opponent speed pool for SpeedTierPanel.
 * - In "season" mode: calls `GET /champions/seasons/:id/speed-meta?format=...&limit=100`
 *   to obtain real-world popular natures, Speed SP spreads, Choice Scarf/Booster shares,
 *   and speed abilities. Falls back to latest active season if none is selected.
 * - In "dex" mode: loads top 100 Pokémon ordered by base Speed descending.
 */
export function useSpeedTierPool({
  enabled,
  championsSeasonId = "",
  battleFormat = "double",
  poolSource,
}: UseSpeedTierPoolOptions): UseSpeedTierPoolResult {
  const [seasonsList, setSeasonsList] = useState<ChampionsSeasonSummary[]>(
    () => getCachedChampionsSeasons() || [],
  );
  const [fallbackSeason, setFallbackSeason] = useState<{ id: string; label: string }>(() => {
    const cached = getCachedChampionsSeasons();
    const picked = pickDefaultChampionsSeason(cached);
    if (!picked) return { id: "", label: "" };
    return {
      id: String(picked.id),
      label: [picked.seasonCode, picked.regulationCode].filter(Boolean).join(" · "),
    };
  });

  useEffect(() => {
    if (!enabled || poolSource !== "season") return;
    const cached = getCachedChampionsSeasons();
    if (cached && cached.length > 0) {
      if (seasonsList.length === 0) setSeasonsList(cached);
      if (!championsSeasonId && !fallbackSeason.id) {
        const picked = pickDefaultChampionsSeason(cached);
        if (picked) {
          setFallbackSeason({
            id: String(picked.id),
            label: [picked.seasonCode, picked.regulationCode].filter(Boolean).join(" · "),
          });
        }
      }
      return;
    }
    let cancelled = false;
    loadChampionsSeasons()
      .then((seasons) => {
        if (cancelled) return;
        setSeasonsList(seasons);
        if (!championsSeasonId) {
          const picked = pickDefaultChampionsSeason(seasons);
          if (picked) {
            setFallbackSeason({
              id: String(picked.id),
              label: [picked.seasonCode, picked.regulationCode].filter(Boolean).join(" · "),
            });
          }
        }
      })
      .catch(() => {
        // Fallback silently; dex pool remains available.
      });
    return () => {
      cancelled = true;
    };
  }, [enabled, poolSource, championsSeasonId, fallbackSeason.id, seasonsList.length]);

  const effectiveSeasonId = poolSource === "season" ? (championsSeasonId || fallbackSeason.id) : "";

  const requestPath = useMemo(() => {
    if (!enabled) return "";
    if (poolSource === "season") {
      if (!effectiveSeasonId) return "";
      const params = new URLSearchParams({
        format: battleFormat,
        limit: "100",
      });
      return `/champions/seasons/${effectiveSeasonId}/speed-meta?${params.toString()}`;
    }
    return "/pokemon?view=table&sort=speed&order=desc&limit=100";
  }, [enabled, poolSource, effectiveSeasonId, battleFormat]);

  const isMetaEndpoint = poolSource === "season" && Boolean(effectiveSeasonId);

  const [entries, setEntries] = useState<SpeedPoolEntry[]>(() => {
    if (!requestPath) return [];
    if (isMetaEndpoint) {
      const cached = getCachedApiData<ListData<ChampionsSpeedMetaEntry>>(requestPath);
      return cached ? mapSpeedMetaToPoolEntries(cached.list || []) : [];
    }
    const cached = getCachedApiData<ListData<PokemonTableSummary>>(requestPath);
    return cached ? mapTableSummaryToPoolEntries(cached.list || []) : [];
  });
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!requestPath) {
      setEntries([]);
      setLoading(false);
      setError(null);
      return;
    }

    if (isMetaEndpoint) {
      const cached = getCachedApiData<ListData<ChampionsSpeedMetaEntry>>(requestPath);
      if (cached !== undefined) {
        setEntries(mapSpeedMetaToPoolEntries(cached.list || []));
        setLoading(false);
        setError(null);
        return;
      }
    } else {
      const cached = getCachedApiData<ListData<PokemonTableSummary>>(requestPath);
      if (cached !== undefined) {
        setEntries(mapTableSummaryToPoolEntries(cached.list || []));
        setLoading(false);
        setError(null);
        return;
      }
    }

    const controller = new AbortController();
    setLoading(true);
    setError(null);

    if (isMetaEndpoint) {
      unifiedApi<ListData<ChampionsSpeedMetaEntry>>(requestPath, { signal: controller.signal })
        .then((res) => {
          if (controller.signal.aborted) return;
          setEntries(mapSpeedMetaToPoolEntries(res.data?.list || []));
          setLoading(false);
        })
        .catch((err) => {
          if (controller.signal.aborted || isAbortError(err)) return;
          setError(err instanceof Error ? err.message : "加载环境速度配置失败");
          setLoading(false);
        });
    } else {
      unifiedApi<ListData<PokemonTableSummary>>(requestPath, { signal: controller.signal })
        .then((res) => {
          if (controller.signal.aborted) return;
          setEntries(mapTableSummaryToPoolEntries(res.data?.list || []));
          setLoading(false);
        })
        .catch((err) => {
          if (controller.signal.aborted || isAbortError(err)) return;
          setError(err instanceof Error ? err.message : "加载图鉴速度池失败");
          setLoading(false);
        });
    }

    return () => controller.abort();
  }, [requestPath, isMetaEndpoint]);

  const effectiveSeasonLabel = useMemo(() => {
    if (poolSource === "dex") return "全图鉴前 100";
    const formatText = battleFormat === "single" ? "单打" : "双打";
    const cachedSeasons = getCachedChampionsSeasons() || seasonsList;
    const matched = cachedSeasons?.find((s) => String(s.id) === effectiveSeasonId);
    const code = matched
      ? [matched.seasonCode, matched.regulationCode].filter(Boolean).join(" · ")
      : fallbackSeason.label;
    return code ? `${code} ${formatText}` : `当前赛季 ${formatText}`;
  }, [poolSource, battleFormat, effectiveSeasonId, fallbackSeason.label, seasonsList]);

  return {
    entries,
    hasMeta: isMetaEndpoint && entries.some((e) => e.hasMeta),
    loading,
    error,
    effectiveSeasonId,
    effectiveSeasonLabel,
  };
}
