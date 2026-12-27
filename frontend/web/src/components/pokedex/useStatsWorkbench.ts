import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { STAT_KEYS, natureNameToId } from "@pokemon-localdex/store-types/constants";
import type { PokemonUsageData } from "@pokemon-localdex/store-types";
import { getPokemonPreviewImage } from "../../utils/helpers.js";
import { createTeamMemberSnapshot, saveBoxConfig, saveTeam } from "../../utils/teamStorage.js";
import { flyPokemonToBox } from "../../utils/boxFly.ts";
import { primeEntityCache } from "../../utils/entityHydration.ts";
import { saveDamageTransfer } from "../../utils/usagePreset.ts";
import { navigate } from "../../utils/router.ts";
import { pickDamagingUsageMoves } from "../../utils/usageLearnset.ts";
import { convertEvsToSps } from "../../utils/statCalcModel";
import { useToast } from "../Toast.jsx";
import { buildMetaDamageFingerprint, useMetaDamagePreview } from "../../hooks/useMetaDamagePreview.ts";
import type { PokemonDetail, DisplayVariant } from "./types";

export interface CalcValues {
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

interface UseStatsWorkbenchOptions {
  detail: PokemonDetail;
  display: DisplayVariant;
  onDetailGenerationChange: (gen: string) => void;
  championsSeasonId: string;
  battleFormat: "double" | "single";
  usageData: PokemonUsageData | null;
  loadout: BattleLoadout;
  applyPreset: StatApplyPreset | null;
}

export function useStatsWorkbench({
  detail,
  display,
  onDetailGenerationChange,
  championsSeasonId,
  battleFormat,
  usageData,
  loadout,
  applyPreset,
}: UseStatsWorkbenchOptions) {
  const toast = useToast();
  const stats = useMemo(() => display.stats || {}, [display.stats]);
  const [calcValues, setCalcValues] = useState<CalcValues | null>(null);
  const [showTeamPicker, setShowTeamPicker] = useState(false);
  const [addFeedback, setAddFeedback] = useState<"box" | "team" | "">("");
  const [statMode, setStatMode] = useState<"classic" | "champions">(championsSeasonId ? "champions" : "classic");
  const addBoxBtnRef = useRef<HTMLButtonElement | null>(null);

  const preview = useMetaDamagePreview();
  const resetPreview = preview.reset;
  const formId = display.form?.id;
  const resetKey = `${detail.id}-${formId ?? "d"}-${championsSeasonId}-${battleFormat}`;

  useEffect(() => {
    resetPreview();
  }, [resetKey, resetPreview]);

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
    navigate("/damage");
  }, [buildConfig, preview.mode, battleFormat]);

  const statVariants = useMemo(() => display.form?.statVariants || [], [display.form?.statVariants]);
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

  return {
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
  };
}
