import { useCallback, useEffect, useRef } from "react";
import type { PokemonCardSummary, PokemonTableSummary } from "@pokemon-localdex/store-types";
import type { PokedexSortBy, PokedexSortOrder } from "../components/pokedex/PokedexToolbar";
import { unifiedApi } from "../utils/api.ts";
import { createLatestRequestGuard, isAbortError } from "../utils/latestRequest.ts";
import {
  parsePokemonTargetFromLocation,
  replaceLocationPath,
  subscribeRouteChange,
} from "../utils/router.ts";

interface UsePokedexNavigationOptions {
  pageSize: number;
  query: string;
  types: string[];
  generation: string;
  listSeasonParam: string;
  battleFormat: "double" | "single";
  effectiveSortBy: PokedexSortBy;
  sortOrder: PokedexSortOrder;
  initialPokemonId: string | null;
  initialFormId: number | null;
  onInitialPokemonConsumed?: () => void;
  selectedSlug: string | null;
  setSelectedSlug: (slug: string | null) => void;
  setRequestedFormId: (formId: number | null) => void;
  setInitialOffset: (offset: number | null) => void;
  list: (PokemonCardSummary | PokemonTableSummary)[];
  loading: boolean;
}

/**
 * Coordinates position-based Pokédex navigation (deep links, teammate jumps, in-page routes)
 * and split-view enter/leave scroll restoration without racing concurrent clicks.
 */
export function usePokedexNavigation({
  pageSize,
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
}: UsePokedexNavigationOptions) {
  const prevSlugRef = useRef<string | null>(null);
  const fromUrlNavRef = useRef(false);
  const navigateTargetRef = useRef<string | null>(null);
  const navigateTargetFormIdRef = useRef<number | null>(null);
  const didNavigateRef = useRef(false);
  const navGuardRef = useRef(createLatestRequestGuard());
  const scrollRafRef = useRef<number | null>(null);
  const navScrollRafRef = useRef<number | null>(null);
  const hadSelectionRef = useRef(false);

  useEffect(() => {
    const guard = navGuardRef.current;
    return () => {
      guard.invalidate();
      if (navScrollRafRef.current != null) {
        window.cancelAnimationFrame(navScrollRafRef.current);
      }
    };
  }, []);

  const resetNavigation = useCallback(() => {
    navGuardRef.current.invalidate();
    setInitialOffset(0);
    navigateTargetRef.current = null;
  }, [setInitialOffset]);

  const clearPendingTarget = useCallback(() => {
    setInitialOffset(0);
    navigateTargetRef.current = null;
  }, [setInitialOffset]);

  // Query position API and shift infinite list offset so the target Pokémon lands in view.
  // useFilters=true: in-page navigation (e.g. teammate jump) keeps active filters.
  // useFilters=false: cross-page deep link locates in the unfiltered dex.
  const navigateToPokemon = useCallback((pokemonId: string, useFilters = true, targetFormId?: number) => {
    fromUrlNavRef.current = true;
    navigateTargetRef.current = pokemonId;
    navigateTargetFormIdRef.current = targetFormId ?? null;
    didNavigateRef.current = false;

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

    // Pause list loading while waiting for position (latest-win prevents rapid-click races).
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
        const start = Math.max(0, pos - Math.floor(pageSize / 2));
        setInitialOffset(start);
      })
      .catch((err) => {
        if (!token.isCurrent() || isAbortError(err)) return;
        navigateTargetRef.current = null;
        navigateTargetFormIdRef.current = null;
        setInitialOffset(0);
        setRequestedFormId(targetFormId ?? null);
        setSelectedSlug(targetFormId ? `${pokemonId}-f${targetFormId}` : String(pokemonId));
      });
  }, [
    query,
    types,
    generation,
    listSeasonParam,
    battleFormat,
    effectiveSortBy,
    sortOrder,
    pageSize,
    setInitialOffset,
    setRequestedFormId,
    setSelectedSlug,
  ]);

  // Cross-page deep link (/pokemon?id=X&formId=Y)
  useEffect(() => {
    if (!initialPokemonId) return;
    navigateToPokemon(String(initialPokemonId), false, initialFormId ?? undefined);
    if (onInitialPokemonConsumed) onInitialPokemonConsumed();
    if (window.location.pathname === "/pokemon" || window.location.hash.startsWith("#/pokemon")) {
      replaceLocationPath("/pokedex");
    }
  }, [initialPokemonId, initialFormId]); // eslint-disable-line react-hooks/exhaustive-deps

  // In-page route listener when already on /pokedex and clicking /pokemon?id=X(&formId=Y)
  useEffect(() => {
    const handleRouteNav = () => {
      const target = parsePokemonTargetFromLocation();
      if (!target.id) return;
      navigateToPokemon(target.id, true, target.formId ?? undefined);
      replaceLocationPath("/pokedex");
    };
    return subscribeRouteChange(handleRouteNav);
  }, [navigateToPokemon]);

  // Once the offset-shifted list finishes loading, select and scroll to the target card once.
  useEffect(() => {
    const targetId = navigateTargetRef.current;
    if (!targetId || didNavigateRef.current) return;
    if (loading || list.length === 0) return;

    // Prefer exact formId match (usage list may show multiple form cards per species).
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
      if (navScrollRafRef.current != null) {
        window.cancelAnimationFrame(navScrollRafRef.current);
      }
      navScrollRafRef.current = window.requestAnimationFrame(() => {
        navScrollRafRef.current = null;
        const el = document.querySelector(`[data-slug="${CSS.escape(slug)}"]`);
        if (el) el.scrollIntoView({ block: "center", behavior: "instant" });
      });
    }
  }, [list, loading, setRequestedFormId, setSelectedSlug]);

  // Scroll handling for layout transitions (entering/leaving split view only).
  // Split layout width settles on the commit frame (no flex/max-width transition), so align
  // immediately in rAF instead of jumping 380ms later mid-animation.
  useEffect(() => {
    if (scrollRafRef.current != null) {
      window.cancelAnimationFrame(scrollRafRef.current);
      scrollRafRef.current = null;
    }

    const wasOpen = hadSelectionRef.current;
    const isOpen = !!selectedSlug;
    hadSelectionRef.current = isOpen;

    if (isOpen && !wasOpen) {
      prevSlugRef.current = selectedSlug;
      const isFromUrl = fromUrlNavRef.current;
      fromUrlNavRef.current = false;
      if (!isFromUrl) {
        scrollRafRef.current = window.requestAnimationFrame(() => {
          scrollRafRef.current = null;
          const card = document.querySelector(`[data-slug="${CSS.escape(selectedSlug!)}"]`);
          if (!card) return;
          const rect = card.getBoundingClientRect();
          const inView = rect.top >= 72 && rect.bottom <= window.innerHeight - 16;
          if (!inView) {
            card.scrollIntoView({ block: "center", behavior: "instant" });
          }
        });
      }
    } else if (isOpen && wasOpen) {
      prevSlugRef.current = selectedSlug;
      fromUrlNavRef.current = false;
    } else if (!isOpen && prevSlugRef.current) {
      const slugToRestore = prevSlugRef.current;
      scrollRafRef.current = window.requestAnimationFrame(() => {
        scrollRafRef.current = null;
        const card = document.querySelector(`[data-slug="${CSS.escape(slugToRestore)}"]`);
        if (card) {
          card.scrollIntoView({ block: "center", behavior: "instant" });
        }
      });
    }

    return () => {
      if (scrollRafRef.current != null) {
        window.cancelAnimationFrame(scrollRafRef.current);
        scrollRafRef.current = null;
      }
    };
  }, [selectedSlug]);

  return {
    fromUrlNavRef,
    navigateToPokemon,
    resetNavigation,
    clearPendingTarget,
  };
}
