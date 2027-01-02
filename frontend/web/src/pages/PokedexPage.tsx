import { lazy, Suspense, useState, useEffect, useMemo, useCallback, useRef } from "react";
import { AnimatePresence, motion } from "framer-motion";
import type { PokemonCardSummary, PokemonTableSummary, ChampionsSeasonSummary } from "@pokemon-localdex/store-types";
import { getCachedApiData, type ListData } from "../utils/api.ts";
import { useDelayedLoading } from "../hooks/useDelayedLoading.ts";
import { useApi } from "../hooks/useApi.ts";
import { useInfiniteApi } from "../hooks/useInfiniteApi.js";
import { PokedexDetailSkeleton, PokedexListSkeleton } from "../components/Skeleton.tsx";
import PokedexCardList from "../components/pokedex/PokedexCardList";
import PokedexTableList from "../components/pokedex/PokedexTableList";
import PokedexToolbar, { type PokedexSortBy, type PokedexSortOrder } from "../components/pokedex/PokedexToolbar";
import MobileDetailShell from "../components/layout/MobileDetailShell";
import { useIsNarrow } from "../hooks/useIsNarrow";
import { usePokemonUsage } from "../hooks/usePokemonUsage";
import { usePokedexDetailLoader } from "../hooks/usePokedexDetailLoader.ts";
import { usePokedexNavigation } from "../hooks/usePokedexNavigation.ts";
import { pickDefaultChampionsSeason } from "../utils/usagePreset.ts";

// Keep the heavy detail workbench (charts, speed tiers, quick-calc, learnset) out of
// PokedexPage's initial module graph; prefetch on pointer intent or idle time once page 1 paints.
let detailPanelPromise: Promise<typeof import("../components/pokedex/PokedexDetailPanel")> | null = null;
function loadPokedexDetailPanel() {
  if (!detailPanelPromise) {
    detailPanelPromise = import("../components/pokedex/PokedexDetailPanel").catch((err) => {
      detailPanelPromise = null;
      throw err;
    });
  }
  return detailPanelPromise;
}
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
  const [initialOffset, setInitialOffset] = useState<number | null>(initialPokemonId ? null : 0);

  const isNarrow = useIsNarrow();
  const detailRef = useRef<HTMLDivElement>(null);
  const activeCardRef = useRef<HTMLButtonElement>(null);
  const filterChangedWhileOpenRef = useRef(false);
  const filterMountedRef = useRef(false);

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

  const handleListPointerIntent = useCallback(() => {
    if (detailPanelMounted) return;
    loadPokedexDetailPanel().catch(() => {});
  }, [detailPanelMounted]);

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

  const {
    fromUrlNavRef,
    navigateToPokemon,
    resetNavigation,
    clearPendingTarget,
  } = usePokedexNavigation({
    pageSize: PAGE_SIZE,
    query,
    types,
    generation,
    listSeasonParam,
    battleFormat,
    effectiveSortBy,
    sortOrder,
    initialPokemonId,
    initialFormId,
    onInitialPokemonConsumed,
    selectedSlug,
    setSelectedSlug,
    setRequestedFormId,
    setInitialOffset,
    list,
    loading,
  });

  const {
    detail,
    detailLoading,
    skeletonImmediate,
    detailError,
    detailGeneration,
    setDetailGeneration,
    setActiveFormId,
    handleRetryDetail,
    clearDetail,
    resolvedInitialFormId,
    usageFallbackFormId,
    currentFormId,
  } = usePokedexDetailLoader({
    selectedSlug,
    requestedFormId,
    championsSeasonId,
    battleFormat,
    detailRef,
  });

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
      resetNavigation();
    }
  }, [query, types, generation, listSeasonParam, battleFormat, effectiveSortBy, sortOrder]); // eslint-disable-line react-hooks/exhaustive-deps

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
      clearDetail();
    }
  }, [list, loading, clearDetail]);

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
  }, [setActiveFormId]);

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

  const {
    usage,
    loading: usageLoading,
    error: usageError,
    settledKey: usageSettledKey,
    isFallback: usageIsFallback,
    isProvisional: usageIsProvisional,
  } = usePokemonUsage(
    detail?.id,
    currentFormId ?? null,
    championsSeasonId,
    battleFormat,
    usageFallbackFormId,
  );

  const handleFormIdChange = useCallback((formId: number | null) => {
    setActiveFormId(formId);
  }, [setActiveFormId]);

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
    clearPendingTarget();
    window.scrollTo({ top: 0, behavior: "smooth" });
  }, [clearPendingTarget]);

  const isInitialLoading = initialOffset === null || (loading && list.length === 0 && !hasLoadedList);
  const hasSelection = selectedSlug !== null;
  // Mount the detail panel synchronously on the first click frame (no 1-frame useEffect gap)
  // while keeping it mounted after close so AnimatePresence can play its exit transition.
  const shouldRenderDetailPanel = detailPanelMounted || hasSelection;
  const isUsageRanking = Boolean(listSeasonParam) && effectiveSortBy === "usage";

  // Force card mode when detail is open; wait for data before switching to table to avoid missing baseStats flash.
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

  const detailPanelProps = {
    hasSelection,
    detailRef,
    detail,
    detailLoading,
    skeletonImmediate,
    detailError,
    onRetryDetail: handleRetryDetail,
    initialFormId: resolvedInitialFormId,
    detailGeneration,
    onDetailGenerationChange: setDetailGeneration,
    onClose: handleClose,
    championsSeasonId,
    battleFormat,
    usageData: usage,
    usageLoading,
    usageError,
    usageSettledKey,
    usageIsFallback,
    usageProvisional: usageIsProvisional,
    usageFallbackFormId,
    onFormIdChange: handleFormIdChange,
    onSelectPokemon: handleSelectPokemon,
  };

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
          {shouldRenderDetailPanel && (
            <Suspense fallback={<PokedexDetailSkeleton hasSeason={Boolean(championsSeasonId)} delayMs={0} />}>
              <PokedexDetailPanel {...detailPanelProps} hideClose />
            </Suspense>
          )}
        </MobileDetailShell>
      ) : (
        <div className={bodyClassName}>
          {/* Left: Pokemon list — scrolls naturally with the page */}
          <div
            className={`dex-list-panel shared-refresh-wrap${hasSelection ? " dex-list-panel-narrow" : ""}${isRefreshingList ? " is-refreshing" : ""}`}
            onPointerEnter={handleListPointerIntent}
            onFocusCapture={handleListPointerIntent}
          >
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
          {shouldRenderDetailPanel && (
            <Suspense
              fallback={
                hasSelection ? (
                  <div className="dex-detail-panel">
                    <PokedexDetailSkeleton hasSeason={Boolean(championsSeasonId)} delayMs={0} />
                  </div>
                ) : null
              }
            >
              <PokedexDetailPanel {...detailPanelProps} />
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
