import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { STAT_KEYS, natureNameToId } from "@pokemon-localdex/store-types/constants";
import type { PokemonUsageData, QuickDamageSelfOverrides } from "@pokemon-localdex/store-types";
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
    const loadoutMoveIds = loadout.moves
      .map((m) => (m.id ? Number(m.id) : 0))
      .filter((id) => id > 0);
    const usageMoveIds = pickDamagingUsageMoves(usageData?.moves, 4)
      .map((m) => (m.id ? Number(m.id) : 0))
      .filter((id) => id > 0);
    const moveIds = loadoutMoveIds.length > 0 ? loadoutMoveIds : usageMoveIds;

    const effectiveSps = calcValues?.statMode === "classic"
      ? convertEvsToSps(calcValues.evs || {})
      : (calcValues?.sps || { hp: 0, atk: 0, def: 0, spa: 0, spd: 0, spe: 0 });
    const natureName = calcValues?.statMode === "classic"
      ? (calcValues?.nature || "认真")
      : (calcValues?.champNature || calcValues?.nature || "认真");
    const natureId = natureNameToId(natureName) || 13;

    // Detect whether workbench state differs from the backend's auto-assembled mainstream preset.
    // When unchanged, omit `self` so the quick-calc request sends only pokemonId + formId.
    const defaultNatureId = usageData?.natures?.[0]?.natureId || 13;
    const formAbilities = display.abilitiesDetailed || [];
    const matchedUsageAb = (usageData?.abilities || []).find((ua) =>
      formAbilities.some((fa) => fa.nameZh === ua.nameZh),
    );
    const defaultAbilityId = matchedUsageAb?.id
      ? String(matchedUsageAb.id)
      : (usageData?.abilities?.[0]?.id && formAbilities.length === 0
        ? String(usageData.abilities[0].id)
        : (formAbilities[0]?.abilityId ? String(formAbilities[0].abilityId) : ""));
    const defaultItemId = display.form?.requiredItem?.id
      ? String(display.form.requiredItem.id)
      : (usageData?.items?.[0]?.id ? String(usageData.items[0].id) : "");
    const topSpread = usageData?.spreads?.[0];
    const defaultSps: Record<string, number> = {
      hp: topSpread?.hp ?? 0,
      atk: topSpread?.atk ?? 0,
      def: topSpread?.def ?? 0,
      spa: topSpread?.spa ?? 0,
      spd: topSpread?.spd ?? 0,
      spe: topSpread?.spe ?? 0,
    };

    const spsDiffers = STAT_KEYS.some((k) => (effectiveSps[k] || 0) !== (defaultSps[k] || 0));
    const movesDiffer =
      loadoutMoveIds.length > 0 &&
      (loadoutMoveIds.length !== usageMoveIds.length || loadoutMoveIds.some((id, idx) => id !== usageMoveIds[idx]));
    const abilityDiffers = (loadout.abilityId || "") !== defaultAbilityId;
    const itemDiffers = (loadout.itemId || "") !== defaultItemId;
    const natureDiffers = natureId !== defaultNatureId;

    let selfOverrides: QuickDamageSelfOverrides | undefined;
    if (spsDiffers || movesDiffer || abilityDiffers || itemDiffers || natureDiffers) {
      selfOverrides = {
        natureId,
        abilityId: loadout.abilityId || "",
        itemId: loadout.itemId || "",
        sps: effectiveSps,
        ...(loadoutMoveIds.length > 0 ? { moveIds: loadoutMoveIds } : {}),
      };
    }

    return {
      fingerprintInput: {
        pokemonId: detail.id,
        formId: display.form?.id ?? null,
        natureId,
        sps: effectiveSps,
        abilityId: loadout.abilityId || "",
        itemId: loadout.itemId || "",
        moveIds,
      },
      selfOverrides,
    };
  }, [loadout, usageData, detail, display, calcValues]);

  const currentFingerprint = preview.mode
    ? buildMetaDamageFingerprint(selfDamageConfig.fingerprintInput, preview.mode, championsSeasonId, battleFormat)
    : "";

  const runPreview = useCallback((mode: "atk" | "def") => {
    if (!championsSeasonId) return;
    const fp = buildMetaDamageFingerprint(selfDamageConfig.fingerprintInput, mode, championsSeasonId, battleFormat);
    if (preview.mode === mode && !preview.loading && preview.fingerprint === fp) {
      preview.reset();
      return;
    }
    preview.run({
      mode,
      seasonId: championsSeasonId,
      format: battleFormat,
      pokemonId: detail.id,
      formId: display.form?.id ?? null,
      selfOverrides: selfDamageConfig.selfOverrides,
      fingerprint: fp,
    });
  }, [championsSeasonId, battleFormat, preview, selfDamageConfig, detail.id, display.form?.id]);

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
    const mainlineGens = statVariants
      .filter((v) => !v.gameVersionCode && v.generation < 99)
      .map((v) => v.generation)
      .sort((a, b) => a - b);

    return statVariants.map((v, i) => {
      let label: string;
      if (v.generation === 99 || v.gameVersionCode === "CHAMP") {
        label = "Champions";
      } else if (v.gameVersionCode) {
        label = v.gameVersionCode;
      } else {
        const nextGen = mainlineGens.find((g) => g > v.generation);
        if (nextGen === undefined) {
          label = v.generation > 0 ? `第 ${v.generation} 世代起` : "默认";
        } else if (v.generation <= 0) {
          label = `第 ${nextGen - 1} 世代及之前`;
        } else if (v.generation === nextGen - 1) {
          label = `第 ${v.generation} 世代`;
        } else {
          label = `第 ${v.generation}–${nextGen - 1} 世代`;
        }
      }
      return { ...v, label, index: i };
    });
  }, [statVariants, hasStatVariants]);

  const activeVariantIndex = useMemo(() => {
    if (!hasStatVariants) return -1;
    const gen = display.generation;
    const latestMainlineIdx = (() => {
      let idx = -1;
      let maxGen = -1;
      for (let i = 0; i < statVariants.length; i++) {
        const v = statVariants[i];
        if (!v.gameVersionCode && v.generation < 99 && v.generation >= maxGen) {
          maxGen = v.generation;
          idx = i;
        }
      }
      return idx >= 0 ? idx : statVariants.length - 1;
    })();
    if (gen === undefined) return latestMainlineIdx;
    if (gen === 99) {
      const champIdx = statVariants.findIndex((v) => v.generation === 99);
      return champIdx >= 0 ? champIdx : latestMainlineIdx;
    }
    let bestIdx = -1;
    let bestGen = -1;
    for (let i = 0; i < statVariants.length; i++) {
      const v = statVariants[i];
      if (!v.gameVersionCode && v.generation < 99 && v.generation <= gen && v.generation >= bestGen) {
        bestGen = v.generation;
        bestIdx = i;
      }
    }
    return bestIdx >= 0 ? bestIdx : latestMainlineIdx;
  }, [statVariants, hasStatVariants, display.generation]);

  const handleVariantClick = useCallback((variant: { generation: number }) => {
    const targetGen = variant.generation > 0 ? variant.generation : 1;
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
