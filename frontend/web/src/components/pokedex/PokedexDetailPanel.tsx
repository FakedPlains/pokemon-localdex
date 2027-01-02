import { AnimatePresence, motion } from "framer-motion";
import type { RefObject } from "react";
import type { PokemonUsageData } from "@pokemon-localdex/store-types";
import DrawerContent from "./DrawerContent.tsx";
import { PokedexDetailSkeleton } from "../Skeleton.tsx";
import { useDelayedLoading } from "../../hooks/useDelayedLoading.ts";
import type { PokemonDetail } from "./types";

interface PokedexDetailPanelProps {
  hasSelection: boolean;
  detailRef: RefObject<HTMLDivElement | null>;
  detail: PokemonDetail | null;
  detailLoading?: boolean;
  skeletonImmediate?: boolean;
  detailError?: string | null;
  onRetryDetail?: () => void;
  initialFormId?: number;
  detailGeneration: string;
  onDetailGenerationChange: (gen: string) => void;
  onClose: () => void;
  hideClose?: boolean;
  championsSeasonId?: string;
  battleFormat?: "double" | "single";
  usageData?: PokemonUsageData | null;
  usageLoading?: boolean;
  usageError?: string | null;
  usageSettledKey?: string;
  usageIsFallback?: boolean;
  usageProvisional?: boolean;
  usageFallbackFormId?: number | null;
  onFormIdChange?: (formId: number | null) => void;
  onSelectPokemon?: (pokemonId: number, formId?: number) => void;
}

export default function PokedexDetailPanel({
  hasSelection,
  detailRef,
  detail,
  detailLoading = false,
  skeletonImmediate = false,
  detailError = null,
  onRetryDetail,
  initialFormId,
  detailGeneration,
  onDetailGenerationChange,
  onClose,
  hideClose = false,
  championsSeasonId,
  battleFormat,
  usageData,
  usageLoading = false,
  usageError = null,
  usageSettledKey = "",
  usageIsFallback = false,
  usageProvisional = false,
  usageFallbackFormId = null,
  onFormIdChange,
  onSelectPokemon,
}: PokedexDetailPanelProps) {
  const isSwitchingDetail = Boolean(detail && detailLoading);
  // Staggered ahead of PokedexPage's SWITCH_SKELETON_GRACE_MS (380ms) so the subtle pill
  // actually appears during 120–380ms transitions before falling back to a full skeleton.
  const showSwitchingPill = useDelayedLoading(isSwitchingDetail, 120);

  return (
    <AnimatePresence mode={hideClose ? "wait" : "popLayout"}>
      {hasSelection && (
        <motion.div
          key="detail-panel"
          className="dex-detail-panel"
          ref={detailRef}
          initial={{ opacity: 0, x: 18, scale: 0.99 }}
          animate={{ opacity: 1, x: 0, scale: 1 }}
          exit={{ opacity: 0, x: 12, scale: 0.99, pointerEvents: "none", transition: { duration: 0.14, ease: [0.4, 0, 1, 1] } }}
          transition={{ duration: 0.24, ease: [0.22, 1, 0.36, 1] }}
        >
          {!hideClose && (
            <button className="dex-detail-close" onClick={onClose} title="关闭详情">
              <svg width="18" height="18" viewBox="0 0 18 18" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
                <line x1="4" y1="4" x2="14" y2="14" /><line x1="14" y1="4" x2="4" y2="14" />
              </svg>
            </button>
          )}

          {detail ? (
            <div className={`shared-refresh-wrap${showSwitchingPill ? " is-refreshing" : ""}`}>
              {showSwitchingPill && (
                <div className="shared-refresh-pill" role="status" aria-live="polite">
                  <span className="pulse-dot" />
                  <span>加载详情…</span>
                </div>
              )}
              <div className="shared-refresh-body">
                <DrawerContent
                  detail={detail}
                  initialFormId={initialFormId}
                  detailGeneration={detailGeneration}
                  onDetailGenerationChange={onDetailGenerationChange}
                  championsSeasonId={championsSeasonId}
                  battleFormat={battleFormat}
                  usageData={usageData}
                  usageLoading={usageLoading}
                  usageError={usageError}
                  usageSettledKey={usageSettledKey}
                  usageIsFallback={usageIsFallback}
                  usageProvisional={usageProvisional}
                  usageFallbackFormId={usageFallbackFormId}
                  onFormIdChange={onFormIdChange}
                  onSelectPokemon={onSelectPokemon}
                />
              </div>
            </div>
          ) : detailError ? (
            <div className="detail-error-state" role="alert">
              <div className="detail-error-title">加载宝可梦详情失败</div>
              <p className="detail-error-text">{detailError}</p>
              {onRetryDetail && (
                <button type="button" className="detail-retry-btn" onClick={onRetryDetail}>
                  重新加载
                </button>
              )}
            </div>
          ) : detailLoading ? (
            <PokedexDetailSkeleton hasSeason={Boolean(championsSeasonId)} delayMs={skeletonImmediate ? 0 : 180} />
          ) : (
            <div className="detail-error-state">
              <p className="detail-error-text">暂无宝可梦详情数据</p>
              {onRetryDetail && (
                <button type="button" className="detail-retry-btn" onClick={onRetryDetail}>
                  重新加载
                </button>
              )}
            </div>
          )}
        </motion.div>
      )}
    </AnimatePresence>
  );
}
