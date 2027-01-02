import { useCallback, useEffect, useMemo, useRef, useState, type RefObject } from "react";
import type { PokemonDetail } from "../components/pokedex/types";
import { getCachedApiData, unifiedApi } from "../utils/api.ts";
import { isAbortError } from "../utils/latestRequest.ts";
import { getCachedPokemonUsage, prefetchPokemonUsage } from "./usePokemonUsage";
import { findFormByTopItem } from "../components/pokedex/formUtils";

const PARALLEL_USAGE_WAIT_MS = 2000;
// Hold previous detail for a short grace window while switching so fast responses swap
// cleanly, 120–380ms shows the subtle loading pill, and slower fetches fall back to skeleton.
const SWITCH_SKELETON_GRACE_MS = 380;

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

interface UsePokedexDetailLoaderOptions {
  selectedSlug: string | null;
  requestedFormId: number | null;
  championsSeasonId: string;
  battleFormat: "double" | "single";
  detailRef: RefObject<HTMLDivElement | null>;
}

/**
 * Loads selected Pokémon detail summary in parallel with season usage data so item-bound
 * forms (Mega Stones, Primal Orbs, Ogerpon Masks, etc.) resolve atomically before first paint.
 */
export function usePokedexDetailLoader({
  selectedSlug,
  requestedFormId,
  championsSeasonId,
  battleFormat,
  detailRef,
}: UsePokedexDetailLoaderOptions) {
  const [detail, setDetail] = useState<PokemonDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [settledRequestKey, setSettledRequestKey] = useState<string | null>(null);
  const [skeletonImmediate, setSkeletonImmediate] = useState(false);
  const [detailError, setDetailError] = useState<string | null>(null);
  const [detailRetryTick, setDetailRetryTick] = useState(0);
  const [detailGeneration, setDetailGeneration] = useState("");
  const [activeFormId, setActiveFormId] = useState<number | null>(null);
  const [resolvedDetailForm, setResolvedDetailForm] = useState<{
    pokemonId: number;
    formId?: number;
    sourceFormId?: number;
  } | null>(null);

  const battleFormatRef = useRef(battleFormat);
  battleFormatRef.current = battleFormat;

  const requestKey = selectedSlug
    ? `${selectedSlug}|${requestedFormId ?? ""}|${championsSeasonId}|${detailRetryTick}`
    : null;

  useEffect(() => {
    if (!selectedSlug) {
      setDetail(null);
      setResolvedDetailForm(null);
      setActiveFormId(null);
      setSkeletonImmediate(false);
      setDetailLoading(false);
      setDetailError(null);
      setSettledRequestKey(null);
      return;
    }

    // slug format may be "123-f456" (form-level card) or "123" (species card)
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
      setSettledRequestKey(requestKey);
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
        const cachedUsage = getCachedPokemonUsage(cached.id, usageFormKey, championsSeasonId, currentFormat);
        if (cachedUsage !== undefined) {
          const finalFormId = resolveInitialFormWithUsage(cached, explicitFormId, cachedUsage);
          commitDetail(cached, finalFormId, sourceForm?.id);
          return;
        }
        // Cached summary has item-bound forms and usage is cold: keep current view during the
        // grace window (120–380ms shows the subtle loading pill; >380ms switches to skeleton).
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
        ).then((usageRes) => {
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
    // Hold the previous detail during SWITCH_SKELETON_GRACE_MS (380ms): <120ms swaps cleanly
    // without indicators, 120–380ms shows the loading pill, and >380ms switches to skeleton.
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
          setSettledRequestKey(requestKey);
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
          setSettledRequestKey(requestKey);
        }
      });

    return () => {
      cancelled = true;
      window.clearTimeout(skeletonTimer);
      controller.abort();
    };
  }, [selectedSlug, requestedFormId, championsSeasonId, detailRetryTick, requestKey]);

  // Scroll detail panel to top when detail changes
  useEffect(() => {
    if (detail && detailRef.current) {
      detailRef.current.scrollTop = 0;
    }
  }, [detail, detailRef]);

  const handleRetryDetail = useCallback(() => {
    setDetailError(null);
    setDetailRetryTick((n) => n + 1);
  }, []);

  const clearDetail = useCallback(() => {
    setDetail(null);
    setSettledRequestKey(null);
  }, []);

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

  // Derive pending synchronously before useEffect fires so the first click frame never
  // flashes the "暂无宝可梦详情数据" empty state ahead of PokedexDetailSkeleton.
  const effectiveDetailLoading = detailLoading || Boolean(requestKey && settledRequestKey !== requestKey);

  return {
    detail,
    detailLoading: effectiveDetailLoading,
    skeletonImmediate,
    detailError,
    detailGeneration,
    setDetailGeneration,
    activeFormId,
    setActiveFormId,
    handleRetryDetail,
    clearDetail,
    resolvedInitialFormId,
    defaultFormId,
    usageFallbackFormId,
    currentFormId,
  };
}
