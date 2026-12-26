import { useState, useEffect, useCallback, useMemo, useRef } from "react";
import { unifiedApi } from "../utils/api.js";
import { isAbortError } from "../utils/latestRequest.ts";
import {
  STAT_KEYS,
  STAT_LABELS,
  NATURE_EFFECTS,
  natureNameToId,
} from "@pokemon-localdex/store-types/constants";
import { createDefaultStats, getPokemonPreviewImage } from "../utils/helpers.js";
import { proxyImageUrl } from "../utils/imageProxy.js";
import { calculateFinalStat } from "../utils/statCalcModel";
import { primeEntityCache } from "../utils/entityHydration.ts";
import { buildMemberPatchFromUsage } from "../utils/usagePreset.ts";
import { usePokemonUsage } from "../hooks/usePokemonUsage.ts";
import { useToast } from "./Toast.jsx";
import StatCalculator from "./StatCalculator.jsx";

/**
 * 宝可梦配置编辑器（步骤 2）
 *
 * 集成了宝可梦身份栏（形态切换、配置备注名、一键套用主流配置、更换宝可梦）、
 * 核心预览（闪光/属性/特性/道具可清空）、2x2 招式槽（支持单槽清空）与能力值摘要/分配面板。
 */
export default function PokemonEditor({
  config,
  onChange,
  onSave,
  onCancel,
  onChangePokemon,
  saveLabel,
  hideFooter = false,
  seasonId = "",
  format = "double",
}) {
  const toast = useToast();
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
  const itemsOffsetRef = useRef(0);
  const itemsInitRef = useRef(false);
  const itemListRef = useRef(null);
  const moveListRef = useRef(null);
  const pokemonId = config.pokemonId;

  useEffect(() => {
    setIsShiny(Boolean(config.isShiny));
  }, [config.isShiny, pokemonId]);

  useEffect(() => {
    setSelectedFormId(config.formId ? String(config.formId) : null);
  }, [config.formId, pokemonId]);

  // 道具分页加载（仅在面板打开时触发）
  const loadItemsPage = useCallback((reset) => {
    if (itemsLoading) return;
    if (!reset && !itemsHasMore) return;
    const offset = reset ? 0 : itemsOffsetRef.current;
    setItemsLoading(true);
    unifiedApi(`/items?limit=50&offset=${offset}`).then((r) => {
      const newItems = r.data?.list || [];
      if (reset) {
        setItems(newItems);
      } else {
        setItems((prev) => [...prev, ...newItems]);
      }
      setItemsHasMore(r.data?.hasMore ?? false);
      itemsOffsetRef.current = offset + newItems.length;
      setItemsLoading(false);
    }).catch(() => { setItemsLoading(false); });
  }, [itemsLoading, itemsHasMore]);

  useEffect(() => {
    if (activePanel === "item" && !itemsInitRef.current) {
      itemsInitRef.current = true;
      loadItemsPage(true);
    }
  }, [activePanel]); // eslint-disable-line react-hooks/exhaustive-deps

  // 道具搜索（防抖，走 API）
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

  // 招式搜索（防抖，走 /moves API）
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

  useEffect(() => {
    if (!pokemonId) { setPokemonDetail(null); return; }
    let cancelled = false;
    setDetailLoading(true);
    setActivePanel(null);
    unifiedApi(`/pokemon/${pokemonId}`).then((r) => {
      if (!cancelled) {
        setPokemonDetail(r.data);
        setDetailLoading(false);
        const forms = r.data?.forms || [];
        let selectedForm = null;
        if (config.formId) {
          selectedForm = forms.find((f) => String(f.id) === String(config.formId));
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
        if ((!config.formId || String(config.formId) !== String(selectedForm?.id)) && selectedForm?.id) {
          updates.formId = String(selectedForm.id);
        }
        if (selectedForm?.nameZh && !config.formName) {
          updates.formName = selectedForm.displayNameZh || selectedForm.nameZh;
        }
        if (officialUrl && !config.imageUrl) updates.imageUrl = officialUrl;
        if (shinyUrl && !config.shinyImageUrl) updates.shinyImageUrl = shinyUrl;
        if (detailBaseStats && !config.baseStats) updates.baseStats = detailBaseStats;
        if (selectedForm?.requiredItem && String(config.itemId || "") !== String(selectedForm.requiredItem.id || "")) {
          updates.itemId = selectedForm.requiredItem.id ? String(selectedForm.requiredItem.id) : "";
          updates.itemName = selectedForm.requiredItem.nameZh || "";
          updates.itemImageUrl = selectedForm.requiredItem.imageUrl || "";
        }
        if (!config.abilityId) {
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
          onChange((prev) => ({ ...prev, ...updates }));
        }
      }
    }).catch(() => {
      if (!cancelled) { setPokemonDetail(null); setDetailLoading(false); }
    });
    return () => { cancelled = true; };
  }, [pokemonId]); // eslint-disable-line react-hooks/exhaustive-deps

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

  const [movesList, setMovesList] = useState([]);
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

  // Champions 使用率读取（用于「一键套用主流配置」）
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

  const handleMove = (moveIndex, value, moveOpt) => {
    const nextMoves = [...(config.moves || ["", "", "", ""])];
    while (nextMoves.length < 4) nextMoves.push("");
    nextMoves[moveIndex] = value || "";

    const nextMoveIds = [0, 1, 2, 3].map((i) => {
      if (i === moveIndex) return moveOpt?.moveId ? Number(moveOpt.moveId) : 0;
      const existingId = Number(config.moveIds?.[i] || 0);
      if (existingId > 0) return existingId;
      const mvName = nextMoves[i];
      return mvName ? Number(config._movesInfo?.[mvName]?.moveId || 0) : 0;
    });

    const draft = { ...config, moves: nextMoves, moveIds: nextMoveIds };
    if (moveOpt && value) {
      const movesInfo = { ...(config._movesInfo || {}) };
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
    onChange(draft);
  };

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

  const statInitialValues = {
    level: config.level || 50,
    nature: config.nature || "认真",
    ivs: config.ivs || createDefaultStats("iv"),
    evs: config.evs || createDefaultStats("ev"),
    statMode: config.statMode || "classic",
    sps: config.sps || {},
    champNature: config.champNature || config.nature || "认真",
  };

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

  const openPanel = (panel) => {
    if (panel === "item" && isItemLocked) return;
    setActivePanel(panel);
    setPanelSearch("");
  };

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

  const closeIcon = (
    <svg width="11" height="11" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true">
      <path d="M4 4l8 8M12 4l-8 8" />
    </svg>
  );

  return (
    <div className="cfg-editor">
      {/* ══ 顶部一体身份栏：名称 / 形态 / 主流配置 / 备注名 / 更换 ══ */}
      <div className="cfg-identity-bar">
        <div className="cfg-identity-left">
          <span className="cfg-identity-name">{config.nameZh || pokemonDetail?.nameZh || config.pokemonId}</span>
          {formOptions.length > 1 && (
            <div className="cfg-form-slider-inline" role="tablist" aria-label="形态切换">
              {formOptions.map((opt) => (
                <button
                  key={opt.value}
                  type="button"
                  role="tab"
                  aria-selected={String(selectedFormId) === opt.value}
                  className={`cfg-form-slider-item${String(selectedFormId) === opt.value ? " cfg-form-slider-active" : ""}`}
                  onClick={() => handleFormChange(opt.value)}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          )}
        </div>

        <div className="cfg-identity-right">
          {seasonId && (
            <button
              type="button"
              className="cfg-preset-btn"
              disabled={usageLoading || !usageData}
              onClick={handleApplyUsagePreset}
              title={usageData ? "套用当前赛季 TOP1 特性、道具、4 招式、性格与能力值分配" : "当前形态在此赛季暂无主流数据"}
            >
              <svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d="M9 1.5L3.5 9H8l-1 5.5L12.5 7H8l1-5.5z" />
              </svg>
              <span>{usageLoading ? "读取主流…" : usageData ? "套用主流配置" : "暂无主流数据"}</span>
            </button>
          )}
          <input
            className="cfg-toolbar-name"
            value={config.configName || ""}
            onChange={(e) => onChange({ ...config, configName: e.target.value })}
            placeholder="配置备注名（选填）"
          />
          {onChangePokemon && (
            <button type="button" className="cfg-toolbar-pokemon-change" onClick={onChangePokemon}>
              更换
            </button>
          )}
        </div>
      </div>

      {/* ══ 主配置区：核心信息（左）+ 四招式 2x2（右） ══ */}
      <div className="cfg-build-grid">
        {/* 左卡：预览图 + 属性 + 特性 + 道具 */}
        <div className="cfg-card cfg-card-core">
          <div className="cfg-first-inner">
            <div className="cfg-first-img">
              <div className="cfg-preview-img">
                {previewImage?.url
                  ? <img src={proxyImageUrl(previewImage.url)} alt={config.nameZh || ""} />
                  : <span className="cfg-preview-empty">{pokemonId ? "…" : "?"}</span>}
                {config.itemImageUrl && (
                  <img className="cfg-item-overlay" src={proxyImageUrl(config.itemImageUrl)} alt={config.itemName || config.itemId || ""} />
                )}
                <button
                  type="button"
                  className={`cfg-shiny-badge${isShiny ? " cfg-shiny-badge-active" : ""}`}
                  onClick={() => { const next = !isShiny; setIsShiny(next); onChange({ ...config, isShiny: next }); }}
                  title={isShiny ? "切换为普通" : "切换为闪光"}
                  aria-label={isShiny ? "切换为普通" : "切换为闪光"}
                >
                  ✨
                </button>
              </div>
              <div className="cfg-types">
                {types.map((t) => (
                  <span key={t} className={`type-chip type-${t}`}>
                    <img className="type-chip-icon" src={`${import.meta.env.BASE_URL}assets/type-icons/type-${t}@sm.png`} alt="" />
                    {t}
                  </span>
                ))}
              </div>
            </div>

            <div className="cfg-first-meta">
              <div className="cfg-meta-block">
                <div className="cfg-section-label">特性</div>
                <div className="cfg-ability-tabs">
                  {abilityGroups.normal.map((ab) => (
                    <button
                      key={ab.name}
                      type="button"
                      className={`te-ability-tab${(config.abilityName || String(config.abilityId || "")) === ab.name || (ab.id && String(config.abilityId || "") === String(ab.id)) ? " te-ability-tab-active" : ""}`}
                      onClick={() => {
                        if (ab.id) primeEntityCache({ abilities: [{ id: Number(ab.id), nameZh: ab.name }] });
                        onChange((prev) => ({ ...prev, abilityId: ab.id ? String(ab.id) : "", abilityName: ab.name }));
                      }}
                    >
                      {ab.name}
                    </button>
                  ))}
                  {abilityGroups.hidden.map((ab) => (
                    <button
                      key={ab.name}
                      type="button"
                      className={`te-ability-tab te-ability-tab-hidden${(config.abilityName || String(config.abilityId || "")) === ab.name || (ab.id && String(config.abilityId || "") === String(ab.id)) ? " te-ability-tab-active" : ""}`}
                      onClick={() => {
                        if (ab.id) primeEntityCache({ abilities: [{ id: Number(ab.id), nameZh: ab.name }] });
                        onChange((prev) => ({ ...prev, abilityId: ab.id ? String(ab.id) : "", abilityName: ab.name }));
                      }}
                      title="隐藏特性"
                    >
                      {ab.name}
                      <span className="te-ha-badge">HA</span>
                    </button>
                  ))}
                  {allAbilities.length === 0 && (
                    <span className="muted" style={{ fontSize: 12 }}>{detailLoading ? "加载中…" : "暂无"}</span>
                  )}
                </div>
              </div>

              <div className="cfg-meta-block">
                <div className="cfg-section-label">
                  携带道具
                  {isItemLocked && <span className="cfg-section-lock-badge">形态绑定</span>}
                </div>
                {isItemLocked ? (
                  <div className="cfg-slot-btn cfg-slot-locked" title="该形态必须携带此道具">
                    <span className="cfg-item-selected">
                      {config.itemImageUrl && <img className="cfg-item-selected-img" src={proxyImageUrl(config.itemImageUrl)} alt="" />}
                      <span>{currentForm?.requiredItem?.nameZh || config.itemName || config.itemId}</span>
                    </span>
                  </div>
                ) : activePanel === "item" ? (
                  <div className="cfg-item-search-wrap">
                    <input
                      className="cfg-item-search-input"
                      placeholder="搜索道具名称…"
                      value={panelSearch}
                      onChange={(e) => setPanelSearch(e.target.value)}
                      autoFocus
                    />
                    {panelSearch && (
                      <button type="button" className="cfg-inline-clear-btn" onClick={() => setPanelSearch("")} aria-label="清空搜索">
                        {closeIcon}
                      </button>
                    )}
                    <button type="button" className="cfg-item-search-close" onClick={() => setActivePanel(null)}>完成</button>
                  </div>
                ) : (
                  <div className="cfg-item-slot-row">
                    <button
                      type="button"
                      className={`cfg-slot-btn${config.itemId ? " is-filled" : ""}`}
                      onClick={() => openPanel("item")}
                    >
                      {config.itemId ? (
                        <span className="cfg-item-selected">
                          {config.itemImageUrl && <img className="cfg-item-selected-img" src={proxyImageUrl(config.itemImageUrl)} alt="" />}
                          <span className="cfg-item-selected-name">{config.itemName || config.itemId}</span>
                        </span>
                      ) : (
                        <span className="cfg-slot-placeholder">选择道具…</span>
                      )}
                    </button>
                    {config.itemId && (
                      <button
                        type="button"
                        className="cfg-slot-clear-btn"
                        onClick={handleClearItem}
                        title="卸下道具"
                        aria-label="卸下道具"
                      >
                        {closeIcon}
                      </button>
                    )}
                  </div>
                )}
              </div>
            </div>
          </div>
        </div>

        {/* 右卡：四招式 2x2 网格 */}
        <div className="cfg-card cfg-card-moves">
          <div className="cfg-card-head">
            <span className="cfg-section-label">招式配置</span>
            <span className="cfg-card-count">{filledMovesCount}/4</span>
          </div>
          <div className="cfg-moves-grid">
            {[0, 1, 2, 3].map((mi) => {
              if (activePanel === `move-${mi}`) {
                return (
                  <div key={mi} className="cfg-move-search-wrap">
                    <input
                      className="cfg-move-search-input"
                      placeholder={`搜索招式 ${mi + 1}…`}
                      value={panelSearch}
                      onChange={(e) => setPanelSearch(e.target.value)}
                      autoFocus
                    />
                    {panelSearch && (
                      <button type="button" className="cfg-inline-clear-btn" onClick={() => setPanelSearch("")} aria-label="清空搜索">
                        {closeIcon}
                      </button>
                    )}
                    <button type="button" className="cfg-move-search-close" onClick={() => setActivePanel(null)}>完成</button>
                  </div>
                );
              }
              const moveName = config.moves?.[mi];
              if (moveName) {
                const savedInfo = config._movesInfo?.[moveName];
                const moveInfo = movesList.find((m) => m.value === moveName);
                const moveType = savedInfo?.type || moveInfo?.moveType || "";
                const movePower = savedInfo?.power || moveInfo?.movePower;
                return (
                  <div
                    key={mi}
                    className={`box-card-move type-bg-${moveType || "unknown"} cfg-move-slot`}
                    onClick={() => openPanel(`move-${mi}`)}
                  >
                    {moveType && (
                      <img className="box-card-move-icon" src={`${import.meta.env.BASE_URL}assets/type-icons/type-${moveType}@sm.png`} alt={moveType} />
                    )}
                    <span className="box-card-move-name" title={moveName}>{moveName}</span>
                    {Number(movePower) > 0 && <span className="box-card-move-power">{movePower}</span>}
                    <button
                      type="button"
                      className="cfg-move-clear-btn"
                      onClick={(e) => {
                        e.stopPropagation();
                        handleMove(mi, "", null);
                      }}
                      title="清空该招式"
                      aria-label={`清空招式 ${mi + 1}`}
                    >
                      {closeIcon}
                    </button>
                  </div>
                );
              }
              return (
                <button
                  key={mi}
                  type="button"
                  className="cfg-slot-btn cfg-move-empty-slot"
                  onClick={() => openPanel(`move-${mi}`)}
                >
                  + 招式 {mi + 1}
                </button>
              );
            })}
          </div>
        </div>
      </div>

      {/* ══ 能力值与性格摘要条（点击或点按钮展开 StatCalculator） ══ */}
      <div
        className={`cfg-card cfg-card-stats${activePanel === "stats" ? " is-expanded" : ""}`}
        onClick={() => openPanel(activePanel === "stats" ? null : "stats")}
      >
        <div className="cfg-stats-head">
          <div className="cfg-stats-meta">
            <span className="cfg-section-label">能力值与性格</span>
            <span className={`cfg-mode-pill${isChampionsMode ? " is-champions" : ""}`}>
              {isChampionsMode ? "🏆 Champions SP" : "经典 EV"}
            </span>
            <span className="cfg-stat-chip">Lv.{config.level || 50}</span>
            <span className="cfg-stat-chip">
              {activeNature}
              {natureEffect?.up && natureEffect?.down && (
                <em className="cfg-nature-mod">
                  {" "}+{STAT_LABELS[natureEffect.up] || natureEffect.up} -{STAT_LABELS[natureEffect.down] || natureEffect.down}
                </em>
              )}
            </span>
            <span className="cfg-stat-chip cfg-stat-chip-muted">
              {isChampionsMode ? `SP ${investedTotal}/66` : `EV ${investedTotal}/510`}
            </span>
            {statTotal != null && (
              <span className="cfg-stat-chip cfg-stat-chip-muted">实数和 {statTotal}</span>
            )}
          </div>
          <button
            type="button"
            className="cfg-stats-toggle-btn"
            onClick={(e) => {
              e.stopPropagation();
              openPanel(activePanel === "stats" ? null : "stats");
            }}
          >
            {activePanel === "stats" ? "收起分配" : "调整努力值 / 性格"}
          </button>
        </div>

        {finalStats ? (
          <div className="cfg-stats-strip">
            {STAT_KEYS.map((key) => {
              const invested = isChampionsMode
                ? Number(config.sps?.[key] || 0)
                : Number(config.evs?.[key] || 0);
              const isUp = natureEffect?.up === key;
              const isDown = natureEffect?.down === key;
              return (
                <div key={key} className="cfg-stat-cell">
                  <div className="cfg-stat-cell-top">
                    <span className={`cfg-stat-name${isUp ? " is-up" : isDown ? " is-down" : ""}`}>
                      {STAT_LABELS[key] || key}
                      {isUp ? "↑" : isDown ? "↓" : ""}
                    </span>
                    <span className="cfg-stat-val">{finalStats[key]}</span>
                  </div>
                  <div className="cfg-stat-bar">
                    <div className={`cfg-stat-fill cfg-stat-fill-${key}`} style={{ width: `${Math.min(100, (finalStats[key] || 0) / 2.55)}%` }} />
                  </div>
                  <span className={`cfg-stat-invested${invested > 0 ? " has-val" : ""}`}>
                    {invested > 0 ? `+${invested}` : "—"}
                  </span>
                </div>
              );
            })}
          </div>
        ) : (
          <span className="muted" style={{ fontSize: 12 }}>{detailLoading ? "加载能力值中…" : pokemonId ? "暂无数据" : "—"}</span>
        )}
      </div>

      {/* ══ 下方：联动面板（道具 / 招式 / 能力值分配） ══ */}
      {activePanel && (
        <div className="cfg-bottom-panel">
          {activePanel === "item" && (
            <>
              <div className="cfg-panel-header">
                <span className="cfg-panel-title">选择携带道具</span>
                {config.itemId && !isItemLocked && (
                  <button
                    type="button"
                    className="cfg-panel-clear-action"
                    onClick={() => {
                      handleClearItem();
                      setActivePanel(null);
                    }}
                  >
                    卸下当前道具
                  </button>
                )}
                <button type="button" className="cfg-panel-close" onClick={() => setActivePanel(null)} aria-label="关闭面板">
                  {closeIcon}
                </button>
              </div>
              <div className="cfg-item-panel-list" ref={itemListRef} onScroll={handleItemScroll}>
                {panelFilteredItems.map((opt) => (
                  <div
                    key={opt.value}
                    className={`cfg-item-panel-row${String(config.itemId || "") === String(opt.value) ? " cfg-item-panel-row-active" : ""}`}
                    onClick={() => {
                      if (opt.value) {
                        primeEntityCache({ items: [{ id: Number(opt.value), nameZh: opt.nameZh || opt.label, imageUrl: opt.imageUrl || "" }] });
                      }
                      const draft = { ...config, itemId: opt.value, itemName: opt.nameZh || opt.label, itemImageUrl: opt.imageUrl };
                      onChange(draft);
                      setActivePanel(null);
                      setPanelSearch("");
                    }}
                  >
                    <div className="cfg-item-panel-img">
                      {opt.imageUrl && <img src={proxyImageUrl(opt.imageUrl)} alt="" loading="lazy" />}
                    </div>
                    <div className="cfg-item-panel-info">
                      <span className="cfg-item-panel-name">{opt.label}</span>
                      {opt.sublabel && <span className="cfg-item-panel-desc">{opt.sublabel}</span>}
                    </div>
                  </div>
                ))}
                {itemsLoading && <div className="cfg-panel-empty">加载中…</div>}
                {!itemsLoading && panelFilteredItems.length === 0 && <div className="cfg-panel-empty">无匹配结果</div>}
              </div>
            </>
          )}

          {activePanel?.startsWith("move-") && (() => {
            const mi = Number(activePanel.split("-")[1]);
            const currentMove = config.moves?.[mi];
            return (
              <>
                <div className="cfg-panel-header">
                  <span className="cfg-panel-title">
                    选择招式 {mi + 1}
                    <span className="cfg-panel-sub">{panelSearch.trim() ? "全招式搜索结果" : "当前形态可学招式"}</span>
                  </span>
                  {currentMove && (
                    <button
                      type="button"
                      className="cfg-panel-clear-action"
                      onClick={() => {
                        handleMove(mi, "", null);
                        setActivePanel(null);
                      }}
                    >
                      清空该招式
                    </button>
                  )}
                  <button type="button" className="cfg-panel-close" onClick={() => setActivePanel(null)} aria-label="关闭面板">
                    {closeIcon}
                  </button>
                </div>
                <div className="cfg-move-panel-wrap" ref={moveListRef}>
                  <table className="cfg-move-panel-table">
                    <thead>
                      <tr>
                        <th className="cfg-mth-name">招式</th>
                        <th className="cfg-mth-type">属性</th>
                        <th className="cfg-mth-cat">类型</th>
                        <th className="cfg-mth-num">威力</th>
                        <th className="cfg-mth-num">命中</th>
                        <th className="cfg-mth-num">PP</th>
                        <th className="cfg-mth-desc">描述</th>
                      </tr>
                    </thead>
                    <tbody>
                      {panelFilteredMoves.map((opt) => (
                        <tr
                          key={opt.value}
                          className={`cfg-move-panel-row${config.moves?.[mi] === opt.value ? " cfg-move-panel-row-active" : ""}`}
                          onClick={() => { handleMove(mi, opt.value, opt); setActivePanel(null); setPanelSearch(""); }}
                        >
                          <td className="cfg-mtd-name">{opt.label}</td>
                          <td className="cfg-mtd-type">
                            {opt.moveType && (
                              <span className={`type-chip type-${opt.moveType}`}>
                                <img className="type-chip-icon" src={`${import.meta.env.BASE_URL}assets/type-icons/type-${opt.moveType}@sm.png`} alt="" />
                                {opt.moveType}
                              </span>
                            )}
                          </td>
                          <td className="cfg-mtd-cat">
                            {opt.moveCategory && (
                              <span className={`cfg-move-cat-chip cfg-move-cat-${opt.moveCategory}`} title={opt.moveCategory}>
                                <img src={`${import.meta.env.BASE_URL}assets/type-icons/category-${opt.moveCategory}@sm.png`} alt="" />
                              </span>
                            )}
                          </td>
                          <td className="cfg-mtd-num">{opt.movePower ?? "—"}</td>
                          <td className="cfg-mtd-num">{opt.moveAccuracy != null ? `${opt.moveAccuracy}%` : "—"}</td>
                          <td className="cfg-mtd-num">{opt.movePP ?? "—"}</td>
                          <td className="cfg-mtd-desc" title={opt.moveDescription || ""}>{opt.moveDescription || ""}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  {movesLoading && <div className="cfg-panel-empty">加载中…</div>}
                  {!movesLoading && panelFilteredMoves.length === 0 && <div className="cfg-panel-empty">{detailLoading ? "加载中…" : "无匹配结果"}</div>}
                </div>
              </>
            );
          })()}

          {activePanel === "stats" && baseStats && (
            <>
              <div className="cfg-panel-header">
                <span className="cfg-panel-title">能力值、性格与努力值/SP 分配</span>
                <button type="button" className="cfg-panel-close" onClick={() => setActivePanel(null)} aria-label="关闭面板">
                  {closeIcon}
                </button>
              </div>
              <div className="cfg-panel-stats">
                <StatCalculator baseStats={baseStats} initialValues={statInitialValues} onChange={handleStatChange} />
              </div>
            </>
          )}
        </div>
      )}

      {/* ══ 底部操作栏（内联模式使用；抽屉模式由 SideDrawer footer 吸底承载） ══ */}
      {!hideFooter && (
        <div className="cfg-actions">
          <button type="button" className="cfg-action-primary" onClick={onSave}>
            {saveLabel || "保存配置"}
          </button>
          {onCancel && (
            <button type="button" className="cfg-action-secondary" onClick={onCancel}>
              取消
            </button>
          )}
        </div>
      )}
    </div>
  );
}
