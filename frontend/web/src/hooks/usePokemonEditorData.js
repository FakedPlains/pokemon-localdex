import { useState, useEffect, useCallback, useMemo, useRef } from "react";
import { unifiedApi } from "../utils/api.js";
import { isAbortError } from "../utils/latestRequest.ts";
import {
  STAT_KEYS,
  NATURE_EFFECTS,
  natureNameToId,
} from "@pokemon-localdex/store-types/constants";
import { createDefaultStats, getPokemonPreviewImage } from "../utils/helpers.js";
import { calculateFinalStat } from "../utils/statCalcModel";
import { primeEntityCache } from "../utils/entityHydration.ts";
import { buildMemberPatchFromUsage } from "../utils/usagePreset.ts";
import { usePokemonUsage } from "./usePokemonUsage.ts";

/**
 * Encapsulates data loading, search, form switching, usage preset application,
 * and derived stat calculations for PokemonEditor.
 */
export function usePokemonEditorData({ config, onChange, seasonId, format, toast }) {
  const [pokemonDetail, setPokemonDetail] = useState(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [isShiny, setIsShiny] = useState(Boolean(config.isShiny));
  const [selectedFormId, setSelectedFormId] = useState(config.formId ? String(config.formId) : null);
  const [activePanel, setActivePanel] = useState(null); // "item" | "move-0".."move-3" | "stats" | null
  const [panelSearch, setPanelSearch] = useState("");
  const [items, setItems] = useState([]);
  const [itemsHasMore, setItemsHasMore] = useState(true);
  const [itemsLoading, setItemsLoading] = useState(false);
  const [itemSearchResults, setItemSearchResults] = useState(null);
  const [moveSearchResults, setMoveSearchResults] = useState(null);
  const [movesLoading, setMovesLoading] = useState(false);
  const [movesList, setMovesList] = useState([]);

  const itemsOffsetRef = useRef(0);
  const itemsInitRef = useRef(false);
  const itemsLoadingRef = useRef(false);
  const itemsHasMoreRef = useRef(true);
  const configRef = useRef(config);
  configRef.current = config;
  const onChangeRef = useRef(onChange);
  onChangeRef.current = onChange;

  const pokemonId = config.pokemonId;

  useEffect(() => {
    setIsShiny(Boolean(config.isShiny));
  }, [config.isShiny, pokemonId]);

  useEffect(() => {
    setSelectedFormId(config.formId ? String(config.formId) : null);
  }, [config.formId, pokemonId]);

  const loadItemsPage = useCallback((reset) => {
    if (itemsLoadingRef.current) return;
    if (!reset && !itemsHasMoreRef.current) return;
    const offset = reset ? 0 : itemsOffsetRef.current;
    itemsLoadingRef.current = true;
    setItemsLoading(true);
    unifiedApi(`/items?limit=50&offset=${offset}`).then((r) => {
      const newItems = r.data?.list || [];
      if (reset) {
        setItems(newItems);
      } else {
        setItems((prev) => [...prev, ...newItems]);
      }
      const nextHasMore = r.data?.hasMore ?? false;
      itemsHasMoreRef.current = nextHasMore;
      setItemsHasMore(nextHasMore);
      itemsOffsetRef.current = offset + newItems.length;
      itemsLoadingRef.current = false;
      setItemsLoading(false);
    }).catch(() => {
      itemsLoadingRef.current = false;
      setItemsLoading(false);
    });
  }, []);

  useEffect(() => {
    if (activePanel === "item" && !itemsInitRef.current) {
      itemsInitRef.current = true;
      loadItemsPage(true);
    }
  }, [activePanel, loadItemsPage]);

  // Debounced item search
  useEffect(() => {
    if (activePanel !== "item") return;
    if (!panelSearch.trim()) {
      setItemSearchResults(null);
      setItemsLoading(false);
      return;
    }
    let cancelled = false;
    const controller = new AbortController();
    const timer = setTimeout(() => {
      setItemsLoading(true);
      unifiedApi(`/items?q=${encodeURIComponent(panelSearch.trim())}&limit=50`, {
        signal: controller.signal,
      }).then((r) => {
        if (cancelled) return;
        setItemSearchResults(r.data?.list || []);
        setItemsLoading(false);
      }).catch((err) => {
        if (cancelled || isAbortError(err)) return;
        setItemSearchResults([]);
        setItemsLoading(false);
      });
    }, 260);
    return () => {
      cancelled = true;
      controller.abort();
      clearTimeout(timer);
    };
  }, [panelSearch, activePanel]);

  // Debounced move search
  useEffect(() => {
    if (!activePanel?.startsWith("move-")) return;
    if (!panelSearch.trim()) {
      setMoveSearchResults(null);
      setMovesLoading(false);
      return;
    }
    let cancelled = false;
    const controller = new AbortController();
    const timer = setTimeout(() => {
      setMovesLoading(true);
      unifiedApi(`/moves?q=${encodeURIComponent(panelSearch.trim())}&limit=50`, {
        signal: controller.signal,
      }).then((r) => {
        if (cancelled) return;
        setMoveSearchResults(r.data?.list || []);
        setMovesLoading(false);
      }).catch((err) => {
        if (cancelled || isAbortError(err)) return;
        setMoveSearchResults([]);
        setMovesLoading(false);
      });
    }, 260);
    return () => {
      cancelled = true;
      controller.abort();
      clearTimeout(timer);
    };
  }, [panelSearch, activePanel]);

  const handleItemScroll = useCallback((e) => {
    if (panelSearch.trim()) return;
    const el = e.target;
    if (el.scrollTop + el.clientHeight >= el.scrollHeight - 100) {
      loadItemsPage(false);
    }
  }, [loadItemsPage, panelSearch]);

  // Load pokemon detail when pokemonId changes; read latest config/onChange via refs
  // so form/ability hydration only fires per species selection without re-fetching on edits.
  useEffect(() => {
    if (!pokemonId) { setPokemonDetail(null); return; }
    let cancelled = false;
    setDetailLoading(true);
    setActivePanel(null);
    unifiedApi(`/pokemon/${pokemonId}`).then((r) => {
      if (cancelled) return;
      setPokemonDetail(r.data);
      setDetailLoading(false);
      const curConfig = configRef.current;
      const forms = r.data?.forms || [];
      let selectedForm = null;
      if (curConfig.formId) {
        selectedForm = forms.find((f) => String(f.id) === String(curConfig.formId));
      }
      if (!selectedForm) {
        selectedForm = forms.find((f) => f.isDefault) || forms[0];
      }
      setSelectedFormId(selectedForm?.id ? String(selectedForm.id) : null);
      const imgs = selectedForm?.images || r.data?.images;
      const shinyObj = imgs?.shiny || imgs?.shinyOfficial || imgs?.shinySprite;
      const shinyUrl = shinyObj?.url || (typeof shinyObj === "string" ? shinyObj : "");
      const detailBaseStats = selectedForm?.baseStats || r.data?.baseStats;
      const officialUrl = (imgs?.official || imgs?.sprite)?.url || getPokemonPreviewImage(r.data)?.url || "";
      if (selectedForm?.id && r.data?.id) {
        primeEntityCache({
          pokemon: [{
            pokemonId: Number(r.data.id),
            formId: Number(selectedForm.id),
            formType: selectedForm.formType || "",
            formName: selectedForm.displayNameZh || selectedForm.nameZh || "",
            nameZh: r.data.nameZh || "",
            nameEn: r.data.nameEn || "",
            formNameEn: selectedForm.nameEn || "",
            primaryType: selectedForm.primaryType || r.data.primaryType || "",
            secondaryType: selectedForm.secondaryType || r.data.secondaryType || "",
            imageUrl: officialUrl,
            shinyImageUrl: shinyUrl,
            baseStats: detailBaseStats || null,
          }],
        });
      }
      const updates = {};
      if ((!curConfig.formId || String(curConfig.formId) !== String(selectedForm?.id)) && selectedForm?.id) {
        updates.formId = String(selectedForm.id);
      }
      if (selectedForm?.nameZh && !curConfig.formName) {
        updates.formName = selectedForm.displayNameZh || selectedForm.nameZh;
      }
      if (officialUrl && !curConfig.imageUrl) updates.imageUrl = officialUrl;
      if (shinyUrl && !curConfig.shinyImageUrl) updates.shinyImageUrl = shinyUrl;
      if (detailBaseStats && !curConfig.baseStats) updates.baseStats = detailBaseStats;
      if (selectedForm?.requiredItem && String(curConfig.itemId || "") !== String(selectedForm.requiredItem.id || "")) {
        updates.itemId = selectedForm.requiredItem.id ? String(selectedForm.requiredItem.id) : "";
        updates.itemName = selectedForm.requiredItem.nameZh || "";
        updates.itemImageUrl = selectedForm.requiredItem.imageUrl || "";
      }
      if (!curConfig.abilityId) {
        const formAbilities = selectedForm?.abilities || [];
        const normalAbilities = formAbilities.filter((ab) => !ab.isHidden);
        const firstAbility = normalAbilities[0] || formAbilities[0];
        if (firstAbility) {
          updates.abilityId = firstAbility.abilityId ? String(firstAbility.abilityId) : "";
          updates.abilityName = firstAbility.nameZh || "";
        } else {
          const topAbilities = r.data?.abilities || [];
          if (topAbilities.length > 0) {
            updates.abilityId = "";
            updates.abilityName = topAbilities[0];
          }
        }
      }
      if (Object.keys(updates).length > 0) {
        onChangeRef.current((prev) => ({ ...prev, ...updates }));
      }
    }).catch(() => {
      if (!cancelled) { setPokemonDetail(null); setDetailLoading(false); }
    });
    return () => { cancelled = true; };
  }, [pokemonId]);

  const defaultForm = useMemo(() => {
    const forms = pokemonDetail?.forms || [];
    return forms.find((f) => f.isDefault) || forms[0] || null;
  }, [pokemonDetail]);

  const currentForm = useMemo(() => {
    if (!pokemonDetail) return null;
    const forms = pokemonDetail.forms || [];
    if (forms.length === 0) return null;
    if (selectedFormId) {
      const byId = forms.find((f) => String(f.id) === String(selectedFormId));
      if (byId) return byId;
    }
    return defaultForm;
  }, [pokemonDetail, selectedFormId, defaultForm]);

  const formOptions = useMemo(() => {
    if (!pokemonDetail) return [];
    const forms = pokemonDetail.forms || [];
    return forms
      .filter((f) => f.formType !== "gmax" && !/超极巨化/.test(f.nameZh || ""))
      .map((f) => ({
        value: String(f.id),
        label: f.displayNameZh || f.nameZh || f.formType || "默认形态",
        formType: f.formType || "default",
      }));
  }, [pokemonDetail]);

  const handleFormChange = useCallback((formId) => {
    setSelectedFormId(formId);
    if (!pokemonDetail) return;
    const forms = pokemonDetail.forms || [];
    const form = forms.find((f) => String(f.id) === String(formId)) || forms[0];
    if (!form) return;
    const imgs = form.images || pokemonDetail.images;
    const officialImg = imgs?.official || imgs?.sprite;
    const shinyObj = imgs?.shiny || imgs?.shinyOfficial || imgs?.shinySprite;
    const shinyUrl = shinyObj?.url || (typeof shinyObj === "string" ? shinyObj : "");
    const formAbilities = form.abilities || [];
    const normalAbilities = formAbilities.filter((ab) => !ab.isHidden);
    const firstAbility = normalAbilities[0] || formAbilities[0];
    const defaultAbilityId = firstAbility
      ? (firstAbility.abilityId ? String(firstAbility.abilityId) : "")
      : "";
    const defaultAbilityName = firstAbility
      ? (firstAbility.nameZh || "")
      : (pokemonDetail.abilities?.[0] || "");
    const updates = {
      formId: form.id ? String(form.id) : "",
      formName: form.displayNameZh || form.nameZh || "",
      primaryType: form.primaryType || pokemonDetail.primaryType || "",
      secondaryType: form.secondaryType || pokemonDetail.secondaryType || "",
      baseStats: form.baseStats || pokemonDetail.baseStats || null,
      imageUrl: officialImg?.url || "",
      shinyImageUrl: shinyUrl,
      abilityId: defaultAbilityId,
      abilityName: defaultAbilityName,
    };
    if (form.id && pokemonDetail.id) {
      primeEntityCache({
        pokemon: [{
          pokemonId: Number(pokemonDetail.id),
          formId: Number(form.id),
          formType: form.formType || "",
          formName: form.displayNameZh || form.nameZh || "",
          nameZh: pokemonDetail.nameZh || "",
          nameEn: pokemonDetail.nameEn || "",
          formNameEn: form.nameEn || "",
          primaryType: updates.primaryType,
          secondaryType: updates.secondaryType,
          imageUrl: updates.imageUrl,
          shinyImageUrl: shinyUrl,
          baseStats: updates.baseStats,
        }],
      });
    }
    if (form.requiredItem) {
      updates.itemId = form.requiredItem.id ? String(form.requiredItem.id) : "";
      updates.itemName = form.requiredItem.nameZh || "";
      updates.itemImageUrl = form.requiredItem.imageUrl || "";
    } else {
      const prevForm = config.formId ? forms.find((f) => String(f.id) === String(config.formId)) : null;
      if (prevForm?.requiredItem) {
        updates.itemId = "";
        updates.itemName = "";
        updates.itemImageUrl = "";
      }
    }
    onChange((prev) => ({ ...prev, ...updates }));
  }, [pokemonDetail, onChange, config.formId]);

  const abilityGroups = useMemo(() => {
    if (!pokemonDetail) return { normal: [], hidden: [] };
    const abilities = currentForm?.abilities || [];
    if (abilities.length > 0) {
      return {
        normal: abilities.filter((ab) => !ab.isHidden).map((ab) => ({ id: ab.abilityId || "", name: ab.nameZh || ab.abilityId || "" })),
        hidden: abilities.filter((ab) => ab.isHidden).map((ab) => ({ id: ab.abilityId || "", name: ab.nameZh || ab.abilityId || "" })),
      };
    }
    const topAbilities = (pokemonDetail.abilities || []).map((a) => ({ id: "", name: a }));
    const hiddenAbility = pokemonDetail.hiddenAbility ? [{ id: "", name: pokemonDetail.hiddenAbility }] : [];
    return {
      normal: topAbilities,
      hidden: hiddenAbility,
    };
  }, [pokemonDetail, currentForm]);

  const allAbilities = useMemo(() => [...abilityGroups.normal, ...abilityGroups.hidden], [abilityGroups]);

  useEffect(() => {
    if (!pokemonDetail) { setMovesList([]); return; }
    let cancelled = false;
    unifiedApi(`/pokemon/${pokemonDetail.id}/learnset/meta`).then((meta) => {
      if (cancelled) return;
      const gens = meta.data?.generations || [];
      const latestGen = gens.length > 0 ? gens[gens.length - 1] : 9;
      const metaForms = meta.data?.forms || [];
      const matchedForm = (currentForm?.id && metaForms.find((f) => f.formId === Number(currentForm.id))) || metaForms.find((f) => f.isDefault) || metaForms[0];
      const formIdParam = matchedForm?.formId ? `&formId=${matchedForm.formId}` : "";
      return unifiedApi(`/pokemon/${pokemonDetail.id}/learnset?generation=${latestGen}${formIdParam}`);
    }).then((r) => {
      if (cancelled || !r) return;
      const entries = r.data?.list || [];
      const seen = new Set();
      const moves = [];
      for (const entry of entries) {
        const name = entry.moveNameZh || entry.moveId;
        if (name && !seen.has(name)) {
          seen.add(name);
          moves.push({
            value: name,
            label: name,
            moveId: entry.moveId ?? null,
            moveType: entry.moveType || "",
            moveCategory: entry.moveCategory || "",
            movePower: entry.movePower ?? null,
            moveAccuracy: entry.moveAccuracy ?? null,
            movePP: entry.movePP ?? null,
            moveDescription: entry.moveDescription || "",
          });
        }
      }
      setMovesList(moves);
    }).catch(() => { if (!cancelled) setMovesList([]); });
    return () => { cancelled = true; };
  }, [pokemonDetail, currentForm]);

  const normalizedFormat = format === "single" ? "single" : "double";
  const {
    usage: usageData,
    loading: usageLoading,
  } = usePokemonUsage(
    pokemonId ? Number(pokemonId) : null,
    currentForm?.id ? Number(currentForm.id) : (config.formId ? Number(config.formId) : null),
    seasonId ? String(seasonId) : "",
    normalizedFormat,
    defaultForm?.id ? Number(defaultForm.id) : null,
  );

  const isItemLocked = Boolean(currentForm?.requiredItem);

  const handleApplyUsagePreset = useCallback(() => {
    if (!usageData) return;
    const isChampMode = config.statMode !== "classic";
    const patch = buildMemberPatchFromUsage(usageData, {
      isChampions: isChampMode,
      lockItem: isItemLocked,
    });
    const reqItem = currentForm?.requiredItem;
    const finalItemId = isItemLocked ? (reqItem?.id ? String(reqItem.id) : (config.itemId || "")) : patch.itemId;
    const finalItemName = isItemLocked ? (reqItem?.nameZh || config.itemName || "") : patch.itemName;
    const finalItemImg = isItemLocked ? (reqItem?.imageUrl || config.itemImageUrl || "") : patch.itemImageUrl;

    primeEntityCache({
      abilities: patch.abilityId && patch.abilityName
        ? [{ id: Number(patch.abilityId), nameZh: patch.abilityName }]
        : [],
      items: finalItemId && finalItemName
        ? [{ id: Number(finalItemId), nameZh: finalItemName, imageUrl: finalItemImg }]
        : [],
      moves: (usageData.moves || []).slice(0, 4)
        .filter((m) => m.id && m.nameZh)
        .map((m) => ({
          id: Number(m.id),
          nameZh: m.nameZh,
          type: m.type || "",
          category: m.category || "",
        })),
    });

    onChange((prev) => ({
      ...prev,
      ...patch,
      itemId: finalItemId,
      itemName: finalItemName,
      itemImageUrl: finalItemImg,
    }));
    toast.success("已套用当前赛季主流配置");
  }, [usageData, config.statMode, config.itemId, config.itemName, config.itemImageUrl, isItemLocked, currentForm, onChange, toast]);

  const itemOptions = useMemo(() => {
    return items.map((item) => ({
      value: String(item.id),
      label: item.nameZh || String(item.id),
      sublabel: item.effectSummary || "",
      imageUrl: item.imageUrl || "",
      nameZh: item.nameZh || "",
    }));
  }, [items]);

  const detailImages = currentForm?.images || pokemonDetail?.images;
  const previewImage = useMemo(() => {
    if (isShiny) {
      const shiny = detailImages?.shiny || detailImages?.shinyOfficial || detailImages?.shinySprite;
      if (shiny) return shiny;
    }
    if (currentForm?.images?.official) return currentForm.images.official;
    if (pokemonDetail) return getPokemonPreviewImage(pokemonDetail);
    return null;
  }, [pokemonDetail, currentForm, detailImages, isShiny]);

  const baseStats = useMemo(() => {
    if (!pokemonDetail) return null;
    return currentForm?.baseStats || pokemonDetail.baseStats || null;
  }, [pokemonDetail, currentForm]);

  const types = useMemo(() => {
    if (!pokemonDetail) return [];
    const src = currentForm || pokemonDetail;
    const arr = [];
    if (src.primaryType) arr.push(src.primaryType);
    if (src.secondaryType) arr.push(src.secondaryType);
    if (arr.length > 0) return arr;
    return pokemonDetail.types || [];
  }, [pokemonDetail, currentForm]);

  const handleClearItem = useCallback((e) => {
    if (e) e.stopPropagation();
    if (isItemLocked) return;
    onChange((prev) => ({
      ...prev,
      itemId: "",
      itemName: "",
      itemImageUrl: "",
    }));
  }, [isItemLocked, onChange]);

  const handleSelectItem = useCallback((opt) => {
    if (opt.value) {
      primeEntityCache({ items: [{ id: Number(opt.value), nameZh: opt.nameZh || opt.label, imageUrl: opt.imageUrl || "" }] });
    }
    onChange((prev) => ({
      ...prev,
      itemId: opt.value,
      itemName: opt.nameZh || opt.label,
      itemImageUrl: opt.imageUrl,
    }));
    setActivePanel(null);
    setPanelSearch("");
  }, [onChange]);

  const handleMove = useCallback((moveIndex, value, moveOpt) => {
    onChange((prev) => {
      const nextMoves = [...(prev.moves || ["", "", "", ""])];
      while (nextMoves.length < 4) nextMoves.push("");
      nextMoves[moveIndex] = value || "";

      const nextMoveIds = [0, 1, 2, 3].map((i) => {
        if (i === moveIndex) return moveOpt?.moveId ? Number(moveOpt.moveId) : 0;
        const existingId = Number(prev.moveIds?.[i] || 0);
        if (existingId > 0) return existingId;
        const mvName = nextMoves[i];
        return mvName ? Number(prev._movesInfo?.[mvName]?.moveId || 0) : 0;
      });

      const draft = { ...prev, moves: nextMoves, moveIds: nextMoveIds };
      if (moveOpt && value) {
        const movesInfo = { ...(prev._movesInfo || {}) };
        movesInfo[value] = {
          moveId: moveOpt.moveId ?? null,
          type: moveOpt.moveType || "",
          power: moveOpt.movePower ?? "",
          category: moveOpt.moveCategory || "",
        };
        draft._movesInfo = movesInfo;
        if (moveOpt.moveId) {
          primeEntityCache({
            moves: [{
              id: Number(moveOpt.moveId),
              nameZh: value,
              type: moveOpt.moveType || "",
              category: moveOpt.moveCategory || "",
              power: moveOpt.movePower ?? null,
            }],
          });
        }
      }
      return draft;
    });
  }, [onChange]);

  const handleStatChange = useCallback(({ level, nature, ivs, evs, statMode, sps, champNature }) => {
    onChange((prev) => {
      if (prev.level === level && prev.nature === nature &&
          prev.champNature === (champNature || nature) &&
          prev.statMode === statMode &&
          JSON.stringify(prev.ivs) === JSON.stringify(ivs) &&
          JSON.stringify(prev.evs) === JSON.stringify(evs) &&
          JSON.stringify(prev.sps) === JSON.stringify(sps)) {
        return prev;
      }
      const nextChampNature = champNature || nature;
      return {
        ...prev,
        level,
        nature,
        natureId: natureNameToId(nature) || 13,
        champNature: nextChampNature,
        champNatureId: natureNameToId(nextChampNature) || 13,
        ivs,
        evs,
        statMode: statMode || "classic",
        sps: sps || {},
      };
    });
  }, [onChange]);

  const statInitialValues = useMemo(() => ({
    level: config.level || 50,
    nature: config.nature || "认真",
    ivs: config.ivs || createDefaultStats("iv"),
    evs: config.evs || createDefaultStats("ev"),
    statMode: config.statMode || "classic",
    sps: config.sps || {},
    champNature: config.champNature || config.nature || "认真",
  }), [config.level, config.nature, config.ivs, config.evs, config.statMode, config.sps, config.champNature]);

  const panelFilteredItems = useMemo(() => {
    if (itemSearchResults !== null) {
      return itemSearchResults.map((item) => ({
        value: String(item.id),
        label: item.nameZh || String(item.id),
        sublabel: item.effectSummary || "",
        imageUrl: item.imageUrl || "",
        nameZh: item.nameZh || "",
      }));
    }
    return itemOptions;
  }, [itemOptions, itemSearchResults]);

  const panelFilteredMoves = useMemo(() => {
    if (moveSearchResults !== null) {
      return moveSearchResults.map((m) => ({
        value: m.nameZh || String(m.id),
        label: m.nameZh || String(m.id),
        moveId: m.id ?? null,
        moveType: m.type || "",
        moveCategory: m.category || "",
        movePower: m.power ?? null,
        moveAccuracy: m.accuracy ?? null,
        movePP: m.pp ?? null,
        moveDescription: m.description || "",
      }));
    }
    return movesList;
  }, [movesList, moveSearchResults]);

  const openPanel = useCallback((panel) => {
    if (panel === "item" && isItemLocked) return;
    setActivePanel(panel);
    setPanelSearch("");
  }, [isItemLocked]);

  const finalStats = useMemo(() => {
    if (!baseStats) return null;
    const detail = { baseStats };
    return Object.fromEntries(
      STAT_KEYS.map((key) => [key, calculateFinalStat(config, detail, key)])
    );
  }, [baseStats, config]);

  const statTotal = useMemo(() => {
    if (!finalStats) return null;
    return STAT_KEYS.reduce((sum, key) => sum + (finalStats[key] || 0), 0);
  }, [finalStats]);

  const isChampionsMode = config.statMode === "champions";
  const activeNature = isChampionsMode ? (config.champNature || config.nature || "认真") : (config.nature || "认真");
  const natureEffect = NATURE_EFFECTS?.[activeNature] || null;
  const investedTotal = useMemo(() => {
    const src = isChampionsMode ? (config.sps || {}) : (config.evs || {});
    return STAT_KEYS.reduce((sum, k) => sum + Number(src[k] || 0), 0);
  }, [isChampionsMode, config.sps, config.evs]);

  const filledMovesCount = useMemo(
    () => (config.moves || []).filter(Boolean).length,
    [config.moves],
  );

  return {
    pokemonDetail,
    detailLoading,
    isShiny,
    setIsShiny,
    selectedFormId,
    activePanel,
    setActivePanel,
    panelSearch,
    setPanelSearch,
    itemsHasMore,
    itemsLoading,
    movesLoading,
    movesList,
    currentForm,
    formOptions,
    abilityGroups,
    allAbilities,
    usageData,
    usageLoading,
    isItemLocked,
    previewImage,
    baseStats,
    types,
    statInitialValues,
    panelFilteredItems,
    panelFilteredMoves,
    finalStats,
    statTotal,
    isChampionsMode,
    activeNature,
    natureEffect,
    investedTotal,
    filledMovesCount,
    openPanel,
    handleFormChange,
    handleApplyUsagePreset,
    handleItemScroll,
    handleClearItem,
    handleSelectItem,
    handleMove,
    handleStatChange,
  };
}
