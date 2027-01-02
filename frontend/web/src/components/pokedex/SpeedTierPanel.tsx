import { useEffect, useMemo, useState } from "react";
import { useSpeedTierPool, type SpeedPoolSource } from "../../hooks/useSpeedTierPool.ts";
import {
  SPEED_VIEW_TABS,
  applySpeedModifiers,
  buildBenchmarksForTab,
  computeScenarioMatrixFromBenchmarks,
  computeTabCountsFromBenchmarks,
  detectSpeedAbilities,
  detectSpeedAbilityModFromLoadout,
  detectSpeedItemMod,
  evaluateBenchmarksForTab,
  formatModifierTags,
  pickRecommendedSpeedNature,
  solveMinSpeedInvestment,
  type RawSpeedBenchmark,
  type SpeedAbilityMod,
  type SpeedInvestmentSolution,
  type SpeedItemMod,
  type SpeedSideModifiers,
  type SpeedStatMode,
  type SpeedViewTab,
} from "../../utils/speedTierModel.ts";
import SpeedTierModifierStrip from "./SpeedTierModifierStrip.tsx";
import SpeedTierBenchmarkSections from "./SpeedTierBenchmarkSections.tsx";

export interface SpeedTuneApplyPayload {
  statMode: SpeedStatMode;
  value: number;
  nature?: string;
  zeroIv?: boolean;
}

interface SpeedTierPanelProps {
  resetKey: string;
  pokemonId: number;
  formId?: number | null;
  pokemonName: string;
  baseStats: Record<string, number>;
  formAbilities: string[];
  statMode: SpeedStatMode;
  level: number;
  currentNature: string;
  currentIv: number;
  currentValue: number;
  rawSpeed: number;
  loadoutItemName: string;
  loadoutAbilityName: string;
  championsSeasonId?: string;
  battleFormat?: "double" | "single";
  onApplySpeedTarget: (payload: SpeedTuneApplyPayload) => void;
  onSelectPokemon?: (pokemonId: number, formId?: number) => void;
  onClose: () => void;
}

type PoolLimitOption = 30 | 50 | 100;

const POOL_LIMITS: PoolLimitOption[] = [30, 50, 100];
const DEFAULT_NEXT_VISIBLE = 4;
const DEFAULT_BEATEN_VISIBLE = 12;

export default function SpeedTierPanel({
  resetKey,
  pokemonId,
  formId,
  pokemonName,
  baseStats,
  formAbilities,
  statMode,
  level,
  currentNature,
  currentIv,
  currentValue,
  rawSpeed,
  loadoutItemName,
  loadoutAbilityName,
  championsSeasonId = "",
  battleFormat = "double",
  onApplySpeedTarget,
  onSelectPokemon,
  onClose,
}: SpeedTierPanelProps) {
  const [poolSource, setPoolSource] = useState<SpeedPoolSource>("season");
  const [poolLimit, setPoolLimit] = useState<PoolLimitOption>(50);
  const [activeTab, setActiveTab] = useState<SpeedViewTab>("meta");
  const [onlyMetaRelevant, setOnlyMetaRelevant] = useState(true);
  const [includeScarfVariants, setIncludeScarfVariants] = useState(true);
  const [searchText, setSearchText] = useState("");
  const [showAllNext, setShowAllNext] = useState(false);
  const [showAllBeaten, setShowAllBeaten] = useState(false);
  const [showScenarios, setShowScenarios] = useState(false);

  // Self & field modifiers
  const [selfStage, setSelfStage] = useState(0);
  const [selfTailwind, setSelfTailwind] = useState(false);
  const [selfItemOverride, setSelfItemOverride] = useState<SpeedItemMod | null>(null);
  const [selfAbilityOverride, setSelfAbilityOverride] = useState<SpeedAbilityMod | null>(null);
  const [selfParalyzed, setSelfParalyzed] = useState(false);
  const [trickRoom, setTrickRoom] = useState(false);
  const [oppTailwind, setOppTailwind] = useState(false);

  useEffect(() => {
    setSelfStage(0);
    setSelfTailwind(false);
    setSelfItemOverride(null);
    setSelfAbilityOverride(null);
    setSelfParalyzed(false);
    setTrickRoom(false);
    setOppTailwind(false);
    setSearchText("");
    setShowAllNext(false);
    setShowAllBeaten(false);
  }, [resetKey]);

  // Reset expand states when switching tab so each tab opens clean and scannable.
  useEffect(() => {
    setShowAllNext(false);
    setShowAllBeaten(false);
  }, [activeTab]);

  const loadoutItemMod = useMemo(() => detectSpeedItemMod(loadoutItemName), [loadoutItemName]);
  const effectiveSelfItem: SpeedItemMod = selfItemOverride ?? loadoutItemMod;
  const itemSyncedFromLoadout = selfItemOverride === null && loadoutItemMod !== "none";

  const loadoutAbilityMod = useMemo(
    () => detectSpeedAbilityModFromLoadout(loadoutItemName, formAbilities, loadoutAbilityName),
    [loadoutItemName, formAbilities, loadoutAbilityName],
  );
  const effectiveSelfAbility: SpeedAbilityMod = selfAbilityOverride ?? loadoutAbilityMod;
  const abilitySyncedFromLoadout = selfAbilityOverride === null && loadoutAbilityMod !== "none";

  useEffect(() => {
    setSelfItemOverride(null);
  }, [loadoutItemName]);

  useEffect(() => {
    setSelfAbilityOverride(null);
  }, [loadoutAbilityMod]);

  const selfMods: SpeedSideModifiers = useMemo(
    () => ({
      stage: selfStage,
      tailwind: selfTailwind,
      item: effectiveSelfItem,
      ability: effectiveSelfAbility,
      paralyzed: selfParalyzed,
    }),
    [selfStage, selfTailwind, effectiveSelfItem, effectiveSelfAbility, selfParalyzed],
  );

  const selfAbilityHints = useMemo(() => detectSpeedAbilities(formAbilities), [formAbilities]);

  const { entries, hasMeta, loading, error, effectiveSeasonLabel } = useSpeedTierPool({
    enabled: true,
    championsSeasonId,
    battleFormat,
    poolSource,
  });

  // Slice by primary ranked species count only in "season" mode; "dex" mode always uses
  // the full top-100 Pokédex pool without being silently truncated by poolLimit (30/50).
  const slicedPool = useMemo(() => {
    if (poolSource === "dex") return entries;
    const out = [];
    let primaryCount = 0;
    for (const entry of entries) {
      if (!entry.isSecondaryForm) {
        if (primaryCount >= poolLimit) break;
        primaryCount += 1;
      }
      out.push(entry);
    }
    return out;
  }, [entries, poolLimit, poolSource]);

  const selfEffectiveSpeed = useMemo(
    () => applySpeedModifiers(rawSpeed, selfMods),
    [rawSpeed, selfMods],
  );

  // Build opponent benchmarks once per pool/mode/field change (independent of user Speed slider)
  // so dragging the EV/SP slider reuses cached benchmarks instead of rebuilding 7 pools per frame.
  const benchmarksByTab = useMemo<Record<SpeedViewTab, RawSpeedBenchmark[]>>(() => {
    const common = {
      pool: slicedPool,
      statMode,
      level,
      onlyMetaRelevant: hasMeta ? onlyMetaRelevant : false,
      includeScarfVariants,
      oppTailwind,
    };
    return {
      meta: buildBenchmarksForTab({ ...common, tab: "meta" }),
      max: buildBenchmarksForTab({ ...common, tab: "max" }),
      full: buildBenchmarksForTab({ ...common, tab: "full" }),
      min: buildBenchmarksForTab({ ...common, tab: "min" }),
    };
  }, [slicedPool, statMode, level, hasMeta, onlyMetaRelevant, includeScarfVariants, oppTailwind]);

  const tabCounts = useMemo(
    () =>
      computeTabCountsFromBenchmarks({
        benchmarksByTab,
        selfEffectiveSpeed,
        trickRoom,
      }),
    [benchmarksByTab, selfEffectiveSpeed, trickRoom],
  );

  const focused = useMemo(
    () =>
      evaluateBenchmarksForTab({
        tab: activeTab,
        rawItems: benchmarksByTab[activeTab],
        selfEffectiveSpeed,
        trickRoom,
      }),
    [benchmarksByTab, activeTab, selfEffectiveSpeed, trickRoom],
  );

  const scenarios = useMemo(
    () =>
      computeScenarioMatrixFromBenchmarks({
        rawSpeed,
        metaItems: benchmarksByTab.meta,
        maxItems: benchmarksByTab.max,
        trickRoom,
      }),
    [rawSpeed, benchmarksByTab, trickRoom],
  );

  const q = searchText.trim().toLowerCase();
  const filteredNext = useMemo(() => {
    if (!q) return focused.nextTargets;
    return focused.nextTargets.filter((it) => `${it.nameZh}${it.formName || ""}`.toLowerCase().includes(q));
  }, [focused.nextTargets, q]);

  const filteredBeaten = useMemo(() => {
    if (!q) return focused.beaten;
    return focused.beaten.filter((it) => `${it.nameZh}${it.formName || ""}`.toLowerCase().includes(q));
  }, [focused.beaten, q]);

  const visibleNext = q || showAllNext ? filteredNext : filteredNext.slice(0, DEFAULT_NEXT_VISIBLE);
  const visibleBeaten = q || showAllBeaten ? filteredBeaten : filteredBeaten.slice(0, DEFAULT_BEATEN_VISIBLE);

  // Solve minimum EV/SP only for visible next targets (tiny slice -> instant).
  const solutionMap = useMemo(() => {
    const baseSpe = baseStats.spe || 0;
    const map = new Map<string, SpeedInvestmentSolution>();
    if (baseSpe <= 0) return map;
    for (const item of visibleNext) {
      map.set(
        item.id,
        solveMinSpeedInvestment({
          baseSpe,
          statMode,
          level,
          currentNature,
          currentIv,
          currentValue,
          selfMods,
          targetEffectiveSpeed: item.speed,
          trickRoom,
        }),
      );
    }
    return map;
  }, [visibleNext, baseStats.spe, statMode, level, currentNature, currentIv, currentValue, selfMods, trickRoom]);

  const activeTags = useMemo(() => {
    const tags = formatModifierTags(selfMods, trickRoom);
    if (oppTailwind) tags.push("对手顺风");
    return tags;
  }, [selfMods, trickRoom, oppTailwind]);

  const hasAnyModifier =
    selfStage !== 0 ||
    selfTailwind ||
    effectiveSelfItem !== "none" ||
    effectiveSelfAbility !== "none" ||
    selfParalyzed ||
    trickRoom ||
    oppTailwind;

  const handleResetModifiers = () => {
    setSelfStage(0);
    setSelfTailwind(false);
    setSelfItemOverride(loadoutItemMod !== "none" ? "none" : null);
    setSelfAbilityOverride(loadoutAbilityMod !== "none" ? "none" : null);
    setSelfParalyzed(false);
    setTrickRoom(false);
    setOppTailwind(false);
  };

  const handleApplyScenario = (scenarioId: string) => {
    setSelfStage(0);
    setSelfTailwind(false);
    setSelfAbilityOverride("none");
    setSelfParalyzed(false);
    if (scenarioId === "base") setSelfItemOverride("none");
    else if (scenarioId === "minus1") {
      setSelfStage(-1);
      setSelfItemOverride("none");
    } else if (scenarioId === "plus1") {
      setSelfItemOverride("scarf");
    } else if (scenarioId === "tailwind") {
      setSelfTailwind(true);
      setSelfItemOverride("none");
    } else if (scenarioId === "tw_scarf") {
      setSelfTailwind(true);
      setSelfItemOverride("scarf");
    }
  };

  const handleTuneToTarget = (sol: SpeedInvestmentSolution) => {
    if (!sol.achievable || sol.alreadyBeating) return;
    const payload: SpeedTuneApplyPayload = {
      statMode,
      value: sol.requiredValue,
      zeroIv: sol.requiresZeroIv,
    };
    if (sol.requiresNatureChange && sol.targetNatureDirection) {
      payload.nature = pickRecommendedSpeedNature(sol.targetNatureDirection, {
        atk: baseStats.atk,
        spa: baseStats.spa,
      });
    }
    onApplySpeedTarget(payload);
  };

  const activeTabMeta = SPEED_VIEW_TABS.find((t) => t.key === activeTab) || SPEED_VIEW_TABS[0];

  return (
    <div className="dex-speed-tier">
      {/* 1. Compact Header */}
      <div className="dex-st-header">
        <div className="dex-st-title-wrap">
          <div className="dex-st-title-line">
            <strong>环境速度线</strong>
            <span className="dex-st-pool-badge">{effectiveSeasonLabel}</span>
            <span className="dex-st-live-compact">
              {rawSpeed === selfEffectiveSpeed ? (
                <>当前 <b>{selfEffectiveSpeed}</b></>
              ) : (
                <>
                  {rawSpeed} → <b>{selfEffectiveSpeed}</b>
                </>
              )}
            </span>
            {activeTags.map((tag) => (
              <span key={tag} className="dex-st-active-tag">{tag}</span>
            ))}
          </div>
        </div>

        <div className="dex-st-head-actions">
          <div className="dex-st-pool-seg" role="group" aria-label="环境范围">
            {POOL_LIMITS.map((lim) => (
              <button
                key={lim}
                type="button"
                className={`dex-st-seg-btn${poolSource === "season" && poolLimit === lim ? " is-active" : ""}`}
                onClick={() => {
                  setPoolSource("season");
                  setPoolLimit(lim);
                }}
              >
                TOP{lim}
              </button>
            ))}
            <button
              type="button"
              className={`dex-st-seg-btn${poolSource === "dex" ? " is-active" : ""}`}
              onClick={() => setPoolSource("dex")}
              title="按全图鉴速度前 100 对比"
            >
              全图鉴
            </button>
          </div>

          <button type="button" className="dex-meta-damage-close" onClick={onClose} title="收起">
            收起
          </button>
        </div>
      </div>

      {/* 2. Single-row Core Modifiers */}
      <SpeedTierModifierStrip
        selfStage={selfStage}
        selfTailwind={selfTailwind}
        effectiveSelfItem={effectiveSelfItem}
        itemSyncedFromLoadout={itemSyncedFromLoadout}
        effectiveSelfAbility={effectiveSelfAbility}
        abilitySyncedFromLoadout={abilitySyncedFromLoadout}
        selfAbilityHints={selfAbilityHints}
        loadoutAbilityName={loadoutAbilityName}
        selfParalyzed={selfParalyzed}
        trickRoom={trickRoom}
        oppTailwind={oppTailwind}
        hasAnyModifier={hasAnyModifier}
        onToggleTailwind={() => setSelfTailwind((v) => !v)}
        onSetItemOverride={setSelfItemOverride}
        onSetAbilityOverride={setSelfAbilityOverride}
        onAdjustStage={setSelfStage}
        onToggleParalyzed={() => setSelfParalyzed((v) => !v)}
        onToggleTrickRoom={() => setTrickRoom((v) => !v)}
        onToggleOppTailwind={() => setOppTailwind((v) => !v)}
        onResetModifiers={handleResetModifiers}
      />

      {/* Loading / Error */}
      {loading && (
        <div className="dex-meta-damage-loading">
          <div className="dex-meta-damage-progress-bar">
            <span style={{ width: "60%" }} />
          </div>
          <span className="dex-meta-damage-progress-text">正在加载赛季热门速度配置…</span>
        </div>
      )}
      {error && <p className="dex-meta-damage-error">{error}</p>}

      {/* 3. Four Focused Perspective Tabs & Benchmark Sections */}
      {!loading && slicedPool.length > 0 && (
        <>
          <div className="dex-st-tabs" role="tablist" aria-label="速度对比视角">
            {tabCounts.map((tc) => {
              const active = activeTab === tc.tab;
              return (
                <button
                  key={tc.tab}
                  type="button"
                  role="tab"
                  aria-selected={active}
                  className={`dex-st-tab${active ? " is-active" : ""}`}
                  onClick={() => setActiveTab(tc.tab)}
                >
                  <div className="dex-st-tab-top">
                    <span className="dex-st-tab-name">{tc.label}</span>
                    <strong className="dex-st-tab-pct">{tc.fasterPct}%</strong>
                  </div>
                  <div className="dex-st-tab-bar">
                    <i style={{ width: `${tc.fasterPct}%` }} />
                  </div>
                  <span className="dex-st-tab-sub">
                    {trickRoom ? "先手" : "已过"} <b>{tc.fasterCount}</b>/{tc.total}
                  </span>
                </button>
              );
            })}
          </div>

          <div className="dex-st-subbar">
            <span className="dex-st-subbar-hint">{activeTabMeta.desc}</span>
            <div className="dex-st-subbar-right">
              {activeTab === "meta" && hasMeta && (
                <label className="dex-st-check">
                  <input
                    type="checkbox"
                    checked={includeScarfVariants}
                    onChange={(e) => setIncludeScarfVariants(e.target.checked)}
                  />
                  <span>含热门围巾变体</span>
                </label>
              )}
              {activeTab !== "meta" && hasMeta && (
                <label className="dex-st-check">
                  <input
                    type="checkbox"
                    checked={onlyMetaRelevant}
                    onChange={(e) => setOnlyMetaRelevant(e.target.checked)}
                  />
                  <span>仅看环境常见该档位</span>
                </label>
              )}
              <input
                type="search"
                value={searchText}
                onChange={(e) => setSearchText(e.target.value)}
                placeholder="搜假想敌…"
                className="dex-st-search"
                aria-label="筛选环境对手"
              />
            </div>
          </div>

          <SpeedTierBenchmarkSections
            pokemonId={pokemonId}
            formId={formId}
            pokemonName={pokemonName}
            selfEffectiveSpeed={selfEffectiveSpeed}
            trickRoom={trickRoom}
            activeTabLabel={activeTabMeta.label}
            searchQuery={q}
            focused={focused}
            filteredNext={filteredNext}
            visibleNext={visibleNext}
            defaultNextVisible={DEFAULT_NEXT_VISIBLE}
            showAllNext={showAllNext}
            onToggleShowAllNext={() => setShowAllNext((v) => !v)}
            solutionMap={solutionMap}
            filteredBeaten={filteredBeaten}
            visibleBeaten={visibleBeaten}
            defaultBeatenVisible={DEFAULT_BEATEN_VISIBLE}
            showAllBeaten={showAllBeaten}
            onToggleShowAllBeaten={() => setShowAllBeaten((v) => !v)}
            scenarios={scenarios}
            showScenarios={showScenarios}
            onToggleShowScenarios={() => setShowScenarios((v) => !v)}
            onApplyScenario={handleApplyScenario}
            onTuneToTarget={handleTuneToTarget}
            onSelectPokemon={onSelectPokemon}
          />
        </>
      )}
    </div>
  );
}
