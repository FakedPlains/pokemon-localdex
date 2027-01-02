import { lazy, Suspense, useCallback, useEffect, useMemo, useState } from "react";
import type { PokemonUsageData, PokemonUsageItem } from "@pokemon-localdex/store-types";
import { calcChampionsStat, calcClassicStat } from "../../utils/statCalcModel";
import InlineStatCalculator from "./InlineStatCalculator";
import TeamPickerModal from "./TeamPickerModal.jsx";
import MetaDamagePreview from "./MetaDamagePreview";
import type { SpeedTuneApplyPayload } from "./SpeedTierPanel";
import UsagePresetsSection from "./UsagePresetsSection";
import { useStatsWorkbench, type BattleLoadout, type StatApplyPreset } from "./useStatsWorkbench";
import type { PokemonDetail, DisplayVariant } from "./types";

// Keep SpeedTierPanel + speedTierModel (~1,700 lines) out of the detail panel's initial
// module evaluation; preload on hover/focus of the speed trigger button.
let speedTierPanelPromise: Promise<typeof import("./SpeedTierPanel")> | null = null;
function loadSpeedTierPanel() {
  if (!speedTierPanelPromise) {
    speedTierPanelPromise = import("./SpeedTierPanel").catch((err) => {
      speedTierPanelPromise = null;
      throw err;
    });
  }
  return speedTierPanelPromise;
}
const SpeedTierPanel = lazy(loadSpeedTierPanel);

export { TypeCoverageSummary } from "./TypeCoverageSummary";
export type { BattleLoadout, BattleLoadoutMove, StatApplyPreset } from "./useStatsWorkbench";
export type { SpeedTuneApplyPayload } from "./SpeedTierPanel";

interface StatsTabProps {
  detail: PokemonDetail;
  display: DisplayVariant;
  championsSeasonId?: string;
  battleFormat?: "double" | "single";
  usageData?: PokemonUsageData | null;
  loadout: BattleLoadout;
  applyPreset: StatApplyPreset | null;
  onPresetConsumed?: (nonce?: number) => void;
  onApplyNature: (natureName: string) => void;
  onApplySpread: (spread: { hp: number; atk: number; def: number; spa: number; spd: number; spe: number }) => void;
  onApplySpeedTarget: (payload: SpeedTuneApplyPayload) => void;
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
  championsSeasonId = "",
  battleFormat = "double",
  usageData = null,
  loadout,
  applyPreset,
  onPresetConsumed,
  onApplyNature,
  onApplySpread,
  onApplySpeedTarget,
  onSelectItem,
  onRemoveMove,
  onFillMainstream,
  onClearLoadout,
  onSelectPokemon,
}: StatsTabProps) {
  const [controlsNode, setControlsNode] = useState<HTMLDivElement | null>(null);
  const [speedPanelOpen, setSpeedPanelOpen] = useState(false);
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
    diffStats,
  } = useStatsWorkbench({
    detail,
    display,
    championsSeasonId,
    battleFormat,
    usageData,
    loadout,
    applyPreset,
  });

  const hasSeason = Boolean(championsSeasonId);
  const activeNatureName = calcValues?.statMode === "champions"
    ? (calcValues?.champNature || "认真")
    : (calcValues?.nature || "认真");
  const hasAnyLoadout = Boolean(loadout.itemName || loadout.abilityName || loadout.moves.length > 0);
  const activeLevel = calcValues?.level || 50;
  const activeSpeIv = calcValues?.ivs?.spe ?? 31;
  const activeSpeInvest = statMode === "champions"
    ? (calcValues?.sps?.spe ?? 0)
    : (calcValues?.evs?.spe ?? 0);

  const rawSpeed = useMemo(() => {
    const baseSpe = stats.spe || 0;
    if (baseSpe <= 0) return 0;
    if (statMode === "champions") {
      return calcChampionsStat(baseSpe, activeSpeInvest, activeNatureName, "spe");
    }
    return calcClassicStat(baseSpe, activeSpeIv, activeSpeInvest, activeLevel, activeNatureName, "spe");
  }, [stats.spe, statMode, activeSpeInvest, activeNatureName, activeSpeIv, activeLevel]);

  const formAbilities = useMemo(
    () => (display.abilitiesDetailed || []).map((a) => a.nameZh).filter(Boolean),
    [display.abilitiesDetailed],
  );

  const displayNameZh = (!display.form?.isDefault && display.form?.nameZh)
    ? display.form.nameZh
    : detail.nameZh;

  // Keep speed comparison panel mutually exclusive with damage preview so the workbench stays compact.
  useEffect(() => {
    if (preview.mode) setSpeedPanelOpen(false);
  }, [preview.mode]);

  const preloadSpeedTierPanel = useCallback(() => {
    loadSpeedTierPanel().catch(() => {});
  }, []);

  const toggleSpeedPanel = useCallback(() => {
    setSpeedPanelOpen((open) => {
      const next = !open;
      if (next) {
        loadSpeedTierPanel().catch(() => {});
        preview.reset();
      }
      return next;
    });
  }, [preview]);

  const handleRunPreview = useCallback((mode: "atk" | "def") => {
    setSpeedPanelOpen(false);
    runPreview(mode);
  }, [runPreview]);

  return (
    <div className="tab-stats dex-stats-workbench">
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
          onPresetConsumed={onPresetConsumed}
          speedPanelOpen={speedPanelOpen}
          onToggleSpeedPanel={toggleSpeedPanel}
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

        <div className="dex-damage-seg" role="group" aria-label="速度线与主流对局速算">
          <button
            type="button"
            className={`dex-damage-seg-btn${speedPanelOpen ? " is-active" : ""}`}
            title="实时查看当前速度在环境中的超车位置与多维修正"
            aria-pressed={speedPanelOpen}
            onPointerEnter={preloadSpeedTierPanel}
            onFocus={preloadSpeedTierPanel}
            onClick={toggleSpeedPanel}
          >
            速度对比
          </button>
          <button
            type="button"
            className={`dex-damage-seg-btn${preview.mode === "atk" ? " is-active" : ""}`}
            disabled={!hasSeason}
            title={hasSeason ? "按当前配装对赛季 TOP10 计算进攻斩杀线" : "选择赛季后可速算主流对局"}
            onClick={() => handleRunPreview("atk")}
          >
            进攻速算
          </button>
          <button
            type="button"
            className={`dex-damage-seg-btn${preview.mode === "def" ? " is-active" : ""}`}
            disabled={!hasSeason}
            title={hasSeason ? "按当前配装承受赛季 TOP10 的主流进攻" : "选择赛季后可速算主流对局"}
            onClick={() => handleRunPreview("def")}
          >
            防守速算
          </button>
        </div>
      </div>

      {speedPanelOpen && (
        <Suspense
          fallback={
            <div
              className="dex-speed-tier"
              role="status"
              aria-live="polite"
              style={{ minHeight: 120, placeItems: "center", color: "var(--muted)", fontSize: 13 }}
            >
              <span>正在载入速度对比…</span>
            </div>
          }
        >
          <SpeedTierPanel
            resetKey={resetKey}
            pokemonId={detail.id}
            formId={display.form?.id ?? null}
            pokemonName={displayNameZh}
            baseStats={stats}
            formAbilities={formAbilities}
            statMode={statMode}
            level={activeLevel}
            currentNature={activeNatureName}
            currentIv={activeSpeIv}
            currentValue={activeSpeInvest}
            rawSpeed={rawSpeed}
            loadoutItemName={loadout.itemName}
            loadoutAbilityName={loadout.abilityName}
            championsSeasonId={championsSeasonId}
            battleFormat={battleFormat}
            onApplySpeedTarget={onApplySpeedTarget}
            onSelectPokemon={onSelectPokemon}
            onClose={() => setSpeedPanelOpen(false)}
          />
        </Suspense>
      )}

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
