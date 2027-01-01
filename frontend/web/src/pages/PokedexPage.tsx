import { lazy, Suspense, useState, useEffect, useMemo, useCallback, useRef } from "react";
import { AnimatePresence, motion } from "framer-motion";
import type { PokemonCardSummary, PokemonTableSummary, ChampionsSeasonSummary } from "@pokemon-localdex/store-types";
import type { PokemonDetail } from "../components/pokedex/types";
import { getCachedApiData, unifiedApi, type ListData } from "../utils/api.js";
import { useDelayedLoading } from "../hooks/useDelayedLoading.ts";
import { createLatestRequestGuard, isAbortError } from "../utils/latestRequest.ts";
import {
  parsePokemonTargetFromLocation,
  replaceLocationPath,
  subscribeRouteChange,
} from "../utils/router.ts";
import { useApi } from "../hooks/useApi.js";
import { useInfiniteApi } from "../hooks/useInfiniteApi.js";
import { PokedexDetailSkeleton, PokedexListSkeleton } from "../components/Skeleton.tsx";
import PokedexCardList from "../components/pokedex/PokedexCardList";
import PokedexTableList from "../components/pokedex/PokedexTableList";
import PokedexToolbar, { type PokedexSortBy, type PokedexSortOrder } from "../components/pokedex/PokedexToolbar";
import MobileDetailShell from "../components/layout/MobileDetailShell";
import { useIsNarrow } from "../hooks/useIsNarrow";
import {
  getCachedPokemonUsage,
  prefetchPokemonUsage,
  usePokemonUsage,
} from "../hooks/usePokemonUsage";
import { findFormByTopItem } from "../components/pokedex/formUtils";
import { pickDefaultChampionsSeason } from "../utils/usagePreset.ts";

// Keep the heavy detail workbench (charts, speed tiers, quick-calc, learnset) out of
// PokedexPage's initial module graph; prefetch during idle time once page 1 paints.
const loadPokedexDetailPanel = () => import("../components/pokedex/PokedexDetailPanel");
const PokedexDetailPanel = lazy(loadPokedexDetailPanel);

type ViewMode = "card" | "list";
type SpeedSortOrder = "asc" | "desc" | "";

interface SeasonOption {
  value: string;
  label: string;
}

function formatSeasonLabel(season: ChampionsSeasonSummary): string {
  if (!season) return "";
  const parts = [season.seasonCode, season.regulationCode];
  if (season.regulationName && season.regulationName !== season.regulationCode) {
    parts.push(season.regulationName);
  }
  return parts.filter(Boolean).join(" · ");
}

interface PokedexPageProps {
  initialPokemonId?: string | null;
  initialFormId?: number | null;
  onInitialPokemonConsumed?: () => void;
}

// 54 is a common multiple of 9/6/3/2 columns (6 full rows on >=1600px wide screens),
// keeping page 1 tall enough (~1560px) to avoid immediately firing page 2 before scrolling.
const PAGE_SIZE = 54;
const LIST_PREFETCH_ROOT_MARGIN = "200px";
const PARALLEL_USAGE_WAIT_MS = 2000;
const SWITCH_SKELETON_GRACE_MS = 280;

function resolveSourceForm(detailObj: PokemonDetail, explicitFormId?: number) {
  const forms = detailObj.forms || [];
  if (explicitFormId != null) {
    const matched = forms.find((f) => f.id === explicitFormId);
    if (matched) return matched;
  }
  return forms.find((f) => f.isDefault) ?? forms[0] ?? null;
}

function needsItemFormResolution(detailObj: PokemonDetail, explicitFormId?: number): boolean {
  const forms = detailObj.forms || [];
  const hasItemBoundForm = forms.some((f) => !f.isDefault && Boolean(f.requiredItem));
  if (!hasItemBoundForm) return false;
  const sourceForm = resolveSourceForm(detailObj, explicitFormId);
  // Allow both default forms AND non-default base forms (e.g. Eternal Flower Floette,
  // Tatsugiri Droopy/Stretchy) as long as the form itself is not already item-bound.
  return Boolean(sourceForm && !sourceForm.requiredItem);
}

function resolveInitialFormWithUsage(
  detailObj: PokemonDetail,
  explicitFormId: number | undefined,
  usageData: { items?: Array<{ id?: number | null; nameZh?: string | null }> } | null | undefined,
): number | undefined {
  if (!needsItemFormResolution(detailObj, explicitFormId)) {
    return explicitFormId;
  }
  const sourceForm = resolveSourceForm(detailObj, explicitFormId);
  const matched = findFormByTopItem(detailObj.forms, usageData?.items?.[0], sourceForm);
  return matched ? matched.id : explicitFormId;
}

function raceWithTimeout<T>(promise: Promise<T>, timeoutMs: number, fallback: T): Promise<T> {
  return new Promise((resolve) => {
    let settled = false;
    const timer = setTimeout(() => {
      if (!settled) {
        settled = true;
        resolve(fallback);
      }
    }, timeoutMs);
    promise.then(
      (val) => {
        if (!settled) {
          settled = true;
          clearTimeout(timer);
          resolve(val);
        }
      },
      () => {
        if (!settled) {
          settled = true;
          clearTimeout(timer);
          resolve(fallback);
        }
      },
    );
  });
}

/* ─── Main Page ─── */
export default function PokedexPage({
  initialPokemonId = null,
  initialFormId = null,
  onInitialPokemonConsumed,
}: PokedexPageProps) {
  const [query, setQuery] = useState("");
  const [types, setTypes] = useState<string[]>([]);
  const [generation, setGeneration] = useState("");
  const [selectedSlug, setSelectedSlug] = useState<string | null>(null);
  const [requestedFormId, setRequestedFormId] = useState<number | null>(null);
  const [detail, setDetail] = useState<PokemonDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [skeletonImmediate, setSkeletonImmediate] = useState(false);
  const [detailError, setDetailError] = useState<string | null>(null);
  const [detailRetryTick, setDetailRetryTick] = useState(0);
  const [detailGeneration, setDetailGeneration] = useState("");
  const [dexViewMode, setDexViewMode] = useState<ViewMode>("card");
  const [committedViewMode, setCommittedViewMode] = useState<ViewMode>("card");
  const [initialSeasonBootstrap] = useState(() => {
    // Deep-link cross-page navigation (/pokemon?id=...) stays on the full dex so
    // Pokémon outside the current Champions season pool can still be located.
    if (initialPokemonId) {
      return {
        bootstrapped: true,
        useLatestToken: false,
        seasonId: "",
        sortBy: "dex" as PokedexSortBy,
      };
    }
    const cachedSeasons = getCachedApiData<ListData<ChampionsSeasonSummary>>("/champions/seasons")?.list;
    if (!cachedSeasons) {
      // Fire GET /pokemon?seasonId=latest in parallel with /champions/seasons on cold start
      // instead of blocking page 1 behind a serial seasons round-trip.
      return {
        bootstrapped: false,
        useLatestToken: true,
        seasonId: "",
        sortBy: "usage" as PokedexSortBy,
      };
    }
    const defaultSeason = pickDefaultChampionsSeason(cachedSeasons);
    if (!defaultSeason) {
      return {
        bootstrapped: true,
        useLatestToken: false,
        seasonId: "",
        sortBy: "dex" as PokedexSortBy,
      };
    }
    return {
      bootstrapped: true,
      useLatestToken: true,
      seasonId: String(defaultSeason.id),
      sortBy: "usage" as PokedexSortBy,
    };
  });
  const [seasonBootstrapped, setSeasonBootstrapped] = useState(initialSeasonBootstrap.bootstrapped);
  const [useLatestSeasonToken, setUseLatestSeasonToken] = useState(initialSeasonBootstrap.useLatestToken);
  const [championsSeasonId, setChampionsSeasonId] = useState(initialSeasonBootstrap.seasonId);
  const [battleFormat, setBattleFormat] = useState<"double" | "single">("double");
  const [sortBy, setSortBy] = useState<PokedexSortBy>(initialSeasonBootstrap.sortBy);
  const [sortOrder, setSortOrder] = useState<PokedexSortOrder>("asc");
  const [hasLoadedList, setHasLoadedList] = useState(false);
  const [lastList, setLastList] = useState<(PokemonCardSummary | PokemonTableSummary)[]>([]);
  const [detailPanelMounted, setDetailPanelMounted] = useState(false);

  const [activeFormId, setActiveFormId] = useState<number | null>(null);
  const [resolvedDetailForm, setResolvedDetailForm] = useState<{
    pokemonId: number;
    formId?: number;
    sourceFormId?: number;
  } | null>(null);
  const battleFormatRef = useRef(battleFormat);
  battleFormatRef.current = battleFormat;
  const isNarrow = useIsNarrow();

  const { data: championsSeasonsData, loading: seasonsLoading } =
    useApi<ListData<ChampionsSeasonSummary>>("/champions/seasons");
  const championsSeasons = useMemo(() => championsSeasonsData?.list || [], [championsSeasonsData?.list]);
  const selectedSeason = useMemo(
    () => championsSeasons.find((season) => String(season.id) === championsSeasonId),
    [championsSeasons, championsSeasonId],
  );
  const championsSeasonOptions = useMemo<SeasonOption[]>(() => {
    const defaultLabel = seasonsLoading
      ? "加载赛季…"
      : championsSeasons.length === 0 ? "暂无赛季" : "全部赛季";
    return [
      { value: "", label: defaultLabel },
      ...championsSeasons.map((season) => ({
        value: String(season.id),
        label: formatSeasonLabel(season),
      })),
    ];
  }, [championsSeasons, seasonsLoading]);

  const detailRef = useRef<HTMLDivElement>(null);
  const activeCardRef = useRef<HTMLButtonElement>(null);
  const prevSlugRef = useRef<string | null>(null);
  const filterChangedWhileOpenRef = useRef(false);
  const fromUrlNavRef = useRef(false);

  // Position-based navigation state
  const [initialOffset, setInitialOffset] = useState<number | null>(
    initialPokemonId ? null : 0,
  );
  const navigateTargetRef = useRef<string | null>(null);
  const navigateTargetFormIdRef = useRef<number | null>(null);
  const didNavigateRef = useRef(false);
  const filterMountedRef = useRef(false);
  const navGuardRef = useRef(createLatestRequestGuard());

  useEffect(() => {
    const guard = navGuardRef.current;
    return () => guard.invalidate();
  }, []);

  // Sync UI season selector once /champions/seasons resolves while keeping
  // listSeasonParam = "latest" so the already-running /pokemon request is never re-fired.
  useEffect(() => {
    if (seasonBootstrapped || seasonsLoading) return;
    const defaultSeason = pickDefaultChampionsSeason(championsSeasons);
    if (defaultSeason) {
      setChampionsSeasonId(String(defaultSeason.id));
    } else {
      setUseLatestSeasonToken(false);
      setSortBy("dex");
      setSortOrder("asc");
    }
    setSeasonBootstrapped(true);
  }, [seasonBootstrapped, seasonsLoading, championsSeasons]);

  useEffect(() => {
    if (selectedSlug) setDetailPanelMounted(true);
  }, [selectedSlug]);

  useEffect(() => {
    if (!hasLoadedList || detailPanelMounted) return;
    const prefetch = () => {
      loadPokedexDetailPanel().catch(() => {});
    };
    if (typeof window.requestIdleCallback === "function") {
      const id = window.requestIdleCallback(prefetch, { timeout: 1500 });
      return () => window.cancelIdleCallback(id);
    }
    const timer = window.setTimeout(prefetch, 800);
    return () => window.clearTimeout(timer);
  }, [hasLoadedList, detailPanelMounted]);

  const handleToggleType = useCallback((typeName: string) => {
    setTypes((prev) => (prev.includes(typeName) ? prev.filter((x) => x !== typeName) : [...prev, typeName]));
  }, []);

  const handleClearTypes = useCallback(() => {
    setTypes([]);
  }, []);

  const handleSeasonChange = useCallback((nextSeasonId: string) => {
    setSeasonBootstrapped(true);
    setUseLatestSeasonToken(false);
    setChampionsSeasonId(nextSeasonId);
    if (nextSeasonId) {
      setSortBy("usage");
      setSortOrder("asc");
    } else {
      setSortBy((prev) => {
        if (prev === "usage") {
          setSortOrder("asc");
          return "dex";
        }
        return prev;
      });
    }
  }, []);

  const handleSortByChange = useCallback((nextSort: PokedexSortBy) => {
    setSortBy(nextSort);
    setSortOrder(nextSort === "speed" ? "desc" : "asc");
  }, []);

  const handleToggleSortOrder = useCallback(() => {
    setSortOrder((prev) => (prev === "asc" ? "desc" : "asc"));
  }, []);

  const handleResetAllFilters = useCallback(() => {
    setQuery("");
    setTypes([]);
    setGeneration("");
  }, []);

  const listSeasonParam = useLatestSeasonToken ? "latest" : championsSeasonId;
  const effectiveSortBy: PokedexSortBy = sortBy === "usage" && !listSeasonParam ? "dex" : sortBy;
  const speedSortOrder: SpeedSortOrder = effectiveSortBy === "speed" ? sortOrder : "";

  // 构建分页请求路径
  const pokemonPath = useMemo(() => {
    const params = new URLSearchParams();
    if (query) params.set("q", query);
    if (types.length > 0) params.set("type", types.join(","));
    if (generation) params.set("generation", generation);
    if (listSeasonParam) {
      params.set("seasonId", listSeasonParam);
      params.set("format", battleFormat);
    }
    if (dexViewMode === "list") {
      params.set("view", "table");
    }
    params.set("sort", effectiveSortBy);
    params.set("order", sortOrder);
    const qs = params.toString();
    return qs ? `/pokemon?${qs}` : "/pokemon";
  }, [query, types, generation, listSeasonParam, battleFormat, effectiveSortBy, sortOrder, dexViewMode]);

  // Mark that filters or sort changed while detail panel is open
  useEffect(() => {
    if (!filterMountedRef.current) {
      filterMountedRef.current = true;
      return;
    }
    if (selectedSlug && !fromUrlNavRef.current) {
      filterChangedWhileOpenRef.current = true;
    }
    if (!fromUrlNavRef.current) {
      navGuardRef.current.invalidate();
      setInitialOffset(0);
      navigateTargetRef.current = null;
    }
  }, [query, types, generation, listSeasonParam, battleFormat, effectiveSortBy, sortOrder]); // eslint-disable-line react-hooks/exhaustive-deps

  const { data: list, loading, hasMore, hasPrev, sentinelRef, topSentinelRef } = useInfiniteApi(pokemonPath, {
    pageSize: PAGE_SIZE,
    initialOffset,
    rootMargin: LIST_PREFETCH_ROOT_MARGIN,
  }) as {
    data: (PokemonCardSummary | PokemonTableSummary)[];
    loading: boolean;
    hasMore: boolean;
    hasPrev: boolean;
    sentinelRef: React.RefObject<HTMLDivElement | null>;
    topSentinelRef: React.RefObject<HTMLDivElement | null>;
  };
  const isRefreshingList = loading && (hasLoadedList || list.length > 0);
  const showListRefreshPill = useDelayedLoading(isRefreshingList, 160);
  const displayList = isRefreshingList && list.length === 0 ? lastList : list;

  useEffect(() => {
    if (loading) return;
    setHasLoadedList(true);
    setLastList(list);
    setCommittedViewMode(dexViewMode);
  }, [list, loading, dexViewMode]);

  // After list reloads due to filter change while detail is open:
  // - has results → auto-select the first pokemon
  // - no results  → close detail, show empty state
  useEffect(() => {
    if (!filterChangedWhileOpenRef.current || loading) return;
    filterChangedWhileOpenRef.current = false;

    if (list.length > 0) {
      const first = list[0];
      const firstSlug = first.formId ? `${first.id}-f${first.formId}` : String(first.id);
      setSelectedSlug(firstSlug);
    } else {
      setSelectedSlug(null);
      setDetail(null);
    }
  }, [list, loading]);

  // 通用导航函数：查询 position API 后重置列表 offset，让目标宝可梦出现在可见区域
  // useFilters: 是否携带当前过滤条件查询 position。
  //   - true：页面内导航（如常见队友点击），在当前过滤列表中定位。
  //   - false：跨页导航（如全局搜索跳转），过滤条件即将被 reset，应在无过滤列表中定位。
  const navigateToPokemon = useCallback((pokemonId: string, useFilters = true, targetFormId?: number) => {
    fromUrlNavRef.current = true;
    navigateTargetRef.current = pokemonId;
    navigateTargetFormIdRef.current = targetFormId ?? null;
    didNavigateRef.current = false;

    // 构建 position 请求参数：仅在页面内导航时使用当前过滤条件
    const params = new URLSearchParams();
    if (useFilters) {
      if (query) params.set("q", query);
      if (types.length > 0) params.set("type", types.join(","));
      if (generation) params.set("generation", generation);
      if (listSeasonParam) {
        params.set("seasonId", listSeasonParam);
        params.set("format", battleFormat);
      }
      params.set("sort", effectiveSortBy);
      params.set("order", sortOrder);
      if (effectiveSortBy === "usage" && targetFormId !== undefined) {
        params.set("formId", String(targetFormId));
      }
    }
    const qs = params.toString();
    const url = `/pokemon/cards/${pokemonId}/position${qs ? `?${qs}` : ""}`;

    // 置为 null 暂停列表加载，等待 position 返回（latest-win 防止连点队友竞态覆盖）
    const token = navGuardRef.current.next();
    setInitialOffset(null);
    unifiedApi<{ position: number } | null>(url, { signal: token.signal })
      .then((r) => {
        if (!token.isCurrent()) return;
        const pos = r?.data?.position;
        if (typeof pos !== "number") {
          // Target is outside the current season/filter result set (e.g. unranked evolution);
          // open its detail directly rather than stalling at offset 0.
          navigateTargetRef.current = null;
          navigateTargetFormIdRef.current = null;
          setInitialOffset(0);
          setRequestedFormId(targetFormId ?? null);
          setSelectedSlug(targetFormId ? `${pokemonId}-f${targetFormId}` : String(pokemonId));
          return;
        }
        const start = Math.max(0, pos - Math.floor(PAGE_SIZE / 2));
        setInitialOffset(start);
      })
      .catch((err) => {
        if (!token.isCurrent() || isAbortError(err)) return;
        // position 查询失败时回退到列表开头，直接选中
        navigateTargetRef.current = null;
        navigateTargetFormIdRef.current = null;
        setInitialOffset(0);
        setRequestedFormId(targetFormId ?? null);
        setSelectedSlug(targetFormId ? `${pokemonId}-f${targetFormId}` : String(pokemonId));
      });
  }, [query, types, generation, listSeasonParam, battleFormat, effectiveSortBy, sortOrder]);

  // 从 URL 参数 (/pokemon?id=X&formId=Y) 自动选中宝可梦（跨页导航）
  useEffect(() => {
    if (!initialPokemonId) return;
    // 跨页导航：过滤条件即将被 route reset effect 清空，不带过滤参数查 position
    navigateToPokemon(String(initialPokemonId), false, initialFormId ?? undefined);
    if (onInitialPokemonConsumed) onInitialPokemonConsumed();
    if (window.location.pathname === "/pokemon" || window.location.hash.startsWith("#/pokemon")) {
      replaceLocationPath("/pokedex");
    }
  }, [initialPokemonId, initialFormId]); // eslint-disable-line react-hooks/exhaustive-deps

  // 页面内路由监听：处理已在 pokedex 页面时点击 /pokemon?id=X(&formId=Y) 的场景
  useEffect(() => {
    const handleRouteNav = () => {
      const target = parsePokemonTargetFromLocation();
      if (!target.id) return;
      navigateToPokemon(target.id, true, target.formId ?? undefined);
      replaceLocationPath("/pokedex");
    };
    return subscribeRouteChange(handleRouteNav);
  }, [navigateToPokemon]);

  // 列表加载完成后定位到导航目标（仅一次）
  useEffect(() => {
    const targetId = navigateTargetRef.current;
    if (!targetId || didNavigateRef.current) return;
    if (loading || list.length === 0) return;

    // 在已加载列表中查找目标：优先精确匹配 formId（usage 形态级列表中同 id 有多张卡），
    // 未指定或未命中时回退到按 pokemonId 匹配第一张
    const targetFormId = navigateTargetFormIdRef.current;
    const target =
      (targetFormId != null
        ? list.find((item) => String(item.id) === targetId && item.formId === targetFormId)
        : undefined) ?? list.find((item) => String(item.id) === targetId);
    if (target) {
      didNavigateRef.current = true;
      navigateTargetRef.current = null;
      navigateTargetFormIdRef.current = null;
      const slug = target.formId ? `${target.id}-f${target.formId}` : String(target.id);
      setSelectedSlug(slug);
      setRequestedFormId(target.formId ? null : (targetFormId ?? null));
      // 等 split view 布局动画完成后，将目标卡片滚动到可见区域
      setTimeout(() => {
        const el = document.querySelector(`[data-slug="${CSS.escape(slug)}"]`);
        if (el) el.scrollIntoView({ block: "center", behavior: "instant" });
      }, 400);
    }
  }, [list, loading]);

  // Fetch detail when a card is selected; in season mode prefetch usage in parallel so
  // item-driven forms (Mega/Primal/Masks/etc.) resolve atomically before first paint (zero flash).
  useEffect(() => {
    if (!selectedSlug) {
      setDetail(null);
      setResolvedDetailForm(null);
      setActiveFormId(null);
      setSkeletonImmediate(false);
      setDetailLoading(false);
      setDetailError(null);
      return;
    }
    // slug 格式可能是 "123-f456"（形态级卡片）或 "123"（普通卡片），提取 pokemonId
    const pokemonIdStr = selectedSlug.includes("-f") ? selectedSlug.split("-f")[0] : selectedSlug;
    const selectedPokemonId = Number(pokemonIdStr);
    const explicitFormId = selectedSlug.includes("-f")
      ? Number(selectedSlug.split("-f")[1])
      : (requestedFormId ?? undefined);
    const currentFormat = battleFormatRef.current;

    const params = new URLSearchParams();
    if (championsSeasonId) params.set("seasonId", championsSeasonId);
    const qs = params.toString();
    const summaryPath = `/pokemon/${pokemonIdStr}/summary${qs ? `?${qs}` : ""}`;

    const commitDetail = (nextDetail: PokemonDetail, targetFormId: number | undefined, sourceFormId?: number) => {
      setDetail(nextDetail);
      setResolvedDetailForm({ pokemonId: nextDetail.id, formId: targetFormId, sourceFormId });
      setActiveFormId(targetFormId ?? null);
      setDetailGeneration("");
      setSkeletonImmediate(false);
      setDetailLoading(false);
      setDetailError(null);
    };

    // Revisit hit: resolve synchronously when no async usage lookup is needed.
    if (detailRetryTick === 0) {
      const cached = getCachedApiData<PokemonDetail>(summaryPath);
      if (cached) {
        const needCheck = Boolean(championsSeasonId) && needsItemFormResolution(cached, explicitFormId);
        if (!needCheck) {
          commitDetail(cached, explicitFormId, explicitFormId);
          return;
        }
        const sourceForm = resolveSourceForm(cached, explicitFormId);
        const usageFormKey = explicitFormId ?? sourceForm?.id ?? null;
        const cachedUsage =
          getCachedPokemonUsage(cached.id, usageFormKey, championsSeasonId, currentFormat) ??
          getCachedPokemonUsage(cached.id, null, championsSeasonId, currentFormat);
        if (cachedUsage !== undefined) {
          const finalFormId = resolveInitialFormWithUsage(cached, explicitFormId, cachedUsage);
          commitDetail(cached, finalFormId, sourceForm?.id);
          return;
        }
        // Cached summary has item-bound forms and usage is cold: keep current view for a brief
        // grace period so fast responses (<140ms) swap directly without flashing a skeleton,
        // and fall back to an immediate skeleton only if loading actually takes longer.
        let cancelled = false;
        const controller = new AbortController();
        setDetailError(null);
        setDetailLoading(true);
        const skeletonTimer = window.setTimeout(() => {
          if (!cancelled) {
            setSkeletonImmediate(true);
            setDetail(null);
            setResolvedDetailForm(null);
            setActiveFormId(null);
          }
        }, SWITCH_SKELETON_GRACE_MS);
        raceWithTimeout(
          prefetchPokemonUsage(cached.id, usageFormKey, championsSeasonId, currentFormat, controller.signal).catch(() => null),
          PARALLEL_USAGE_WAIT_MS,
          null,
        )
          .then((usageRes) => {
            window.clearTimeout(skeletonTimer);
            if (!cancelled) {
              const finalFormId = resolveInitialFormWithUsage(cached, explicitFormId, usageRes);
              commitDetail(cached, finalFormId, sourceForm?.id);
            }
          });
        return () => {
          cancelled = true;
          window.clearTimeout(skeletonTimer);
          controller.abort();
        };
      }
    }

    let cancelled = false;
    const controller = new AbortController();
    // Hold the previous detail during a 140ms grace window so fast fetches swap cleanly
    // in one step; if loading exceeds 140ms, clear stale data and show the skeleton immediately.
    setDetailError(null);
    setDetailLoading(true);
    const skeletonTimer = window.setTimeout(() => {
      if (!cancelled) {
        setSkeletonImmediate(true);
        setDetail(null);
        setResolvedDetailForm(null);
        setActiveFormId(null);
      }
    }, SWITCH_SKELETON_GRACE_MS);

    // Fire usage prefetch in parallel with summary so total wait is max(summary, usage) instead of sum.
    const parallelUsagePromise =
      championsSeasonId && Number.isFinite(selectedPokemonId) && selectedPokemonId > 0
        ? prefetchPokemonUsage(
            selectedPokemonId,
            explicitFormId ?? null,
            championsSeasonId,
            currentFormat,
            controller.signal,
          ).catch(() => null)
        : Promise.resolve(null);

    unifiedApi<PokemonDetail>(summaryPath, {
      signal: controller.signal,
      bypassCache: detailRetryTick > 0,
    })
      .then(async (r) => {
        if (cancelled) return;
        const nextDetail = r.data;
        if (!nextDetail) {
          window.clearTimeout(skeletonTimer);
          setDetail(null);
          setResolvedDetailForm(null);
          setSkeletonImmediate(false);
          setDetailLoading(false);
          setDetailError(null);
          return;
        }
        let finalFormId = explicitFormId;
        const sourceForm = resolveSourceForm(nextDetail, explicitFormId);
        if (championsSeasonId && needsItemFormResolution(nextDetail, explicitFormId)) {
          const usageRes = await raceWithTimeout(parallelUsagePromise, PARALLEL_USAGE_WAIT_MS, null);
          if (cancelled) return;
          finalFormId = resolveInitialFormWithUsage(nextDetail, explicitFormId, usageRes);
        }
        window.clearTimeout(skeletonTimer);
        commitDetail(nextDetail, finalFormId, sourceForm?.id);
      })
      .catch((err: unknown) => {
        window.clearTimeout(skeletonTimer);
        if (!cancelled && !isAbortError(err)) {
          setDetail(null);
          setResolvedDetailForm(null);
          setSkeletonImmediate(false);
          setDetailLoading(false);
          setDetailError(err instanceof Error ? err.message : "加载详情失败");
        }
      });
    return () => {
      cancelled = true;
      window.clearTimeout(skeletonTimer);
      controller.abort();
    };
  }, [selectedSlug, requestedFormId, championsSeasonId, detailRetryTick]);

  const handleRetryDetail = useCallback(() => {
    setDetailRetryTick((n) => n + 1);
  }, []);

  // Scroll detail panel to top when detail changes
  useEffect(() => {
    if (detail && detailRef.current) {
      detailRef.current.scrollTop = 0;
    }
  }, [detail]);

  // Scroll handling for layout transitions.
  // Only scroll when layout actually changes (entering/leaving split view),
  // NOT when switching between pokemon within the split view.
  const scrollTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const hadSelectionRef = useRef(false); // was there a selection BEFORE this change?

  useEffect(() => {
    if (scrollTimerRef.current) clearTimeout(scrollTimerRef.current);

    const wasOpen = hadSelectionRef.current;
    const isOpen = !!selectedSlug;
    hadSelectionRef.current = isOpen;

    if (isOpen && !wasOpen) {
      // Entering split view from grid: scroll to the selected card after layout animation
      prevSlugRef.current = selectedSlug;
      const isFromUrl = fromUrlNavRef.current;
      fromUrlNavRef.current = false;
      if (!isFromUrl) {
        // 手动点击卡片进入 split view：等动画结束后滚动到该卡片
        scrollTimerRef.current = setTimeout(() => {
          const card = document.querySelector(`[data-slug="${CSS.escape(selectedSlug!)}"]`);
          if (card) {
            card.scrollIntoView({ block: "start", behavior: "instant" });
          }
        }, 380);
      }
      // 从 URL 导航进入时不做滚动：position API 已确保目标在首屏
    } else if (isOpen && wasOpen) {
      // Switching pokemon within split view
      prevSlugRef.current = selectedSlug;
      fromUrlNavRef.current = false;
      // 从 URL 导航（如队友点击）不再强制滚顶，position 定位已就绪
    } else if (!isOpen && prevSlugRef.current) {
      // Closing detail: scroll back to the previously selected card
      const slugToRestore = prevSlugRef.current;
      scrollTimerRef.current = setTimeout(() => {
        const card = document.querySelector(`[data-slug="${CSS.escape(slugToRestore)}"]`);
        if (card) {
          card.scrollIntoView({ block: "center", behavior: "instant" });
        }
      }, 380);
    }

    return () => { if (scrollTimerRef.current) clearTimeout(scrollTimerRef.current); };
  }, [selectedSlug]);

  const handleSelect = useCallback((slug: string) => {
    setRequestedFormId(null);
    if (isNarrow) {
      setSelectedSlug(slug);
      return;
    }
    setSelectedSlug((prev) => (prev === slug ? null : slug));
  }, [isNarrow]);

  const handleClose = useCallback(() => {
    setRequestedFormId(null);
    setSelectedSlug(null);
    setActiveFormId(null);
  }, []);

  const handleSpeedSortToggle = useCallback(() => {
    if (effectiveSortBy === "speed" && sortOrder === "desc") {
      setSortOrder("asc");
      return;
    }
    if (effectiveSortBy === "speed" && sortOrder === "asc") {
      setSortBy(listSeasonParam ? "usage" : "dex");
      setSortOrder("asc");
      return;
    }
    setSortBy("speed");
    setSortOrder("desc");
  }, [effectiveSortBy, sortOrder, listSeasonParam]);

  const resolvedInitialFormId =
    detail && resolvedDetailForm && resolvedDetailForm.pokemonId === detail.id
      ? resolvedDetailForm.formId
      : selectedSlug?.includes("-f")
        ? Number(selectedSlug.split("-f")[1])
        : (requestedFormId ?? undefined);

  const defaultFormId = useMemo(() => {
    const forms = detail?.forms || [];
    return forms.find((f) => f.isDefault)?.id ?? forms[0]?.id ?? null;
  }, [detail]);

  const usageFallbackFormId =
    (detail && resolvedDetailForm && resolvedDetailForm.pokemonId === detail.id
      ? resolvedDetailForm.sourceFormId
      : undefined) ?? defaultFormId;

  const currentFormId = activeFormId ?? resolvedInitialFormId ?? defaultFormId ?? undefined;
  const {
    usage,
    loading: usageLoading,
    error: usageError,
    settledKey: usageSettledKey,
    isFallback: usageIsFallback,
  } = usePokemonUsage(
    detail?.id,
    currentFormId ?? null,
    championsSeasonId,
    battleFormat,
    usageFallbackFormId,
  );

  const handleFormIdChange = useCallback((formId: number | null) => {
    setActiveFormId(formId);
  }, []);

  const handleSelectPokemon = useCallback((pokemonId: number, formId?: number) => {
    navigateToPokemon(String(pokemonId), true, formId);
  }, [navigateToPokemon]);

  // ─── 回到顶部按钮 ───
  const [showBackToTop, setShowBackToTop] = useState(false);

  useEffect(() => {
    const handleScroll = () => {
      setShowBackToTop(window.scrollY > 600);
    };
    window.addEventListener("scroll", handleScroll, { passive: true });
    return () => window.removeEventListener("scroll", handleScroll);
  }, []);

  const handleBackToTop = useCallback(() => {
    setInitialOffset(0);
    navigateTargetRef.current = null;
    window.scrollTo({ top: 0, behavior: "smooth" });
  }, []);

  const isInitialLoading = initialOffset === null || (loading && list.length === 0 && !hasLoadedList);

  const hasSelection = selectedSlug !== null;

  // 是否处于使用率排行模式：有赛季且当前排序方式为使用率
  const isUsageRanking = Boolean(listSeasonParam) && effectiveSortBy === "usage";

  // 选中详情时强制使用卡片模式（紧凑列表）；切表格视图时等数据落定再切渲染组件，避免首帧缺 baseStats 闪烁
  const effectiveViewMode: ViewMode = hasSelection ? "card" : dexViewMode;
  const renderedViewMode: ViewMode = hasSelection
    ? "card"
    : (isRefreshingList ? committedViewMode : dexViewMode);

  const bodyClassName = [
    "dex-body",
    hasSelection ? "dex-body-split" : "",
  ].filter(Boolean).join(" ");

  const mobileDetail = isNarrow && hasSelection;
  const pageClassName = [
    "dex-page",
    mobileDetail ? "dex-page-mobile-detail" : "",
  ].filter(Boolean).join(" ");

  return (
    <div className={pageClassName}>
      <PokedexToolbar
        searchQuery={query}
        onSearchChange={setQuery}
        generation={generation}
        onGenerationChange={setGeneration}
        selectedTypes={types}
        onToggleType={handleToggleType}
        onClearTypes={handleClearTypes}
        onResetAllFilters={handleResetAllFilters}
        championsSeasonId={championsSeasonId}
        onChampionsSeasonChange={handleSeasonChange}
        championsSeasonOptions={championsSeasonOptions}
        seasonsLoading={seasonsLoading}
        championsSeasons={championsSeasons}
        selectedSeason={selectedSeason}
        battleFormat={battleFormat}
        onBattleFormatChange={setBattleFormat}
        sortBy={effectiveSortBy}
        sortOrder={sortOrder}
        onSortByChange={handleSortByChange}
        onToggleSortOrder={handleToggleSortOrder}
        isUsageRanking={isUsageRanking}
        isRefreshingList={isRefreshingList}
        hasSelection={hasSelection}
        displayListLength={displayList.length}
        effectiveViewMode={effectiveViewMode}
        onViewModeChange={setDexViewMode}
      />

      {isInitialLoading ? (
        <PokedexListSkeleton viewMode={effectiveViewMode} />
      ) : mobileDetail ? (
        <MobileDetailShell
          title={detail?.nameZh || "宝可梦详情"}
          subtitle={detail?.dexNumber != null ? `#${String(detail.dexNumber).padStart(4, "0")}` : undefined}
          onClose={handleClose}
          listTitle="宝可梦列表"
          listContent={(
            <PokedexCardList
              displayList={displayList as PokemonCardSummary[]}
              loading={loading}
              hasSelection
              selectedSlug={selectedSlug}
              onSelect={handleSelect}
              hasMore={hasMore}
              hasPrev={hasPrev}
              sentinelRef={sentinelRef}
              topSentinelRef={topSentinelRef}
              activeCardRef={activeCardRef}
            />
          )}
        >
          {detailPanelMounted && (
            <Suspense fallback={<PokedexDetailSkeleton />}>
              <PokedexDetailPanel
                hasSelection={hasSelection}
                detailRef={detailRef}
                detail={detail}
                detailLoading={detailLoading}
                skeletonImmediate={skeletonImmediate}
                detailError={detailError}
                onRetryDetail={handleRetryDetail}
                initialFormId={resolvedInitialFormId}
                detailGeneration={detailGeneration}
                onDetailGenerationChange={setDetailGeneration}
                onClose={handleClose}
                championsSeasonId={championsSeasonId}
                battleFormat={battleFormat}
                usageData={usage}
                usageLoading={usageLoading}
                usageError={usageError}
                usageSettledKey={usageSettledKey}
                usageIsFallback={usageIsFallback}
                usageFallbackFormId={usageFallbackFormId}
                onFormIdChange={handleFormIdChange}
                onSelectPokemon={handleSelectPokemon}
                hideClose
              />
            </Suspense>
          )}
        </MobileDetailShell>
      ) : (
      <div className={bodyClassName}>
        {/* Left: Pokemon list — scrolls naturally with the page */}
        <div className={`dex-list-panel shared-refresh-wrap${hasSelection ? " dex-list-panel-narrow" : ""}${isRefreshingList ? " is-refreshing" : ""}`}>
          {showListRefreshPill && (
            <div className="shared-refresh-pill" role="status" aria-live="polite">
              <span className="pulse-dot" />
              <span>更新列表…</span>
            </div>
          )}
          <div className="shared-refresh-body">
          {renderedViewMode === "card" ? (
            <PokedexCardList
              displayList={displayList as PokemonCardSummary[]}
              loading={loading}
              hasSelection={hasSelection}
              selectedSlug={selectedSlug}
              onSelect={handleSelect}
              hasMore={hasMore}
              hasPrev={hasPrev}
              sentinelRef={sentinelRef}
              topSentinelRef={topSentinelRef}
              activeCardRef={activeCardRef}
            />
          ) : (
            <PokedexTableList
              displayList={displayList as PokemonTableSummary[]}
              loading={loading}
              showSpeedLine={false}
              speedSortOrder={speedSortOrder}
              onSpeedSortToggle={handleSpeedSortToggle}
              onSelect={handleSelect}
              hasMore={hasMore}
              sentinelRef={sentinelRef}
            />
          )}
          </div>
        </div>

        {/* Right: Bento Detail Workbench — single sticky scroll container */}
        {detailPanelMounted && (
          <Suspense fallback={hasSelection ? <PokedexDetailSkeleton /> : null}>
            <PokedexDetailPanel
              hasSelection={hasSelection}
              detailRef={detailRef}
              detail={detail}
              detailLoading={detailLoading}
              skeletonImmediate={skeletonImmediate}
              detailError={detailError}
              onRetryDetail={handleRetryDetail}
              initialFormId={resolvedInitialFormId}
              detailGeneration={detailGeneration}
              onDetailGenerationChange={setDetailGeneration}
              onClose={handleClose}
              championsSeasonId={championsSeasonId}
              battleFormat={battleFormat}
              usageData={usage}
              usageLoading={usageLoading}
              usageError={usageError}
              usageSettledKey={usageSettledKey}
              usageIsFallback={usageIsFallback}
              usageFallbackFormId={usageFallbackFormId}
              onFormIdChange={handleFormIdChange}
              onSelectPokemon={handleSelectPokemon}
            />
          </Suspense>
        )}
      </div>
      )}

      {/* 回到顶部按钮 */}
      <AnimatePresence>
        {showBackToTop && (
          <motion.button
            className="dex-back-to-top"
            onClick={handleBackToTop}
            title="回到顶部"
            initial={{ opacity: 0, scale: 0.8, y: 20 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.8, y: 20 }}
            transition={{ duration: 0.2 }}
          >
            <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
              <polyline points="6,14 12,8 18,14" />
              <line x1="12" y1="8" x2="12" y2="20" />
              <line x1="6" y1="4" x2="18" y2="4" />
            </svg>
          </motion.button>
        )}
      </AnimatePresence>
    </div>
  );
}
