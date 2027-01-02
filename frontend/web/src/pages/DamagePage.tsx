import { useState, useEffect, useCallback, useMemo, useRef } from "react";
import { unifiedApi } from "../utils/api.ts";
import { createLatestRequestGuard, isAbortError } from "../utils/latestRequest.ts";
import { useToast } from "../components/Toast.jsx";
import CustomSelect from "../components/CustomSelect.jsx";
import { GENERATION_OPTIONS } from "@pokemon-localdex/store-types/constants";
import { createDraftMember } from "../utils/helpers.ts";
import { buildDamageRequest, buildDamageResult } from "../components/damage/damageCalculation.ts";
import { getAbilityFieldMapping } from "../components/damage/damageConstants.ts";
import DamageResultPanel from "../components/damage/DamageResultPanel.jsx";
import FieldControlPanel from "../components/damage/FieldControlPanel.jsx";
import MoveExtrasPanel from "../components/damage/MoveExtrasPanel.jsx";
import MoveSlotPanel from "../components/damage/MoveSlotPanel.jsx";
import PokemonConfigPanel from "../components/damage/PokemonConfigPanel.jsx";
import useDamageMoves from "../components/damage/useDamageMoves.js";
import useDamageSideState, { countActiveSideModifiers } from "../components/damage/useDamageSideState.ts";
import useDamageStatMode from "../components/damage/useDamageStatMode.js";
import useFieldState from "../components/damage/useFieldState.js";
import useMoveExtraState from "../components/damage/useMoveExtraState.ts";
import usePokemonDetails from "../components/damage/usePokemonDetails.js";
import StatusPanel from "../components/damage/StatusPanel.jsx";
import { useIsNarrow } from "../hooks/useIsNarrow.ts";
import {
  consumeDamageTransfer,
  getCachedChampionsSeasons,
  loadChampionsSeasons,
} from "../utils/usagePreset.ts";
import type { ChampionsSeasonSummary } from "@pokemon-localdex/store-types";

// ── 类型定义 ──
// ══════════════════════════════════════════════════════════════

interface DraftMember {
  pokemonId: string;
  nameZh: string;
  configName: string;
  level: number;
  itemId: string;
  itemName?: string;
  abilityId: string;
  abilityName?: string;
  nature: string;
  moves: string[];
  ivs: Record<string, number>;
  evs: Record<string, number>;
  sps?: Record<string, number>;
  formId?: string;
  statMode?: string;
  [key: string]: unknown;
}

interface DamageResult {
  [key: string]: unknown;
}

type MobileTab = "atk" | "def" | "field";

const GENERATION_SELECT_OPTIONS = [
  { value: "0", label: "Champions (SP)" },
  ...[...GENERATION_OPTIONS].reverse().map((g) => ({
    value: String(g),
    label: `第${g}世代`,
  })),
];

//  主页面
// ══════════════════════════════════════════════════════════════

export default function DamagePage() {
  const toast = useToast();
  const isNarrow = useIsNarrow();

  // ── 窄屏分区 Tab（保持三栏组件挂载以保留局部搜索与展开状态） ──
  const [mobileTab, setMobileTab] = useState<MobileTab>("atk");

  // ── 世代 ──
  const [generation, setGeneration] = useState("0");
  const isChampions = Number(generation) === 0;

  // ── 攻守双方 ──
  const [attacker, setAttacker] = useState<DraftMember>(() => ({ ...createDraftMember(), statMode: "classic" }));
  const [defender, setDefender] = useState<DraftMember>(() => ({ ...createDraftMember(), statMode: "classic" }));

  // ── 等级（攻守共享） ──
  const [level, setLevel] = useState(50);

  // ── 招式（攻守双方各4个槽位） ──
  const {
    atkMoves,
    atkMovesInfo,
    atkSelectedSlot,
    defMoves,
    defMovesInfo,
    defSelectedSlot,
    selectedMove,
    calcDirection,
    handleAtkSetMove,
    handleAtkSelectSlot,
    handleDefSetMove,
    handleDefSelectSlot,
    syncMovesFromConfig,
    clearAttackerMoves,
    clearDefenderMoves,
    resetMoves,
    swapMoves,
  } = useDamageMoves();
  const attackerMoveExtras = useMoveExtraState();
  const defenderMoveExtras = useMoveExtraState();

  // ── 场地环境（weather/terrain/gravity/magicRoom/wonderRoom/灾厄四宝） ──
  const [battleMode, setBattleMode] = useState<"singles" | "doubles">("doubles");
  const { field, setField, toggleField, resetField } = useFieldState();

  // ── 攻守双方状态 ──
  const attackerSide = useDamageSideState();
  const defenderSide = useDamageSideState();

  // ── 攻守双方太晶属性 (0=无, 1..18=标准属性, 99=星晶) ──
  const [atkTeraType, setAtkTeraType] = useState(0);
  const [defTeraType, setDefTeraType] = useState(0);

  // ── 计算结果 ──
  const [result, setResult] = useState<DamageResult | null>(null);
  const [calculating, setCalculating] = useState(false);
  const calcGuardRef = useRef(createLatestRequestGuard());

  useEffect(() => {
    const guard = calcGuardRef.current;
    return () => guard.invalidate();
  }, []);

  // ── 全局数据（复用进程级 Champions 赛季缓存，与盒子/队伍页同步） ──
  const { attackerDetail, defenderDetail } = usePokemonDetails(attacker.pokemonId, defender.pokemonId);
  const [championsSeasons, setChampionsSeasons] = useState<ChampionsSeasonSummary[]>(
    () => getCachedChampionsSeasons() || [],
  );
  const [seasonsLoading, setSeasonsLoading] = useState(() => getCachedChampionsSeasons() === null);

  useEffect(() => {
    const cached = getCachedChampionsSeasons();
    if (cached !== null) {
      setChampionsSeasons(cached);
      setSeasonsLoading(false);
      return;
    }
    let cancelled = false;
    setSeasonsLoading(true);
    loadChampionsSeasons()
      .then((list) => {
        if (!cancelled) {
          setChampionsSeasons(list);
          setSeasonsLoading(false);
        }
      })
      .catch(() => {
        if (!cancelled) setSeasonsLoading(false);
      });
    return () => { cancelled = true; };
  }, []);

  // Consume one-shot transfer preset from Pokedex or Teams page.
  useEffect(() => {
    const transfer = consumeDamageTransfer();
    if (!transfer) return;
    if (transfer.generation !== undefined) setGeneration(transfer.generation);
    if (transfer.battleMode) setBattleMode(transfer.battleMode);
    const merged = { ...createDraftMember(), ...transfer.member } as DraftMember;
    if (transfer.side === "atk") {
      setAttacker(merged);
      syncMovesFromConfig(merged, "atk");
    } else {
      setDefender(merged);
      syncMovesFromConfig(merged, "def");
      setMobileTab("def");
    }
    toast.success(`已载入「${merged.nameZh || "宝可梦"}」主流配置至${transfer.side === "atk" ? "攻击方" : "防守方"}`);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Sync Classic EV <-> Champions SP mode when generation toggles.
  useDamageStatMode(isChampions, setAttacker, setDefender);

  // ── 特性 → 天气/场地自动联动 ──
  // autoFieldRef tracks fields set automatically by abilities; once user manually overrides a field, auto-sync yields control.
  const autoFieldRef = useRef<{ weather: number; terrain: number }>({ weather: 0, terrain: 0 });
  const prevAtkAbilityRef = useRef(attacker.abilityId);
  const prevDefAbilityRef = useRef(defender.abilityId);
  const prevGenerationRef = useRef(generation);

  const fieldRef = useRef(field);
  fieldRef.current = field;

  // Defender's entry ability overrides attacker's, matching battle send-out order.
  const resolveAutoValue = useCallback(
    (fieldType: "weather" | "terrain", gen: string | number): number => {
      const sides = [defender.abilityId, attacker.abilityId];
      for (const abilityId of sides) {
        if (!abilityId) continue;
        const mapping = getAbilityFieldMapping(abilityId, gen);
        if (mapping && mapping.type === fieldType) {
          return mapping.value;
        }
      }
      return 0;
    },
    [attacker.abilityId, defender.abilityId],
  );

  useEffect(() => {
    const prevAtkId = prevAtkAbilityRef.current;
    const prevDefId = prevDefAbilityRef.current;
    const prevGen = prevGenerationRef.current;
    const atkChanged = attacker.abilityId !== prevAtkId;
    const defChanged = defender.abilityId !== prevDefId;
    const genChanged = generation !== prevGen;
    prevAtkAbilityRef.current = attacker.abilityId;
    prevDefAbilityRef.current = defender.abilityId;
    prevGenerationRef.current = generation;

    if (!atkChanged && !defChanged && !genChanged) return;

    const currentField = fieldRef.current;
    const fieldTypes = ["weather", "terrain"] as const;

    for (const fieldType of fieldTypes) {
      const prevAutoValue = autoFieldRef.current[fieldType];
      const currentValue = currentField[fieldType];

      if (prevAutoValue > 0 && currentValue !== prevAutoValue) {
        autoFieldRef.current[fieldType] = 0;
        continue;
      }

      const resolved = resolveAutoValue(fieldType, generation);

      if (resolved > 0) {
        if (resolved !== prevAutoValue) {
          setField(fieldType, resolved);
          autoFieldRef.current[fieldType] = resolved;
        }
      } else if (prevAutoValue > 0) {
        setField(fieldType, 0);
        autoFieldRef.current[fieldType] = 0;
      }
    }
  }, [attacker.abilityId, defender.abilityId, generation, setField, resolveAutoValue]);

  // ── 伤害计算（支持双向：calcDirection 决定谁攻谁守） ──
  const handleCalculate = useCallback(async () => {
    if (!selectedMove?.id || !attacker.pokemonId || !defender.pokemonId) return;

    const token = calcGuardRef.current.next();
    setCalculating(true);
    try {
      const { payload, meta } = buildDamageRequest({
        selectedMove,
        calcDirection,
        attacker,
        attackerDetail,
        defender,
        defenderDetail,
        generation,
        isChampions,
        level,
        critical: attackerMoveExtras.values.critical,
        moveHits: attackerMoveExtras.values.moveHits,
        useZ: attackerMoveExtras.values.useZ,
        useMax: attackerMoveExtras.values.useMax,
        timesUsed: attackerMoveExtras.values.timesUsed,
        timesUsedWithMetronome: attackerMoveExtras.values.timesUsedWithMetronome,
        isStellarFirstUse: attackerMoveExtras.values.isStellarFirstUse,
        defCritical: defenderMoveExtras.values.critical,
        defMoveHits: defenderMoveExtras.values.moveHits,
        defUseZ: defenderMoveExtras.values.useZ,
        defUseMax: defenderMoveExtras.values.useMax,
        defTimesUsed: defenderMoveExtras.values.timesUsed,
        defTimesUsedWithMetronome: defenderMoveExtras.values.timesUsedWithMetronome,
        defIsStellarFirstUse: defenderMoveExtras.values.isStellarFirstUse,
        battleMode,
        weather: field.weather,
        terrain: field.terrain,
        gravity: field.gravity,
        magicRoom: field.magicRoom,
        wonderRoom: field.wonderRoom,
        beadsOfRuin: field.beadsOfRuin,
        tabletsOfRuin: field.tabletsOfRuin,
        swordOfRuin: field.swordOfRuin,
        vesselOfRuin: field.vesselOfRuin,
        atkTeraType,
        defTeraType,
        atkSide: attackerSide.values,
        defSide: defenderSide.values,
      });

      const calcResult = await unifiedApi("/battle/damage", {
        method: "POST",
        body: JSON.stringify(payload),
        signal: token.signal,
      });

      if (!token.isCurrent()) return;
      setResult(buildDamageResult(calcResult.data, meta));
    } catch (err: unknown) {
      if (!token.isCurrent() || isAbortError(err)) return;
      const message = err instanceof Error ? err.message : "未知错误";
      toast.error("计算失败: " + message);
    } finally {
      if (token.isCurrent()) {
        setCalculating(false);
      }
    }
  }, [toast, selectedMove, calcDirection, attacker, attackerDetail, defender, defenderDetail, generation, isChampions, level,
    attackerMoveExtras.values, defenderMoveExtras.values,
    battleMode, field,
    atkTeraType, defTeraType,
    attackerSide.values, defenderSide.values]);

  const calcRef = useRef(handleCalculate);
  calcRef.current = handleCalculate;

  // Calculate immediately when selected move changes.
  useEffect(() => {
    if (selectedMove && attacker.pokemonId && defender.pokemonId) {
      calcRef.current();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedMove]);

  // Debounced recalculation when any combatant, field, or modifier changes.
  const recalcKey = useMemo(() => JSON.stringify({
    atk: [attacker.pokemonId, attacker.formId, attacker.natureId, attacker.nature, attacker.champNatureId, attacker.champNature, attacker.abilityId, attacker.itemId, attacker.evs, attacker.sps, attacker.ivs],
    def: [defender.pokemonId, defender.formId, defender.natureId, defender.nature, defender.champNatureId, defender.champNature, defender.abilityId, defender.itemId, defender.evs, defender.sps, defender.ivs],
    level, generation, calcDirection,
    atkExtras: attackerMoveExtras.recalcKey,
    defExtras: defenderMoveExtras.recalcKey,
    battleMode, field,
    atkTeraType, defTeraType,
    atkSide: attackerSide.recalcKey,
    defSide: defenderSide.recalcKey,
  }), [attacker, defender, level, generation, calcDirection,
    attackerMoveExtras.recalcKey, defenderMoveExtras.recalcKey,
    battleMode, field, atkTeraType, defTeraType,
    attackerSide.recalcKey, defenderSide.recalcKey]);

  useEffect(() => {
    if (!selectedMove || !attacker.pokemonId || !defender.pokemonId) return;
    const timer = setTimeout(() => calcRef.current(), 500);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [recalcKey]);

  // Swap attacker and defender including moves, Tera types, move extras, and side modifiers.
  const handleSwapSides = useCallback(() => {
    if (!attacker.pokemonId && !defender.pokemonId) return;
    const prevAtk = attacker;
    const prevDef = defender;
    const prevAtkTera = atkTeraType;
    const prevDefTera = defTeraType;
    const prevAtkSide = attackerSide.values;
    const prevDefSide = defenderSide.values;
    const prevAtkExtras = attackerMoveExtras.values;
    const prevDefExtras = defenderMoveExtras.values;

    setAttacker(prevDef);
    setDefender(prevAtk);
    setAtkTeraType(prevDefTera);
    setDefTeraType(prevAtkTera);
    attackerSide.replaceValues(prevDefSide);
    defenderSide.replaceValues(prevAtkSide);
    attackerMoveExtras.replaceValues(prevDefExtras);
    defenderMoveExtras.replaceValues(prevAtkExtras);
    swapMoves();
  }, [attacker, defender, atkTeraType, defTeraType, attackerSide, defenderSide, attackerMoveExtras, defenderMoveExtras, swapMoves]);

  const handleReset = useCallback(() => {
    calcGuardRef.current.invalidate();
    setCalculating(false);
    setAttacker({ ...createDraftMember(), statMode: isChampions ? "champions" : "classic" });
    setDefender({ ...createDraftMember(), statMode: isChampions ? "champions" : "classic" });
    resetMoves();
    attackerMoveExtras.reset();
    defenderMoveExtras.reset();
    setAtkTeraType(0);
    setDefTeraType(0);
    attackerSide.resetAll();
    defenderSide.resetAll();
    autoFieldRef.current = { weather: 0, terrain: 0 };
    resetField();
    setResult(null);
  }, [attackerMoveExtras, attackerSide, defenderMoveExtras, defenderSide, isChampions, resetMoves, resetField]);

  const activeFieldAndStatusCount = useMemo(() => {
    const fieldCount =
      (field.weather > 0 ? 1 : 0) +
      (field.terrain > 0 ? 1 : 0) +
      (field.gravity ? 1 : 0) +
      (field.magicRoom ? 1 : 0) +
      (field.wonderRoom ? 1 : 0) +
      (field.beadsOfRuin ? 1 : 0) +
      (field.tabletsOfRuin ? 1 : 0) +
      (field.swordOfRuin ? 1 : 0) +
      (field.vesselOfRuin ? 1 : 0);
    return fieldCount + countActiveSideModifiers(attackerSide.values) + countActiveSideModifiers(defenderSide.values);
  }, [field, attackerSide.values, defenderSide.values]);

  const isAtkAttacking = Boolean(selectedMove) && calcDirection === "atk";
  const isDefAttacking = Boolean(selectedMove) && calcDirection === "def";
  const canSwap = Boolean(attacker.pokemonId || defender.pokemonId);

  return (
    <section className="dc-workbench">
      <div className="panel dc-page">
        {/* ── 单行工作台顶栏（对齐队伍工作台 tw-topbar） ── */}
        <header className="dc-topbar">
          <div className="dc-topbar-left">
            <h2 className="dc-title">伤害计算器</h2>
            <span className="dc-mode-badge">
              {isChampions ? "Champions · SP" : `第${generation}世代`}
            </span>
          </div>

          <div className="dc-topbar-right">
            <CustomSelect
              className="dc-gen-select-wrap"
              value={generation}
              options={GENERATION_SELECT_OPTIONS}
              onChange={(val) => {
                calcGuardRef.current.invalidate();
                setCalculating(false);
                setGeneration(val);
                setResult(null);
              }}
            />

            {!isChampions && (
              <label className="dc-level-inline">
                <span className="dc-level-inline-label">Lv.</span>
                <input
                  className="dc-level-inline-input"
                  type="number"
                  min={1}
                  max={100}
                  value={level}
                  onChange={(e) => setLevel(Math.max(1, Math.min(100, Number(e.target.value) || 50)))}
                />
              </label>
            )}

            <div className="dc-format-seg" role="group" aria-label="对战格式">
              <button
                type="button"
                className={`dc-mode-btn${battleMode === "singles" ? " is-active" : ""}`}
                aria-pressed={battleMode === "singles"}
                onClick={() => setBattleMode("singles")}
              >
                单打
              </button>
              <button
                type="button"
                className={`dc-mode-btn${battleMode === "doubles" ? " is-active" : ""}`}
                aria-pressed={battleMode === "doubles"}
                onClick={() => setBattleMode("doubles")}
              >
                双打
              </button>
            </div>

            <button
              type="button"
              className="dc-topbar-btn"
              disabled={!canSwap}
              onClick={handleSwapSides}
              title="互换攻击方与防守方配置"
            >
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d="M7 16V4m0 0L3 8m4-4l4 4" />
                <path d="M17 8v12m0 0l4-4m-4 4l-4-4" />
              </svg>
              <span>互换</span>
            </button>

            <button type="button" className="dc-topbar-btn dc-btn-reset" onClick={handleReset}>
              <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d="M3 12a9 9 0 1 1 3 6.36" /><path d="M3 21v-6h6" />
              </svg>
              <span>重置</span>
            </button>
          </div>
        </header>

        {/* ── 窄屏结果置顶 + 分区切换栏（≤900px） ── */}
        {isNarrow && (
          <div className="dc-mobile-stage">
            <DamageResultPanel result={result} calculating={calculating} />
            <div className="dc-mobile-tabs" role="tablist" aria-label="伤害计算分区">
              <button
                type="button"
                role="tab"
                aria-selected={mobileTab === "atk"}
                className={`dc-mobile-tab${mobileTab === "atk" ? " is-active" : ""}`}
                onClick={() => setMobileTab("atk")}
              >
                <span className="dc-side-dot dc-side-dot-atk" />
                <span className="dc-mobile-tab-text">{attacker.nameZh || "攻击方"}</span>
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={mobileTab === "def"}
                className={`dc-mobile-tab${mobileTab === "def" ? " is-active" : ""}`}
                onClick={() => setMobileTab("def")}
              >
                <span className="dc-side-dot dc-side-dot-def" />
                <span className="dc-mobile-tab-text">{defender.nameZh || "防守方"}</span>
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={mobileTab === "field"}
                className={`dc-mobile-tab${mobileTab === "field" ? " is-active" : ""}`}
                onClick={() => setMobileTab("field")}
              >
                <span className="dc-mobile-tab-text">战场与状态</span>
                {activeFieldAndStatusCount > 0 && (
                  <span className="dc-count-pill">{activeFieldAndStatusCount}</span>
                )}
              </button>
            </div>
          </div>
        )}

        {/* ── 三栏 Bento 主体：攻击方 | 中栏(结果+场地+状态) | 防守方 ── */}
        <div className="dc-main-layout">
          {/* ═══ 左栏：攻击方招式 + 宝可梦 ═══ */}
          <div className={`dc-side-col${isNarrow ? (mobileTab !== "atk" ? " is-mobile-hidden" : " shared-tab-pane") : ""}`}>
            {attacker.pokemonId && (
              <div className={`dc-card dc-move-section${isAtkAttacking ? " is-active-side" : ""}`}>
                <div className="dc-card-head">
                  <div className="dc-card-title-group">
                    <span className="dc-side-dot dc-side-dot-atk" />
                    <span className="dc-section-title">攻击方招式</span>
                  </div>
                  <span className="dc-card-hint">点选招式即时计算</span>
                </div>
                <MoveSlotPanel
                  moves={atkMoves}
                  movesInfo={atkMovesInfo}
                  selectedIndex={atkSelectedSlot}
                  onSelectSlot={handleAtkSelectSlot}
                  pokemonId={attacker.pokemonId}
                  generation={generation}
                  formId={attacker.formId}
                  onSetMove={handleAtkSetMove}
                />
                <MoveExtrasPanel
                  generation={generation}
                  {...attackerMoveExtras.panelProps}
                  teraType={atkTeraType}
                  itemName={attacker.itemName}
                />
              </div>
            )}
            <PokemonConfigPanel
              title="攻击方"
              side="atk"
              isActiveAttacker={isAtkAttacking}
              member={attacker}
              detail={attackerDetail}
              isChampions={isChampions}
              onChange={setAttacker}
              onClear={() => {
                calcGuardRef.current.invalidate();
                setCalculating(false);
                setAttacker({ ...createDraftMember(), statMode: isChampions ? "champions" : "classic" });
                attackerSide.setAbilityOn(false);
                clearAttackerMoves();
                setResult(null);
              }}
              boosts={attackerSide.values.boost}
              onBoostChange={attackerSide.onBoostChange}
              level={level}
              onMovesSync={(cfg: Record<string, unknown>) => syncMovesFromConfig(cfg, "atk")}
              curHP={attackerSide.values.curHP}
              onCurHPChange={attackerSide.setCurHP}
              abilityOn={attackerSide.values.abilityOn}
              setAbilityOn={attackerSide.setAbilityOn}
              teraType={atkTeraType}
              setTeraType={setAtkTeraType}
              generation={generation}
              battleMode={battleMode}
              championsSeasons={championsSeasons}
              seasonsLoading={seasonsLoading}
            />
          </div>

          {/* ═══ 中栏：结果主角（桌面端）+ 战场环境 + 双方状态 ═══ */}
          <div className={`dc-center-col${isNarrow ? (mobileTab !== "field" ? " is-mobile-hidden" : " shared-tab-pane") : ""}`}>
            {!isNarrow && (
              <DamageResultPanel result={result} calculating={calculating} />
            )}

            <FieldControlPanel
              field={field}
              setField={setField}
              toggleField={toggleField}
              onResetField={resetField}
            />

            <div className="dc-status-row">
              <StatusPanel
                label="攻击方状态"
                side="atk"
                {...attackerSide.panelProps}
                generation={generation}
              />
              <StatusPanel
                label="防守方状态"
                side="def"
                {...defenderSide.panelProps}
                generation={generation}
              />
            </div>
          </div>

          {/* ═══ 右栏：防守方招式 + 宝可梦 ═══ */}
          <div className={`dc-side-col${isNarrow ? (mobileTab !== "def" ? " is-mobile-hidden" : " shared-tab-pane") : ""}`}>
            {defender.pokemonId && (
              <div className={`dc-card dc-move-section${isDefAttacking ? " is-active-side" : ""}`}>
                <div className="dc-card-head">
                  <div className="dc-card-title-group">
                    <span className="dc-side-dot dc-side-dot-def" />
                    <span className="dc-section-title">防守方招式</span>
                  </div>
                  <span className="dc-card-hint">点选可反向算伤</span>
                </div>
                <MoveSlotPanel
                  moves={defMoves}
                  movesInfo={defMovesInfo}
                  selectedIndex={defSelectedSlot}
                  onSelectSlot={handleDefSelectSlot}
                  pokemonId={defender.pokemonId}
                  generation={generation}
                  formId={defender.formId}
                  onSetMove={handleDefSetMove}
                />
                <MoveExtrasPanel
                  generation={generation}
                  {...defenderMoveExtras.panelProps}
                  teraType={defTeraType}
                  itemName={defender.itemName}
                />
              </div>
            )}
            <PokemonConfigPanel
              title="防守方"
              side="def"
              isActiveAttacker={isDefAttacking}
              member={defender}
              detail={defenderDetail}
              isChampions={isChampions}
              onChange={setDefender}
              onClear={() => {
                calcGuardRef.current.invalidate();
                setCalculating(false);
                setDefender({ ...createDraftMember(), statMode: isChampions ? "champions" : "classic" });
                defenderSide.setAbilityOn(false);
                clearDefenderMoves();
                setResult(null);
              }}
              boosts={defenderSide.values.boost}
              onBoostChange={defenderSide.onBoostChange}
              level={level}
              onMovesSync={(cfg: Record<string, unknown>) => syncMovesFromConfig(cfg, "def")}
              curHP={defenderSide.values.curHP}
              onCurHPChange={defenderSide.setCurHP}
              abilityOn={defenderSide.values.abilityOn}
              setAbilityOn={defenderSide.setAbilityOn}
              teraType={defTeraType}
              setTeraType={setDefTeraType}
              generation={generation}
              battleMode={battleMode}
              championsSeasons={championsSeasons}
              seasonsLoading={seasonsLoading}
            />
          </div>
        </div>
      </div>
    </section>
  );
}
