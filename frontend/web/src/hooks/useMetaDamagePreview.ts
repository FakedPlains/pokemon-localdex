import { useCallback, useEffect, useRef, useState } from "react";
import type {
  QuickDamageRequest,
  QuickDamageResult,
  QuickDamageRow,
  QuickDamageSelfOverrides,
  QuickDamageSummaryCounts,
} from "@pokemon-localdex/store-types";
import { unifiedApi } from "../utils/api.ts";
import { createLatestRequestGuard, isAbortError } from "../utils/latestRequest.ts";

export type MetaDamageRow = QuickDamageRow;
export type MetaDamageSummaryCounts = QuickDamageSummaryCounts;

export interface MetaDamageFingerprintInput {
  pokemonId: number;
  formId?: number | null;
  natureId: number;
  sps: Record<string, number>;
  abilityId?: string;
  itemId?: string;
  moveIds: number[];
}

interface PreviewState {
  mode: "atk" | "def" | null;
  loading: boolean;
  rows: MetaDamageRow[];
  summary: string;
  counts: MetaDamageSummaryCounts;
  error: string | null;
  fingerprint: string;
}

const EMPTY_COUNTS: MetaDamageSummaryCounts = {
  ohko: 0,
  probable: 0,
  two: 0,
  fatal: 0,
  risk: 0,
  safe: 0,
};

export function buildMetaDamageFingerprint(
  config: MetaDamageFingerprintInput,
  mode: "atk" | "def",
  seasonId: string,
  format: string,
): string {
  return JSON.stringify({
    mode,
    seasonId,
    format,
    pokemonId: config.pokemonId,
    formId: config.formId ?? null,
    natureId: config.natureId,
    sps: config.sps,
    abilityId: config.abilityId || "",
    itemId: config.itemId || "",
    moveIds: config.moveIds,
  });
}

export function useMetaDamagePreview() {
  const [state, setState] = useState<PreviewState>({
    mode: null,
    loading: false,
    rows: [],
    summary: "",
    counts: EMPTY_COUNTS,
    error: null,
    fingerprint: "",
  });
  const requestGuardRef = useRef(createLatestRequestGuard());

  useEffect(() => {
    const guard = requestGuardRef.current;
    return () => guard.invalidate();
  }, []);

  const reset = useCallback(() => {
    requestGuardRef.current.invalidate();
    setState({
      mode: null,
      loading: false,
      rows: [],
      summary: "",
      counts: EMPTY_COUNTS,
      error: null,
      fingerprint: "",
    });
  }, []);

  const run = useCallback(async (opts: {
    mode: "atk" | "def";
    seasonId: string;
    format: "double" | "single";
    pokemonId: number;
    formId?: number | null;
    limit?: number;
    selfOverrides?: QuickDamageSelfOverrides;
    fingerprint: string;
  }) => {
    const token = requestGuardRef.current.next();
    setState({
      mode: opts.mode,
      loading: true,
      rows: [],
      summary: "",
      counts: EMPTY_COUNTS,
      error: null,
      fingerprint: opts.fingerprint,
    });

    try {
      const payload: QuickDamageRequest = {
        mode: opts.mode,
        seasonId: Number(opts.seasonId),
        format: opts.format,
        pokemonId: opts.pokemonId,
      };
      if (opts.formId && opts.formId > 0) {
        payload.formId = opts.formId;
      }
      if (opts.limit && opts.limit > 0) {
        payload.limit = opts.limit;
      }
      if (opts.selfOverrides) {
        payload.self = opts.selfOverrides;
      }

      const resp = await unifiedApi<QuickDamageResult>("/battle/damage/quick", {
        method: "POST",
        body: JSON.stringify(payload),
        signal: token.signal,
      });
      if (!token.isCurrent()) return;

      const data = resp.data;
      setState({
        mode: opts.mode,
        loading: false,
        rows: Array.isArray(data?.rows) ? data.rows : [],
        summary: data?.summary || "",
        counts: data?.counts || EMPTY_COUNTS,
        error: null,
        fingerprint: opts.fingerprint,
      });
    } catch (err) {
      if (!token.isCurrent() || isAbortError(err)) return;
      setState((prev) => ({
        ...prev,
        loading: false,
        error: err instanceof Error ? err.message : "计算失败",
      }));
    }
  }, []);

  return { ...state, run, reset };
}
