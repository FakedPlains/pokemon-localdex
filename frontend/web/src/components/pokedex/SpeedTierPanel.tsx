import { useEffect, useMemo, useState } from "react";
import ExternalImage from "../ExternalImage.tsx";
import { useSpeedTierPool, type SpeedPoolSource } from "../../hooks/useSpeedTierPool.ts";
import {
  SPEED_VIEW_TABS,
  applySpeedModifiers,
  computeAllTabCounts,
  computeScenarioMatrix,
  detectSpeedAbilities,
  detectSpeedItemMod,
  evaluateFocusedTab,
  formatModifierTags,
  formatSpeedPokemonName,
  pickRecommendedSpeedNature,
  solveMinSpeedInvestment,
  type SpeedAbilityMod,
  type SpeedBenchmarkItem,
  type SpeedInvestmentSolution,
  type SpeedItemMod,
  type SpeedSideModifiers,
  type SpeedStatMode,
  type SpeedViewTab,
} from "../../utils/speedTierModel.ts";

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

function isSamePokemon(item: SpeedBenchmarkItem, pokemonId: number, formId?: number | null): boolean {
  if (item.pokemonId !== pokemonId) return false;
  if (formId != null && item.formId != null) return item.formId === formId;
  return true;
}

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
  const [selfAbility, setSelfAbility] = useState<SpeedAbilityMod>("none");
  const [selfParalyzed, setSelfParalyzed] = useState(false);
  const [trickRoom, setTrickRoom] = useState(false);
  const [oppTailwind, setOppTailwind] = useState(false);

  useEffect(() => {
    setSelfStage(0);
    setSelfTailwind(false);
    setSelfItemOverride(null);
    setSelfAbility("none");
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

  useEffect(() => {
    setSelfItemOverride(null);
  }, [loadoutItemName]);

  const selfMods: SpeedSideModifiers = useMemo(
    () => ({
      stage: selfStage,
      tailwind: selfTailwind,
      item: effectiveSelfItem,
      ability: selfAbility,
      paralyzed: selfParalyzed,
    }),
    [selfStage, selfTailwind, effectiveSelfItem, selfAbility, selfParalyzed],
  );

  const selfAbilityHints = useMemo(() => detectSpeedAbilities(formAbilities), [formAbilities]);

  const { entries, hasMeta, loading, error, effectiveSeasonLabel } = useSpeedTierPool({
    enabled: true,
    championsSeasonId,
    battleFormat,
    poolSource,
  });

  // Slice by primary ranked species count so secondary split Mega forms don't push out the tail ranks.
  const slicedPool = useMemo(() => {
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
  }, [entries, poolLimit]);

  const selfEffectiveSpeed = useMemo(
    () => applySpeedModifiers(rawSpeed, selfMods),
    [rawSpeed, selfMods],
  );

  const evalOpts = useMemo(
    () => ({
      pool: slicedPool,
      selfEffectiveSpeed,
      statMode,
      level,
      trickRoom,
      onlyMetaRelevant: hasMeta ? onlyMetaRelevant : false,
      includeScarfVariants,
      oppTailwind,
    }),
    [slicedPool, selfEffectiveSpeed, statMode, level, trickRoom, hasMeta, onlyMetaRelevant, includeScarfVariants, oppTailwind],
  );

  const tabCounts = useMemo(() => computeAllTabCounts(evalOpts), [evalOpts]);

  const focused = useMemo(
    () => evaluateFocusedTab({ ...evalOpts, tab: activeTab }),
    [evalOpts, activeTab],
  );

  const scenarios = useMemo(
    () =>
      computeScenarioMatrix({
        rawSpeed,
        pool: slicedPool,
        statMode,
        level,
        trickRoom,
        onlyMetaRelevant: hasMeta ? onlyMetaRelevant : false,
        includeScarfVariants,
        oppTailwind,
      }),
    [rawSpeed, slicedPool, statMode, level, trickRoom, hasMeta, onlyMetaRelevant, includeScarfVariants, oppTailwind],
  );

  // Filter by search query if user types a specific opponent name.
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
    selfAbility !== "none" ||
    selfParalyzed ||
    trickRoom ||
    oppTailwind;

  const handleResetModifiers = () => {
    setSelfStage(0);
    setSelfTailwind(false);
    setSelfItemOverride(loadoutItemMod !== "none" ? "none" : null);
    setSelfAbility("none");
    setSelfParalyzed(false);
    setTrickRoom(false);
    setOppTailwind(false);
  };

  const handleApplyScenario = (scenarioId: string) => {
    setSelfStage(0);
    setSelfTailwind(false);
    setSelfAbility("none");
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
  const scarfScenario = scenarios.find((s) => s.id === "plus1");
  const tailwindScenario = scenarios.find((s) => s.id === "tailwind");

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
      <div className="dex-st-mod-strip">
        <button
          type="button"
          className={`dex-st-chip${selfTailwind ? " is-active" : ""}`}
          aria-pressed={selfTailwind}
          onClick={() => setSelfTailwind((v) => !v)}
        >
          顺风 ×2
        </button>

        <button
          type="button"
          className={`dex-st-chip${effectiveSelfItem === "scarf" ? " is-active" : ""}`}
          aria-pressed={effectiveSelfItem === "scarf"}
          onClick={() => setSelfItemOverride(effectiveSelfItem === "scarf" ? "none" : "scarf")}
          title={effectiveSelfItem === "scarf" && itemSyncedFromLoadout ? "已同步配装道具" : undefined}
        >
          讲究围巾 ×1.5
          {effectiveSelfItem === "scarf" && itemSyncedFromLoadout && <em className="dex-st-sync-dot">配装</em>}
        </button>

        <button
          type="button"
          className={`dex-st-chip${effectiveSelfItem === "booster" ? " is-active" : ""}`}
          aria-pressed={effectiveSelfItem === "booster"}
          onClick={() => setSelfItemOverride(effectiveSelfItem === "booster" ? "none" : "booster")}
        >
          驱劲能量 ×1.5
        </button>

        {selfAbilityHints.length > 0 ? (
          selfAbilityHints.map((hint) => {
            if (hint.mod === "stage_plus") {
              const active = selfStage > 0;
              return (
                <button
                  key={hint.nameZh}
                  type="button"
                  className={`dex-st-chip${active ? " is-active" : ""}`}
                  aria-pressed={active}
                  onClick={() => setSelfStage((s) => (s > 0 ? 0 : 1))}
                  title={`${hint.nameZh}（${hint.condition}）`}
                >
                  {hint.nameZh} {hint.multiplierLabel}
                  {loadoutAbilityName === hint.nameZh && <em className="dex-st-sync-dot">配装</em>}
                </button>
              );
            }
            const abilityMod: SpeedAbilityMod = hint.mod;
            const active = selfAbility === abilityMod;
            return (
              <button
                key={hint.nameZh}
                type="button"
                className={`dex-st-chip${active ? " is-active" : ""}`}
                aria-pressed={active}
                onClick={() => setSelfAbility(active ? "none" : abilityMod)}
                title={`${hint.nameZh}（${hint.condition}）`}
              >
                {hint.nameZh} {hint.multiplierLabel}
                {loadoutAbilityName === hint.nameZh && <em className="dex-st-sync-dot">配装</em>}
              </button>
            );
          })
        ) : (
          <button
            type="button"
            className={`dex-st-chip${selfAbility === "double" ? " is-active" : ""}`}
            aria-pressed={selfAbility === "double"}
            onClick={() => setSelfAbility(selfAbility === "double" ? "none" : "double")}
            title="叶绿素 / 悠游自如 / 拨沙 / 拨雪 / 轻装等"
          >
            特性 ×2
          </button>
        )}

        <span className="dex-st-stage-ctrl" role="group" aria-label="速度能力等级">
          <button
            type="button"
            className="dex-st-stage-btn"
            disabled={selfStage <= -6}
            onClick={() => setSelfStage((s) => Math.max(-6, s - 1))}
            title="速度等级 -1"
          >
            −
          </button>
          <span className={`dex-st-stage-val${selfStage > 0 ? " is-up" : selfStage < 0 ? " is-down" : ""}`}>
            {selfStage > 0 ? `+${selfStage}` : selfStage}级
          </span>
          <button
            type="button"
            className="dex-st-stage-btn"
            disabled={selfStage >= 6}
            onClick={() => setSelfStage((s) => Math.min(6, s + 1))}
            title="速度等级 +1"
          >
            +
          </button>
        </span>

        <button
          type="button"
          className={`dex-st-chip is-warn${selfParalyzed ? " is-active" : ""}`}
          aria-pressed={selfParalyzed}
          onClick={() => setSelfParalyzed((v) => !v)}
        >
          麻痹
        </button>

        <button
          type="button"
          className={`dex-st-chip is-tr${trickRoom ? " is-active" : ""}`}
          aria-pressed={trickRoom}
          onClick={() => setTrickRoom((v) => !v)}
        >
          戏法空间
        </button>

        <button
          type="button"
          className={`dex-st-chip is-opp${oppTailwind ? " is-active" : ""}`}
          aria-pressed={oppTailwind}
          onClick={() => setOppTailwind((v) => !v)}
        >
          对手顺风
        </button>

        {hasAnyModifier && (
          <button type="button" className="dex-st-reset-btn" onClick={handleResetModifiers}>
            重置
          </button>
        )}
      </div>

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

      {/* 3. Four Focused Perspective Tabs */}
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

          {/* Sub-bar: scope nuance + quick search */}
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

          {/* 4. Section A: Next Targets (Actionable, closest ahead of self) */}
          <div className="dex-st-section">
            <div className="dex-st-sec-head">
              <span className="dex-st-sec-title">
                {trickRoom ? "先于我方出手" : "卡在前面 · 差一点就能过"}
                <em className="dex-st-sec-count">{filteredNext.length}</em>
              </span>
              {!q && filteredNext.length > DEFAULT_NEXT_VISIBLE && (
                <button
                  type="button"
                  className="dex-st-expand-link"
                  onClick={() => setShowAllNext((v) => !v)}
                >
                  {showAllNext ? "只看最近 4 只" : `展开全部 (${filteredNext.length})`}
                </button>
              )}
            </div>

            {visibleNext.length === 0 ? (
              <div className="dex-st-all-clear">
                {q ? "没有匹配的更快对手" : `当前速度已${trickRoom ? "慢过" : "领跑"}本视角全部环境对手`}
              </div>
            ) : (
              <div className="dex-st-next-list">
                {visibleNext.map((item) => {
                  const sol = solutionMap.get(item.id);
                  const isSelf = isSamePokemon(item, pokemonId, formId);
                  const displayName = formatSpeedPokemonName(item.nameZh, item.formName);
                  return (
                    <div
                      key={item.id}
                      className={`dex-st-next-row${item.relation === "tie" ? " is-tie" : ""}${isSelf ? " is-self" : ""}`}
                    >
                      <div className="dex-st-opp">
                        {item.usageRank != null && <em className="dex-meta-damage-rank">#{item.usageRank}</em>}
                        {item.imageUrl && (
                          <ExternalImage src={item.imageUrl} alt="" className="dex-meta-damage-icon" />
                        )}
                        <a
                          className="dex-st-opp-name"
                          href={`/pokemon?id=${item.pokemonId}${item.formId ? `&formId=${item.formId}` : ""}`}
                          title={item.resolvedItemName ? `按持有物「${item.resolvedItemName}」解析为该形态（速度种族值 ${item.baseSpe}）` : undefined}
                          onClick={(e) => {
                            e.preventDefault();
                            onSelectPokemon?.(item.pokemonId, item.formId);
                          }}
                        >
                          {displayName.primary}
                          {displayName.suffix && <small>{displayName.suffix}</small>}
                        </a>
                        <span className={`dex-st-build-pill${item.isScarfVariant ? " is-scarf" : ""}`}>
                          {item.buildLabel}
                          {item.usageHint && <em>{item.usageHint}</em>}
                        </span>
                      </div>

                      <div className="dex-st-next-right">
                        <span className="dex-st-opp-speed">{item.speed}</span>
                        <span className={`dex-st-delta${item.relation === "tie" ? " is-tie" : ""}`}>
                          {item.relation === "tie" ? "同速" : `${trickRoom ? "慢" : "差"}${Math.abs(item.margin)}`}
                        </span>
                        {sol && sol.achievable && !sol.alreadyBeating ? (
                          <button
                            type="button"
                            className="dex-st-tune-btn"
                            onClick={() => handleTuneToTarget(sol)}
                            title={`一键调整速度至 ${sol.resultingEffectiveSpeed} 刚好压过`}
                          >
                            {sol.label}
                          </button>
                        ) : (
                          <span className="dex-st-unreach">{sol?.label || "不可超"}</span>
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          {/* 5. Self Watershed Divider */}
          <div className={`dex-st-watershed${trickRoom ? " is-tr" : ""}`}>
            <span className="dex-st-self-dot" aria-hidden="true" />
            <span className="dex-st-ws-text">
              <strong>{pokemonName}</strong> 当前{trickRoom ? "空间" : ""}速度 <b>{selfEffectiveSpeed}</b>
            </span>
            <span className="dex-st-ws-summary">
              {trickRoom ? "先手" : "已过"} <b>{focused.fasterCount}</b> / {focused.total} 个{activeTabMeta.label}
              {focused.tieCount > 0 ? ` · ${focused.tieCount} 同速` : ""}
            </span>
          </div>

          {/* 6. Section B: Beaten Opponents (Watershed-first Compact Grid) */}
          <div className="dex-st-section">
            <div className="dex-st-sec-head">
              <span className="dex-st-sec-title">
                {trickRoom ? "我方可先手压制" : `已超越的${activeTabMeta.label}`}
                <em className="dex-st-sec-count is-good">{filteredBeaten.length}</em>
                {filteredBeaten.length > 0 && (
                  <small className="dex-st-sec-note">按最接近当前速度排前</small>
                )}
              </span>
              {!q && filteredBeaten.length > DEFAULT_BEATEN_VISIBLE && (
                <button
                  type="button"
                  className="dex-st-expand-link"
                  onClick={() => setShowAllBeaten((v) => !v)}
                >
                  {showAllBeaten ? "收起列表" : `展开全部 (${filteredBeaten.length})`}
                </button>
              )}
            </div>

            {visibleBeaten.length === 0 ? (
              <div className="dex-st-empty">
                {q ? "没有匹配的已超越对手" : "当前速度暂未超越本视角内的环境对手，可拉高速度或开启顺风/围巾试算"}
              </div>
            ) : (
              <div className="dex-st-beaten-grid">
                {visibleBeaten.map((item) => {
                  const isExact = item.margin <= 2;
                  const isSelf = isSamePokemon(item, pokemonId, formId);
                  const displayName = formatSpeedPokemonName(item.nameZh, item.formName);
                  const fullLabel = displayName.suffix ? `${displayName.primary} ${displayName.suffix}` : displayName.primary;
                  return (
                    <a
                      key={item.id}
                      className={`dex-st-beaten-card${isExact ? " is-exact" : ""}${isSelf ? " is-self" : ""}`}
                      href={`/pokemon?id=${item.pokemonId}${item.formId ? `&formId=${item.formId}` : ""}`}
                      onClick={(e) => {
                        e.preventDefault();
                        onSelectPokemon?.(item.pokemonId, item.formId);
                      }}
                      title={`#${item.usageRank ?? "—"} ${fullLabel} · ${item.buildLabel} ${item.speed}（${trickRoom ? "比对方慢" : "快"}${item.margin}${item.resolvedItemName ? ` · ${item.resolvedItemName}` : ""}）`}
                    >
                      {item.imageUrl && (
                        <ExternalImage src={item.imageUrl} alt="" className="dex-st-beaten-icon" />
                      )}
                      <div className="dex-st-beaten-info">
                        <span className="dex-st-beaten-name">
                          {displayName.primary}
                          {displayName.suffix && <small>{displayName.suffix}</small>}
                        </span>
                        <span className="dex-st-beaten-meta">
                          <span className={item.isScarfVariant ? "is-scarf-text" : ""}>{item.buildLabel}</span>
                          {item.usageRank != null && <em>#{item.usageRank}</em>}
                        </span>
                      </div>
                      <div className="dex-st-beaten-speed">
                        <strong>{item.speed}</strong>
                        <small className={isExact ? "is-exact-text" : ""}>
                          {item.margin === 1 ? "压线+1" : `+${item.margin}`}
                        </small>
                      </div>
                    </a>
                  );
                })}
              </div>
            )}
          </div>

          {/* 7. Collapsible Multi-Scenario Control Summary */}
          <div className="dex-st-scenario-wrap">
            <button
              type="button"
              className="dex-st-scenario-toggle"
              onClick={() => setShowScenarios((v) => !v)}
              aria-expanded={showScenarios}
            >
              <span>
                多维控速收益：
                {scarfScenario && <> 围巾/+1 可过 <b>{scarfScenario.metaBeatPct}%</b> 热门</>}
                {tailwindScenario && <> · 顺风可过 <b>{tailwindScenario.maxBeatPct}%</b> 极速</>}
              </span>
              <span>{showScenarios ? "收起 ▴" : "展开统计 ▾"}</span>
            </button>

            {showScenarios && (
              <div className="dex-st-scenario-grid">
                {scenarios.map((sc) => (
                  <button
                    key={sc.id}
                    type="button"
                    className="dex-st-scenario-card"
                    onClick={() => handleApplyScenario(sc.id)}
                    title={`点击将我方条件切至「${sc.label}」`}
                  >
                    <div className="dex-st-sc-head">
                      <span>{sc.label}</span>
                      <em>{sc.multiplierText}</em>
                    </div>
                    <strong className="dex-st-sc-speed">{sc.effectiveSpeed}</strong>
                    <div className="dex-st-sc-metrics">
                      <span>热门 {sc.metaBeatPct}%</span>
                      <span>极速 {sc.maxBeatPct}%</span>
                    </div>
                  </button>
                ))}
              </div>
            )}
          </div>
        </>
      )}
    </div>
  );
}
