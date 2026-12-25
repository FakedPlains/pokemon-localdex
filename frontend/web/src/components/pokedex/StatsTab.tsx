import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  NATURE_EFFECTS_BY_ID,
  STAT_KEYS,
  STAT_LABELS_BY_ID,
  STAT_LABELS_SHORT,
  TYPE_CHART_BY_ID,
  TYPE_IDS,
  TYPE_OPTIONS,
  natureNameToId,
  typeNameToId,
} from "@pokemon-localdex/store-types/constants";
import type { PokemonUsageData, PokemonUsageItem } from "@pokemon-localdex/store-types";
import { getPokemonPreviewImage } from "../../utils/helpers.js";
import { createTeamMemberSnapshot, saveBoxConfig, saveTeam } from "../../utils/teamStorage.js";
import { flyPokemonToBox } from "../../utils/boxFly.ts";
import { primeEntityCache } from "../../utils/entityHydration.ts";
import { saveDamageTransfer } from "../../utils/usagePreset.ts";
import { formatUsagePercent, pickDamagingUsageMoves } from "../../utils/usageLearnset.ts";
import { convertEvsToSps } from "../../utils/statCalcModel";
import { useToast } from "../Toast.jsx";
import ExternalImage from "../ExternalImage.tsx";
import InlineStatCalculator from "./InlineStatCalculator";
import TeamPickerModal from "./TeamPickerModal.jsx";
import MetaDamagePreview from "./MetaDamagePreview";
import { buildMetaDamageFingerprint, useMetaDamagePreview } from "../../hooks/useMetaDamagePreview.ts";
import type { PokemonDetail, DisplayVariant } from "./types";

/* ── Types ── */
interface CalcValues {
  level: number;
  nature: string;
  ivs: Record<string, number>;
  evs: Record<string, number>;
  statMode: "classic" | "champions";
  sps: Record<string, number>;
  champNature: string;
}

export interface BattleLoadoutMove {
  id?: number | null;
  nameZh: string;
  type?: string;
}

export interface BattleLoadout {
  abilityId: string;
  abilityName: string;
  itemId: string;
  itemName: string;
  itemImageUrl: string;
  moves: BattleLoadoutMove[];
}

export interface StatApplyPreset {
  nature?: string;
  sps?: Record<string, number>;
  nonce?: number;
}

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

function getNatureHint(natureName: string): string {
  const id = natureNameToId(natureName);
  const eff = id ? NATURE_EFFECTS_BY_ID[id] : undefined;
  if (!eff) return "无修正";
  return `+${STAT_LABELS_BY_ID[eff.up]} -${STAT_LABELS_BY_ID[eff.down]}`;
}

function isSameSpread(
  current: Record<string, number> | undefined,
  target: { hp: number; atk: number; def: number; spa: number; spd: number; spe: number },
): boolean {
  if (!current) return false;
  return STAT_KEYS.every((k) => Number(current[k] || 0) === Number(target[k as keyof typeof target] || 0));
}

/* ─── Type Coverage Summary (exported for Bento bottom card) ─── */
interface CoverageSummaryProps {
  primaryType: string | null;
  secondaryType: string | null;
}

export function TypeCoverageSummary({ primaryType, secondaryType }: CoverageSummaryProps) {
  const coverage = useMemo(() => {
    const primaryId = typeNameToId(primaryType);
    const secondaryId = typeNameToId(secondaryType);

    const offSuper: { name: string; mult: number }[] = [];
    const offResist: { name: string; mult: number }[] = [];
    const offImmune: { name: string; mult: number }[] = [];

    for (let i = 0; i < TYPE_IDS.length; i++) {
      const defId = TYPE_IDS[i];
      let bestMult = 1;
      if (primaryId) {
        const idx = TYPE_IDS.indexOf(defId);
        if (idx >= 0) bestMult = TYPE_CHART_BY_ID[primaryId][idx];
      }
      if (secondaryId && secondaryId !== primaryId) {
        const idx = TYPE_IDS.indexOf(defId);
        if (idx >= 0) bestMult = Math.max(bestMult, TYPE_CHART_BY_ID[secondaryId][idx]);
      }
      const name = TYPE_OPTIONS[i].nameZh;
      if (bestMult >= 2) offSuper.push({ name, mult: bestMult });
      else if (bestMult > 0 && bestMult < 1) offResist.push({ name, mult: bestMult });
      else if (bestMult === 0) offImmune.push({ name, mult: bestMult });
    }

    const defWeak: { name: string; mult: number }[] = [];
    const defResist: { name: string; mult: number }[] = [];
    const defImmune: { name: string; mult: number }[] = [];

    for (let i = 0; i < TYPE_IDS.length; i++) {
      const atkId = TYPE_IDS[i];
      const row = TYPE_CHART_BY_ID[atkId];
      let mult = 1;
      if (primaryId) {
        const idx = TYPE_IDS.indexOf(primaryId);
        if (idx >= 0) mult *= row[idx];
      }
      if (secondaryId && secondaryId !== primaryId) {
        const idx = TYPE_IDS.indexOf(secondaryId);
        if (idx >= 0) mult *= row[idx];
      }
      const name = TYPE_OPTIONS[i].nameZh;
      if (mult >= 2) defWeak.push({ name, mult });
      else if (mult > 0 && mult < 1) defResist.push({ name, mult });
      else if (mult === 0) defImmune.push({ name, mult });
    }

    return {
      offSuper4: offSuper.filter((x) => x.mult === 4),
      offSuper2: offSuper.filter((x) => x.mult === 2),
      offResist,
      offImmune,
      defWeak4: defWeak.filter((x) => x.mult === 4),
      defWeak2: defWeak.filter((x) => x.mult === 2),
      defResistQuarter: defResist.filter((x) => x.mult === 0.25),
      defResistHalf: defResist.filter((x) => x.mult === 0.5),
      defImmune,
    };
  }, [primaryType, secondaryType]);

  if (!primaryType) return null;

  return (
    <div className="type-coverage-summary">
      <h4 className="ov-heading">属性克制</h4>
      <div className="tcs-grid">
        <div className="tcs-row">
          <span className="tcs-row-label">进攻端</span>
          <div className="tcs-groups">
            {coverage.offSuper4.length > 0 && (
              <div className="tcs-group tcs-bg-super">
                <span className="tcs-group-label tcs-col-super">4×</span>
                <TypeChips items={coverage.offSuper4} />
              </div>
            )}
            {coverage.offSuper2.length > 0 && (
              <div className="tcs-group tcs-bg-super">
                <span className="tcs-group-label tcs-col-super">2×</span>
                <TypeChips items={coverage.offSuper2} />
              </div>
            )}
            {coverage.offResist.length > 0 && (
              <div className="tcs-group tcs-bg-resist">
                <span className="tcs-group-label tcs-col-resist">½×</span>
                <TypeChips items={coverage.offResist} />
              </div>
            )}
            {coverage.offImmune.length > 0 && (
              <div className="tcs-group tcs-bg-immune">
                <span className="tcs-group-label tcs-col-immune">0×</span>
                <TypeChips items={coverage.offImmune} />
              </div>
            )}
          </div>
        </div>

        <div className="tcs-row">
          <span className="tcs-row-label">防守端</span>
          <div className="tcs-groups">
            {coverage.defWeak4.length > 0 && (
              <div className="tcs-group tcs-bg-super">
                <span className="tcs-group-label tcs-col-super">4×</span>
                <TypeChips items={coverage.defWeak4} />
              </div>
            )}
            {coverage.defWeak2.length > 0 && (
              <div className="tcs-group tcs-bg-super">
                <span className="tcs-group-label tcs-col-super">2×</span>
                <TypeChips items={coverage.defWeak2} />
              </div>
            )}
            {coverage.defResistHalf.length > 0 && (
              <div className="tcs-group tcs-bg-resist">
                <span className="tcs-group-label tcs-col-resist">½×</span>
                <TypeChips items={coverage.defResistHalf} />
              </div>
            )}
            {coverage.defResistQuarter.length > 0 && (
              <div className="tcs-group tcs-bg-resist">
                <span className="tcs-group-label tcs-col-resist">¼×</span>
                <TypeChips items={coverage.defResistQuarter} />
              </div>
            )}
            {coverage.defImmune.length > 0 && (
              <div className="tcs-group tcs-bg-immune">
                <span className="tcs-group-label tcs-col-immune">0×</span>
                <TypeChips items={coverage.defImmune} />
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

function TypeChips({ items }: { items: { name: string; mult: number }[] }) {
  if (items.length === 0) return <span className="tcs-none">—</span>;
  return (
    <div className="tcs-chips">
      {items.map(({ name }) => (
        <span key={name} className={`type-chip type-${name}`}>
          <img
            className="type-chip-icon"
            src={`${import.meta.env.BASE_URL}assets/type-icons/type-${name}@sm.png`}
            alt=""
          />
          {name}
        </span>
      ))}
    </div>
  );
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
  const toast = useToast();
  const stats = display.stats || {};
  const [calcValues, setCalcValues] = useState<CalcValues | null>(null);
  const [showTeamPicker, setShowTeamPicker] = useState(false);
  const [addFeedback, setAddFeedback] = useState<"box" | "team" | "">("");
  const [statMode, setStatMode] = useState<"classic" | "champions">(championsSeasonId ? "champions" : "classic");
  const [controlsNode, setControlsNode] = useState<HTMLDivElement | null>(null);
  const addBoxBtnRef = useRef<HTMLButtonElement | null>(null);

  const [showAllItems, setShowAllItems] = useState(false);
  const [showAllNatures, setShowAllNatures] = useState(false);
  const [showAllSpreads, setShowAllSpreads] = useState(false);
  const [showAllTeammates, setShowAllTeammates] = useState(false);

  const preview = useMetaDamagePreview();
  const hasSeason = Boolean(championsSeasonId);

  // 切换宝可梦、形态、赛季或赛制时重置算伤结果与展开状态
  useEffect(() => {
    preview.reset();
    setShowAllItems(false);
    setShowAllNatures(false);
    setShowAllSpreads(false);
    setShowAllTeammates(false);
  }, [detail.id, display.form?.id, championsSeasonId, battleFormat]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (applyPreset) setStatMode("champions");
  }, [applyPreset]);

  useEffect(() => {
    if (championsSeasonId) setStatMode("champions");
  }, [championsSeasonId]);

  const buildConfig = useCallback(() => {
    const img = getPokemonPreviewImage({ images: display.images }) || getPokemonPreviewImage(detail);
    const shinyUrl = display.images?.shinyOfficial?.url || display.images?.shinySprite?.url || "";
    const nature = calcValues?.nature || "认真";
    const champNature = calcValues?.champNature || nature;
    const moveIds = loadout.moves
      .map((m) => (m.id ? Number(m.id) : 0))
      .filter((id) => id > 0);
    const _movesInfo: Record<string, { moveId: number | null; type: string; category: string; power: string }> = {};
    for (const m of loadout.moves) {
      if (m.nameZh) {
        _movesInfo[m.nameZh] = {
          moveId: m.id ?? null,
          type: m.type || "",
          category: "",
          power: "",
        };
      }
    }

    // 预热全局水合缓存，存盒子后立即可见
    if (display.form?.id && detail.id) {
      primeEntityCache({
        pokemon: [{
          pokemonId: Number(detail.id),
          formId: Number(display.form.id),
          formType: display.form.formType || "",
          formName: display.form.displayNameZh || display.form.nameZh || "",
          nameZh: detail.nameZh || "",
          nameEn: detail.nameEn || "",
          formNameEn: display.form.nameEn || "",
          primaryType: display.primaryType || "",
          secondaryType: display.secondaryType || "",
          imageUrl: img?.url || "",
          shinyImageUrl: shinyUrl,
          baseStats: stats,
        }],
        items: loadout.itemId ? [{ id: Number(loadout.itemId), nameZh: loadout.itemName, imageUrl: loadout.itemImageUrl }] : [],
        abilities: loadout.abilityId ? [{ id: Number(loadout.abilityId), nameZh: loadout.abilityName }] : [],
        moves: loadout.moves
          .filter((m) => m.id)
          .map((m) => ({ id: Number(m.id), nameZh: m.nameZh, type: m.type || "" })),
      });
    }

    return {
      pokemonId: String(detail.id),
      formId: display.form?.id ? String(display.form.id) : "",
      formName: display.form?.nameZh || "",
      nameZh: display.form?.nameZh || detail.nameZh || "",
      level: calcValues?.level || 50,
      nature,
      natureId: natureNameToId(nature) || 13,
      ivs: calcValues?.ivs || {},
      evs: calcValues?.evs || {},
      statMode: calcValues?.statMode || statMode,
      sps: calcValues?.sps || {},
      champNature,
      champNatureId: natureNameToId(champNature) || 13,
      moveIds,
      moves: loadout.moves.map((m) => m.nameZh),
      _movesInfo,
      itemId: loadout.itemId,
      itemName: loadout.itemName,
      itemImageUrl: loadout.itemImageUrl,
      abilityId: loadout.abilityId,
      abilityName: loadout.abilityName,
      imageUrl: img?.url || "",
      shinyImageUrl: shinyUrl,
      isShiny: false,
      primaryType: display.primaryType || "",
      secondaryType: display.secondaryType || "",
      baseStats: stats,
    };
  }, [detail, display, stats, calcValues, statMode, loadout]);

  const handleAddToBox = useCallback(() => {
    const config = buildConfig();
    saveBoxConfig(config);
    flyPokemonToBox({ imageUrl: config.imageUrl, fromEl: addBoxBtnRef.current });
    setAddFeedback("box");
    setTimeout(() => setAddFeedback(""), 2000);
  }, [buildConfig]);

  const handleAddToTeam = useCallback((team: { members?: Array<{ pokemonId: string | number; nameZh?: string; slot?: number; [k: string]: unknown }>; [k: string]: unknown }) => {
    const config = buildConfig();
    const members = [...(team.members || [])];
    if (members.length >= 6) {
      toast.error("该队伍已有 6 只宝可梦，无法继续添加。");
      return;
    }
    const duplicate = members.find((m) => String(m.pokemonId) === String(config.pokemonId));
    if (duplicate) {
      toast.error(`该队伍中已存在「${config.nameZh || config.pokemonId}」，不能重复添加同一宝可梦。`);
      return;
    }
    const slot = members.length + 1;
    const snapshot = createTeamMemberSnapshot(config, slot);
    if (!snapshot) return;
    members.push(snapshot);
    saveTeam({ ...team, members });
    setShowTeamPicker(false);
    setAddFeedback("team");
    setTimeout(() => setAddFeedback(""), 2000);
  }, [buildConfig, toast]);

  const selfDamageConfig = useMemo(() => {
    const moves = loadout.moves.length > 0
      ? loadout.moves
      : pickDamagingUsageMoves(usageData?.moves, 4).map((m) => ({
        id: m.id,
        nameZh: m.nameZh,
        type: m.type,
      }));
    const effectiveSps = calcValues?.statMode === "classic"
      ? convertEvsToSps(calcValues.evs || {})
      : (calcValues?.sps || { hp: 0, atk: 0, def: 0, spa: 0, spd: 0, spe: 0 });
    return {
      pokemonId: detail.id,
      formId: display.form?.id ?? null,
      nameZh: display.form?.nameZh || detail.nameZh || "",
      nature: calcValues?.statMode === "classic"
        ? (calcValues?.nature || "认真")
        : (calcValues?.champNature || calcValues?.nature || "认真"),
      sps: effectiveSps,
      abilityId: loadout.abilityId,
      abilityName: loadout.abilityName,
      itemId: loadout.itemId,
      itemName: loadout.itemName,
      moves,
    };
  }, [loadout, usageData, detail, display, calcValues]);

  const currentFingerprint = preview.mode
    ? buildMetaDamageFingerprint(selfDamageConfig, preview.mode, championsSeasonId, battleFormat)
    : "";

  const runPreview = useCallback((mode: "atk" | "def") => {
    if (!championsSeasonId) return;
    // 再次点击当前激活模式时收起，避免误触重算
    if (preview.mode === mode && !preview.loading && preview.fingerprint === buildMetaDamageFingerprint(selfDamageConfig, mode, championsSeasonId, battleFormat)) {
      preview.reset();
      return;
    }
    preview.run({
      mode,
      seasonId: championsSeasonId,
      format: battleFormat,
      self: selfDamageConfig,
    });
  }, [championsSeasonId, battleFormat, preview, selfDamageConfig]);

  const openFullCalculator = useCallback(() => {
    const member = buildConfig();
    saveDamageTransfer({
      side: preview.mode === "def" ? "def" : "atk",
      generation: "0",
      battleMode: battleFormat === "single" ? "singles" : "doubles",
      member,
    });
    window.location.hash = "#/damage";
  }, [buildConfig, preview.mode, battleFormat]);

  // 世代种族值变体
  const statVariants = display.form?.statVariants || [];
  const hasStatVariants = statVariants.length > 1;

  const variantButtons = useMemo(() => {
    if (!hasStatVariants) return [];
    return statVariants.map((v, i) => {
      const gs = v.generationStart;
      const ge = v.generationEnd;
      let label: string;
      if (gs && ge) label = gs === ge ? `第 ${gs} 世代` : `第 ${gs}–${ge} 世代`;
      else if (gs) label = ge === undefined ? `第 ${gs} 世代起` : `第 ${gs}–${ge} 世代`;
      else if (ge) label = `第 ${ge} 世代及之前`;
      else label = `变体 ${i + 1}`;
      return { ...v, label, index: i };
    });
  }, [statVariants, hasStatVariants]);

  const activeVariantIndex = useMemo(() => {
    if (!hasStatVariants) return -1;
    const gen = display.generation;
    if (gen === undefined) return statVariants.length - 1;
    for (let i = 0; i < statVariants.length; i++) {
      const v = statVariants[i];
      const gs = v.generationStart;
      const ge = v.generationEnd;
      if (gs && ge && gen >= gs && gen <= ge) return i;
      if (gs && !ge && gen >= gs) return i;
      if (!gs && ge && gen <= ge) return i;
      if (!gs && !ge) return i;
    }
    return statVariants.length - 1;
  }, [statVariants, hasStatVariants, display.generation]);

  const handleVariantClick = useCallback((variant: { generationStart?: number; generationEnd?: number }) => {
    const targetGen = variant.generationStart || variant.generationEnd || 9;
    onDetailGenerationChange(String(targetGen));
  }, [onDetailGenerationChange]);

  const diffStats = useMemo(() => {
    if (!hasStatVariants || activeVariantIndex < 0) return null;
    const otherIndex = activeVariantIndex === statVariants.length - 1
      ? activeVariantIndex - 1
      : activeVariantIndex + 1;
    if (otherIndex < 0 || otherIndex >= statVariants.length) return null;
    const current = statVariants[activeVariantIndex]?.baseStats;
    const other = statVariants[otherIndex]?.baseStats;
    if (!current || !other) return null;
    const diff: Record<string, number> = {};
    let hasDiff = false;
    for (const key of STAT_KEYS) {
      const d = (current[key] || 0) - (other[key] || 0);
      diff[key] = d;
      if (d !== 0) hasDiff = true;
    }
    return hasDiff ? diff : null;
  }, [statVariants, activeVariantIndex, hasStatVariants]);

  const items = usageData?.items || [];
  const natures = usageData?.natures || [];
  const spreads = usageData?.spreads || [];
  const teammates = usageData?.teammates || [];
  const visibleItems = showAllItems ? items : items.slice(0, 5);
  const visibleNatures = showAllNatures ? natures : natures.slice(0, 4);
  const visibleSpreads = showAllSpreads ? spreads : spreads.slice(0, 3);
  const visibleTeammates = showAllTeammates ? teammates : teammates.slice(0, 6);
  const hasAnyUsagePreset = items.length > 0 || natures.length > 0 || spreads.length > 0 || teammates.length > 0;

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
      {hasSeason && usageData && hasAnyUsagePreset && (
        <div className="dex-usage-presets">
          {items.length > 0 && (
            <div className="dex-usage-block">
              <div className="dex-usage-block-head">
                <span className="dex-usage-inline-label">常用道具</span>
                {items.length > 5 && (
                  <button type="button" className="dex-usage-more" onClick={() => setShowAllItems((v) => !v)}>
                    {showAllItems ? "收起" : `展开全部 (${items.length})`}
                  </button>
                )}
              </div>
              <div className="dex-usage-chip-row">
                {visibleItems.map((item) => {
                  const isActive = loadout.itemName === item.nameZh;
                  return (
                    <div
                      key={`${item.id || item.nameZh}-${item.rank}`}
                      className={`dex-usage-pill${isActive ? " is-active" : ""}`}
                    >
                      <button
                        type="button"
                        className="dex-usage-pill-main"
                        onClick={() => onSelectItem(item)}
                        title={isActive ? "当前已装备，点击取消" : "点击装配到当前配装"}
                      >
                        {item.imageUrl && <ExternalImage className="dex-usage-item-icon" src={item.imageUrl} alt="" />}
                        <span>{item.nameZh}</span>
                        <em>{formatUsagePercent(item.usage)}</em>
                      </button>
                      <a
                        className="dex-usage-pill-ext"
                        href={item.id ? `#/items?expand=${item.id}` : "#/items"}
                        title={`查看「${item.nameZh}」详情`}
                      >
                        ↗
                      </a>
                    </div>
                  );
                })}
              </div>
            </div>
          )}

          {natures.length > 0 && (
            <div className="dex-usage-block">
              <div className="dex-usage-block-head">
                <span className="dex-usage-inline-label">常用性格</span>
                {natures.length > 4 && (
                  <button type="button" className="dex-usage-more" onClick={() => setShowAllNatures((v) => !v)}>
                    {showAllNatures ? "收起" : `展开全部 (${natures.length})`}
                  </button>
                )}
              </div>
              <div className="dex-usage-chip-row">
                {visibleNatures.map((nat) => {
                  const isActive = activeNatureName === nat.nameZh;
                  return (
                    <button
                      key={nat.natureId}
                      type="button"
                      className={`dex-usage-chip${isActive ? " is-active" : ""}`}
                      onClick={() => onApplyNature(nat.nameZh)}
                      title={`填入性格：${nat.nameZh}（${getNatureHint(nat.nameZh)}）`}
                    >
                      <span className="dex-usage-chip-name">{nat.nameZh}</span>
                      <span className="dex-usage-chip-sub">{getNatureHint(nat.nameZh)}</span>
                      <em>{formatUsagePercent(nat.usage)}</em>
                    </button>
                  );
                })}
              </div>
            </div>
          )}

          {spreads.length > 0 && (
            <div className="dex-usage-block">
              <div className="dex-usage-block-head">
                <span className="dex-usage-inline-label">常用 SP 分配</span>
                {spreads.length > 3 && (
                  <button type="button" className="dex-usage-more" onClick={() => setShowAllSpreads((v) => !v)}>
                    {showAllSpreads ? "收起" : `展开全部 (${spreads.length})`}
                  </button>
                )}
              </div>
              <div className="dex-usage-spread-list">
                {visibleSpreads.map((spread) => {
                  const isActive = statMode === "champions" && isSameSpread(calcValues?.sps, spread);
                  return (
                    <button
                      key={spread.rank}
                      type="button"
                      className={`dex-usage-spread${isActive ? " is-active" : ""}`}
                      onClick={() => onApplySpread(spread)}
                      title="点击将此 SP 分配填入计算器"
                    >
                      <span className="dex-usage-spread-stats">
                        {STAT_KEYS.map((key) => {
                          const val = Number(spread[key as keyof typeof spread] || 0);
                          return (
                            <span key={key} className={`dex-spread-cell${val > 0 ? " is-nonzero" : ""}`}>
                              <small>{STAT_LABELS_SHORT[key]}</small>
                              <b>{val}</b>
                            </span>
                          );
                        })}
                      </span>
                      <em className="dex-usage-spread-pct">{formatUsagePercent(spread.usage)}</em>
                    </button>
                  );
                })}
              </div>
            </div>
          )}

          {teammates.length > 0 && (
            <div className="dex-usage-block">
              <div className="dex-usage-block-head">
                <span className="dex-usage-inline-label">常见队友</span>
                {teammates.length > 6 && (
                  <button type="button" className="dex-usage-more" onClick={() => setShowAllTeammates((v) => !v)}>
                    {showAllTeammates ? "收起" : `展开全部 (${teammates.length})`}
                  </button>
                )}
              </div>
              <div className="dex-usage-chip-row">
                {visibleTeammates.map((tm) => (
                  <a
                    key={`${tm.pokemonId}-${tm.formId || "d"}-${tm.rank}`}
                    className="dex-teammate-chip"
                    href={tm.pokemonId ? `#/pokemon?id=${tm.pokemonId}${tm.formId ? `&formId=${tm.formId}` : ""}` : "#/pokedex"}
                    onClick={(e) => {
                      if (tm.pokemonId && onSelectPokemon) {
                        e.preventDefault();
                        onSelectPokemon(tm.pokemonId, tm.formId ?? undefined);
                      }
                    }}
                    title={`#${tm.rank} ${tm.nameZh}（点击查看详情）`}
                  >
                    <span className="dex-teammate-chip-rank">#{tm.rank}</span>
                    <ExternalImage className="dex-teammate-chip-sprite" src={tm.iconUrl} alt="" />
                    <span className="dex-teammate-chip-name">{tm.nameZh}</span>
                  </a>
                ))}
              </div>
            </div>
          )}
        </div>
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
          progress={preview.progress}
          rows={preview.rows}
          summary={preview.summary}
          counts={preview.counts}
          error={preview.error}
          stale={Boolean(preview.fingerprint && preview.fingerprint !== currentFingerprint)}
          onRecalc={() => preview.mode && preview.run({
            mode: preview.mode,
            seasonId: championsSeasonId,
            format: battleFormat,
            self: selfDamageConfig,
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
