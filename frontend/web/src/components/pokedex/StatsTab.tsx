import { useState } from "react";
import type { PokemonUsageData, PokemonUsageItem } from "@pokemon-localdex/store-types";
import InlineStatCalculator from "./InlineStatCalculator";
import TeamPickerModal from "./TeamPickerModal.jsx";
import MetaDamagePreview from "./MetaDamagePreview";
import UsagePresetsSection from "./UsagePresetsSection";
import { useStatsWorkbench, type BattleLoadout, type StatApplyPreset } from "./useStatsWorkbench";
import type { PokemonDetail, DisplayVariant } from "./types";

export { TypeCoverageSummary } from "./TypeCoverageSummary";
export type { BattleLoadout, BattleLoadoutMove, StatApplyPreset } from "./useStatsWorkbench";

interface StatsTabProps {
  detail: PokemonDetail;
  display: DisplayVariant;
  onDetailGenerationChange: (gen: string) => void;
  championsSeasonId?: string;
  battleFormat?: "double" | "single";
  usageData?: PokemonUsageData | null;
  loadout: BattleLoadout;
  applyPreset: StatApplyPreset | null;
  onApplyNature: (natureName: string) => void;
  onApplySpread: (spread: { hp: number; atk: number; def: number; spa: number; spd: number; spe: number }) => void;
  onSelectItem: (item: PokemonUsageItem) => void;
  onRemoveMove: (moveNameZh: string) => void;
  onFillMainstream: () => void;
  onClearLoadout: () => void;
  onSelectPokemon?: (pokemonId: number, formId?: number) => void;
}

/* ─── Stats & Build Workbench Card ─── */
export default function StatsTab({
  detail,
  display,
  onDetailGenerationChange,
  championsSeasonId = "",
  battleFormat = "double",
  usageData = null,
  loadout,
  applyPreset,
  onApplyNature,
  onApplySpread,
  onSelectItem,
  onRemoveMove,
  onFillMainstream,
  onClearLoadout,
  onSelectPokemon,
}: StatsTabProps) {
  const [controlsNode, setControlsNode] = useState<HTMLDivElement | null>(null);
  const {
    stats,
    calcValues,
    setCalcValues,
    showTeamPicker,
    setShowTeamPicker,
    addFeedback,
    statMode,
    setStatMode,
    addBoxBtnRef,
    preview,
    resetKey,
    selfDamageConfig,
    currentFingerprint,
    runPreview,
    openFullCalculator,
    handleAddToBox,
    handleAddToTeam,
    hasStatVariants,
    variantButtons,
    activeVariantIndex,
    handleVariantClick,
    diffStats,
  } = useStatsWorkbench({
    detail,
    display,
    onDetailGenerationChange,
    championsSeasonId,
    battleFormat,
    usageData,
    loadout,
    applyPreset,
  });

  const hasSeason = Boolean(championsSeasonId);
  const activeNatureName = calcValues?.statMode === "champions" ? calcValues?.champNature : calcValues?.nature;
  const hasAnyLoadout = Boolean(loadout.itemName || loadout.abilityName || loadout.moves.length > 0);

  return (
    <div className="tab-stats dex-stats-workbench">
      {hasStatVariants && (
        <div className="stat-variant-switcher">
          <span className="stat-variant-hint">该宝可梦的种族值在不同世代有所调整</span>
          <div className="stat-variant-chips">
            {variantButtons.map((v, i) => (
              <button
                key={i}
                type="button"
                className={`stat-variant-chip ${i === activeVariantIndex ? "stat-variant-chip-active" : ""}`}
                onClick={() => handleVariantClick(v)}
              >
                {v.label}
              </button>
            ))}
          </div>
        </div>
      )}

      {/* 种族值与能力值计算 */}
      <div className="ov-section">
        <div className="isc-heading-row">
          <h4 className="ov-heading">种族值</h4>
          <div className="isc-mode-toggle">
            <button
              type="button"
              className={`isc-mode-btn ${statMode === "classic" ? "isc-mode-active" : ""}`}
              onClick={statMode === "champions" ? () => setStatMode("classic") : undefined}
            >
              经典
            </button>
            <button
              type="button"
              className={`isc-mode-btn ${statMode === "champions" ? "isc-mode-active" : ""}`}
              onClick={statMode === "classic" ? () => setStatMode("champions") : undefined}
            >
              Champions
            </button>
          </div>
          <div ref={setControlsNode} className="isc-heading-controls" />
        </div>
        <InlineStatCalculator
          key={`${detail.id}-${display.form?.id ?? "d"}`}
          baseStats={stats}
          diff={diffStats}
          mode={statMode}
          onChange={setCalcValues}
          controlsPortal={controlsNode}
          applyPreset={applyPreset}
        />
      </div>

      {/* 赛季使用率快捷配装区 */}
      {hasSeason && usageData && (
        <UsagePresetsSection
          resetKey={resetKey}
          usageData={usageData}
          activeItemName={loadout.itemName}
          activeNatureName={activeNatureName}
          statMode={statMode}
          currentSps={calcValues?.sps}
          onSelectItem={onSelectItem}
          onApplyNature={onApplyNature}
          onApplySpread={onApplySpread}
          onSelectPokemon={onSelectPokemon}
        />
      )}

      {/* 当前配装槽位条 */}
      {(hasSeason || hasAnyLoadout) && (
        <div className="dex-loadout-bar">
          <div className="dex-loadout-slots">
            <span className="dex-loadout-title">当前配装</span>
            <span className={`dex-loadout-tag${loadout.abilityName ? "" : " is-empty"}`}>
              <small>特性</small>
              {loadout.abilityName || "未选"}
            </span>
            <span className={`dex-loadout-tag${loadout.itemName ? "" : " is-empty"}`}>
              <small>道具</small>
              {loadout.itemName || "无"}
            </span>
            <div className="dex-loadout-moves">
              {loadout.moves.length > 0 ? (
                loadout.moves.map((m) => (
                  <span key={m.nameZh} className="dex-loadout-move-chip">
                    {m.nameZh}
                    <button
                      type="button"
                      className="dex-loadout-move-rm"
                      onClick={() => onRemoveMove(m.nameZh)}
                      title={`移除 ${m.nameZh}`}
                    >
                      ×
                    </button>
                  </span>
                ))
              ) : (
                <span className="dex-loadout-tag is-empty">
                  <small>招式</small>
                  在右侧招式表点 + 添加
                </span>
              )}
            </div>
          </div>
          <div className="dex-loadout-controls">
            {hasSeason && usageData && (
              <button type="button" className="dex-loadout-mini-btn" onClick={onFillMainstream}>
                恢复主流
              </button>
            )}
            <button type="button" className="dex-loadout-mini-btn is-muted" onClick={onClearLoadout}>
              清零
            </button>
          </div>
        </div>
      )}

      {/* 动作栏：左（盒子/队伍） + 右（攻守速算分段开关） */}
      <div className="dex-workbench-actions">
        <div className="dex-workbench-actions-left">
          <button ref={addBoxBtnRef} type="button" className="sc-action-btn sc-action-box" onClick={handleAddToBox}>
            <svg width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
              <rect x="2" y="4" width="12" height="10" rx="1.5" />
              <path d="M2 7h12" />
              <path d="M6 4V2.5A.5.5 0 0 1 6.5 2h3a.5.5 0 0 1 .5.5V4" />
            </svg>
            添加到盒子
          </button>
          <button type="button" className="sc-action-btn sc-action-team" onClick={() => setShowTeamPicker(true)}>
            <svg width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
              <circle cx="8" cy="5" r="3" />
              <path d="M2 14c0-2.5 2.5-4.5 6-4.5s6 2 6 4.5" />
            </svg>
            添加到队伍
          </button>
          {addFeedback === "box" && <span className="sc-action-feedback">✓ 已添加到盒子</span>}
          {addFeedback === "team" && <span className="sc-action-feedback">✓ 已添加到队伍</span>}
        </div>

        <div className="dex-damage-seg" role="group" aria-label="主流对局速算">
          <button
            type="button"
            className={`dex-damage-seg-btn${preview.mode === "atk" ? " is-active" : ""}`}
            disabled={!hasSeason}
            title={hasSeason ? "按当前配装对赛季 TOP10 计算进攻斩杀线" : "选择赛季后可速算主流对局"}
            onClick={() => runPreview("atk")}
          >
            进攻速算
          </button>
          <button
            type="button"
            className={`dex-damage-seg-btn${preview.mode === "def" ? " is-active" : ""}`}
            disabled={!hasSeason}
            title={hasSeason ? "按当前配装承受赛季 TOP10 的主流进攻" : "选择赛季后可速算主流对局"}
            onClick={() => runPreview("def")}
          >
            防守速算
          </button>
        </div>
      </div>

      {preview.mode && (
        <MetaDamagePreview
          mode={preview.mode}
          format={battleFormat}
          loading={preview.loading}
          rows={preview.rows}
          summary={preview.summary}
          counts={preview.counts}
          error={preview.error}
          stale={Boolean(preview.fingerprint && preview.fingerprint !== currentFingerprint)}
          onRecalc={() => preview.mode && preview.run({
            mode: preview.mode,
            seasonId: championsSeasonId,
            format: battleFormat,
            pokemonId: detail.id,
            formId: display.form?.id ?? null,
            selfOverrides: selfDamageConfig.selfOverrides,
            fingerprint: currentFingerprint,
          })}
          onClose={preview.reset}
          onSelectPokemon={onSelectPokemon}
          onOpenCalculator={openFullCalculator}
        />
      )}

      {showTeamPicker && <TeamPickerModal onSelect={handleAddToTeam} onClose={() => setShowTeamPicker(false)} />}
    </div>
  );
}
