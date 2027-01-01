import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { buildFormGenerationSwitcher, resolvePokemonDisplayVariant } from "../../utils/helpers.js";
import { getCachedApiData, unifiedApi, type ListData } from "../../utils/api.js";
import { proxyImageUrl } from "../../utils/imageProxy.ts";
import { formatUsagePercent, pickDamagingUsageMoves } from "../../utils/usageLearnset.ts";
import { buildUsageKey } from "../../hooks/usePokemonUsage.ts";
import { usePokemonTheme } from "../../hooks/usePokemonTheme.ts";
import TypeChip from "../TypeChip.jsx";
import WikiLink from "../WikiLink.jsx";
import CustomSelect from "../CustomSelect.jsx";
import DrawerImage, { resolveDrawerImageAsset } from "./DrawerImage.jsx";
import UsageRankPanel from "./UsageRankPanel";
import SideMovesPanel, { type SideMoveEquipPayload } from "./SideMovesPanel";
import StatsTab, {
  TypeCoverageSummary,
  type BattleLoadout,
  type SpeedTuneApplyPayload,
  type StatApplyPreset,
} from "./StatsTab";
import EvolutionTab from "./EvolutionTab.jsx";
import { findFormByTopItem } from "./formUtils";
import type { PokemonUsageData, PokemonUsageItem } from "@pokemon-localdex/store-types";
import type { PokemonDetail, DisplayVariant } from "./types";

interface DrawerContentProps {
  detail: PokemonDetail;
  initialFormId?: number;
  detailGeneration: string;
  onDetailGenerationChange: (gen: string) => void;
  championsSeasonId?: string;
  battleFormat?: "double" | "single";
  usageData?: PokemonUsageData | null;
  usageLoading?: boolean;
  usageError?: string | null;
  usageSettledKey?: string;
  usageIsFallback?: boolean;
  usageFallbackFormId?: number | null;
  onFormIdChange?: (formId: number | null) => void;
  onSelectPokemon?: (pokemonId: number, formId?: number) => void;
}

const EMPTY_LOADOUT: BattleLoadout = {
  abilityId: "",
  abilityName: "",
  itemId: "",
  itemName: "",
  itemImageUrl: "",
  moves: [],
};

const ZERO_SPS = { hp: 0, atk: 0, def: 0, spa: 0, spd: 0, spe: 0 };

export default function DrawerContent({
  detail,
  initialFormId,
  detailGeneration,
  onDetailGenerationChange,
  championsSeasonId = "",
  battleFormat = "double",
  usageData = null,
  usageLoading = false,
  usageError = null,
  usageSettledKey = "",
  usageIsFallback = false,
  usageFallbackFormId = null,
  onFormIdChange,
  onSelectPokemon,
}: DrawerContentProps) {
  const [imageMode, setImageMode] = useState("official");
  // Scope form selection to `pokemonId` so switching Pokémon uses the new `initialFormId`
  // synchronously on the very first paint without a 1-frame fallback to base form.
  const [formSelection, setFormSelection] = useState<{ pokemonId: number; formId: number | null }>({
    pokemonId: detail.id,
    formId: initialFormId ?? null,
  });
  const [evolutionChain, setEvolutionChain] = useState<unknown[] | null>(null);
  const [evolutionLoading, setEvolutionLoading] = useState(false);

  const [loadout, setLoadout] = useState<BattleLoadout>(EMPTY_LOADOUT);
  const [applyPreset, setApplyPreset] = useState<StatApplyPreset | null>(null);
  const presetNonceRef = useRef(0);
  const autoFilledKeyRef = useRef<string>("");
  // Tracks (pokemonId, seasonId, format) where item-driven form selection already ran
  // or the user manually picked a form, so switching back to base form is never overridden.
  const autoItemFormKeyRef = useRef<string>("");

  const pokemonId = detail.id;
  const hasSeason = Boolean(championsSeasonId);
  const autoItemFormKey = hasSeason ? `${pokemonId}:${championsSeasonId}:${battleFormat}` : "";

  const detailForm = formSelection.pokemonId === pokemonId
    ? formSelection.formId
    : (initialFormId ?? null);

  useEffect(() => {
    setImageMode("official");
    setFormSelection({ pokemonId: detail.id, formId: initialFormId ?? null });
  }, [detail.id, initialFormId]);

  useEffect(() => {
    const evoPath = `/pokemon/${pokemonId}/evolution`;
    const cachedEvo = getCachedApiData<ListData<unknown> | null>(evoPath);
    if (cachedEvo !== undefined) {
      setEvolutionChain(cachedEvo?.list || []);
      setEvolutionLoading(false);
      return;
    }
    let cancelled = false;
    setEvolutionChain(null);
    setEvolutionLoading(true);
    unifiedApi<ListData<unknown> | null>(evoPath).then((r) => {
      if (!cancelled) {
        setEvolutionChain(r.data?.list || []);
        setEvolutionLoading(false);
      }
    }).catch(() => {
      if (!cancelled) {
        setEvolutionChain([]);
        setEvolutionLoading(false);
      }
    });
    return () => { cancelled = true; };
  }, [pokemonId]);

  const display: DisplayVariant = useMemo(
    () => resolvePokemonDisplayVariant(detail, detailGeneration, detailForm, ""),
    [detail, detailGeneration, detailForm],
  );

  const genSwitcher = useMemo(
    () => buildFormGenerationSwitcher(display.form, display.generation),
    [display.form, display.generation],
  );

  const currentFormId = display.form?.id ?? null;
  const defaultFormId = useMemo(
    () => detail.forms?.find((f) => f.isDefault)?.id ?? detail.forms?.[0]?.id ?? null,
    [detail.forms],
  );

  useEffect(() => {
    onFormIdChange?.(currentFormId);
  }, [currentFormId, onFormIdChange]);

  const handleFormChange = useCallback((formId: number) => {
    if (autoItemFormKey) autoItemFormKeyRef.current = autoItemFormKey;
    setFormSelection({ pokemonId, formId });
  }, [autoItemFormKey, pokemonId]);

  // 严格按 (pokemonId, formId, seasonId, format) 匹配使用率，防止切形态时串入上一形态的排名/特性/配装
  const expectedUsageKey = buildUsageKey(pokemonId, currentFormId, championsSeasonId, battleFormat);
  const isUsageSettledForForm = Boolean(expectedUsageKey && usageSettledKey === expectedUsageKey);
  const effectiveUsage = isUsageSettledForForm ? usageData : null;
  const effectiveUsageLoading = hasSeason && (!isUsageSettledForForm || usageLoading);
  const effectiveUsageError = isUsageSettledForForm ? usageError : null;
  const effectiveUsageIsFallback = isUsageSettledForForm ? usageIsFallback : false;
  const effectiveUsageFormId = effectiveUsageIsFallback ? (usageFallbackFormId ?? defaultFormId) : currentFormId;

  // 切换宝可梦/形态/赛季/赛制时清空当前配装；若新形态只有一个特性（如超级进化），自动默认选上该特性
  useEffect(() => {
    autoFilledKeyRef.current = "";
    const soleAbility = display.abilitiesDetailed?.length === 1 ? display.abilitiesDetailed[0] : null;
    setLoadout({
      ...EMPTY_LOADOUT,
      abilityId: soleAbility?.abilityId ? String(soleAbility.abilityId) : "",
      abilityName: soleAbility?.nameZh || "",
    });
    setApplyPreset(null);
  }, [pokemonId, currentFormId, championsSeasonId, battleFormat]); // eslint-disable-line react-hooks/exhaustive-deps

  const buildMainstreamFromUsage = useCallback((usage: PokemonUsageData) => {
    // 优先匹配当前形态拥有的合法特性（当回退到默认形态使用率时，避免给超级进化形态填入基础形态特性）
    const formAbilities = display.abilitiesDetailed || [];
    const matchedUsageAbility = (usage.abilities || []).find((ua) =>
      formAbilities.some((fa) => fa.nameZh === ua.nameZh),
    );
    const matchedFormAbility = matchedUsageAbility
      ? formAbilities.find((fa) => fa.nameZh === matchedUsageAbility.nameZh)
      : formAbilities[0];
    const resolvedAbilityId = matchedUsageAbility?.id
      ? String(matchedUsageAbility.id)
      : (matchedFormAbility?.abilityId ? String(matchedFormAbility.abilityId) : "");
    const resolvedAbilityName = matchedUsageAbility?.nameZh || matchedFormAbility?.nameZh || "";

    const topItem = usage.items?.[0];
    const topNature = usage.natures?.[0];
    const spread = usage.spreads?.[0];
    const moves = pickDamagingUsageMoves(usage.moves, 4).map((m) => ({
      id: m.id,
      nameZh: m.nameZh,
      type: m.type,
    }));
    setLoadout({
      abilityId: resolvedAbilityId,
      abilityName: resolvedAbilityName,
      itemId: topItem?.id ? String(topItem.id) : "",
      itemName: topItem?.nameZh || "",
      itemImageUrl: topItem?.imageUrl || "",
      moves,
    });
    presetNonceRef.current += 1;
    setApplyPreset({
      nature: topNature?.nameZh || "认真",
      sps: spread
        ? { hp: spread.hp, atk: spread.atk, def: spread.def, spa: spread.spa, spd: spread.spd, spe: spread.spe }
        : { ...ZERO_SPS },
      nonce: presetNonceRef.current,
    });
  }, [display.abilitiesDetailed]);

  // 当处于赛季模式且当前形态本身非绑定道具形态时（覆盖默认形态、花叶蒂永恒之花、米立龙三姿势等），
  // 若排名第一的持有物会改变形态，自动切换至精确配对的形态，并记录上下文键避免覆盖用户手动切回。
  useEffect(() => {
    if (!autoItemFormKey || !isUsageSettledForForm || !effectiveUsage) return;
    if (autoItemFormKeyRef.current === autoItemFormKey) return;
    if (!display.form || display.form.requiredItem) return;
    const matchedForm = findFormByTopItem(detail.forms, effectiveUsage.items?.[0], display.form);
    autoItemFormKeyRef.current = autoItemFormKey;
    if (matchedForm && matchedForm.id !== currentFormId) {
      setFormSelection({ pokemonId, formId: matchedForm.id });
    }
  }, [autoItemFormKey, isUsageSettledForForm, effectiveUsage, display.form, detail.forms, currentFormId, pokemonId]);

  // 仅当当前形态的 usageData 已准确落定时自动预填 TOP1 主流配置（每个形态/赛季/赛制仅自动填一次）
  useEffect(() => {
    if (!hasSeason || !isUsageSettledForForm || !effectiveUsage) return;
    if (autoFilledKeyRef.current === expectedUsageKey) return;
    autoFilledKeyRef.current = expectedUsageKey;
    buildMainstreamFromUsage(effectiveUsage);
  }, [hasSeason, isUsageSettledForForm, effectiveUsage, expectedUsageKey, buildMainstreamFromUsage]);

  const handleFillMainstream = useCallback(() => {
    if (!effectiveUsage) return;
    buildMainstreamFromUsage(effectiveUsage);
  }, [effectiveUsage, buildMainstreamFromUsage]);

  const handleClearLoadout = useCallback(() => {
    setLoadout(EMPTY_LOADOUT);
    presetNonceRef.current += 1;
    setApplyPreset({
      nature: "认真",
      sps: { ...ZERO_SPS },
      nonce: presetNonceRef.current,
    });
  }, []);

  const handleApplyNature = useCallback((natureName: string) => {
    presetNonceRef.current += 1;
    setApplyPreset({ nature: natureName, nonce: presetNonceRef.current });
  }, []);

  const handleApplySpread = useCallback((spread: { hp: number; atk: number; def: number; spa: number; spd: number; spe: number }) => {
    presetNonceRef.current += 1;
    setApplyPreset({
      sps: { hp: spread.hp, atk: spread.atk, def: spread.def, spa: spread.spa, spd: spread.spd, spe: spread.spe },
      nonce: presetNonceRef.current,
    });
  }, []);

  const handleApplySpeedTarget = useCallback((payload: SpeedTuneApplyPayload) => {
    presetNonceRef.current += 1;
    if (payload.statMode === "champions") {
      setApplyPreset({
        nature: payload.nature,
        spsPatch: { spe: payload.value },
        preserveMode: true,
        nonce: presetNonceRef.current,
      });
    } else {
      setApplyPreset({
        nature: payload.nature,
        evsPatch: { spe: payload.value },
        ivsPatch: payload.zeroIv ? { spe: 0 } : undefined,
        preserveMode: true,
        nonce: presetNonceRef.current,
      });
    }
  }, []);

  const handleSelectItem = useCallback((item: PokemonUsageItem) => {
    setLoadout((prev) => {
      if (prev.itemName === item.nameZh) {
        return { ...prev, itemId: "", itemName: "", itemImageUrl: "" };
      }
      return {
        ...prev,
        itemId: item.id ? String(item.id) : "",
        itemName: item.nameZh,
        itemImageUrl: item.imageUrl || "",
      };
    });
  }, []);

  const handleToggleAbility = useCallback((ab: { abilityId?: number | null; nameZh: string }) => {
    setLoadout((prev) => {
      if (prev.abilityName === ab.nameZh) {
        return { ...prev, abilityId: "", abilityName: "" };
      }
      return {
        ...prev,
        abilityId: ab.abilityId ? String(ab.abilityId) : "",
        abilityName: ab.nameZh,
      };
    });
  }, []);

  const handleToggleEquipMove = useCallback((move: SideMoveEquipPayload) => {
    setLoadout((prev) => {
      const exists = prev.moves.some((m) => m.nameZh === move.nameZh);
      if (exists) {
        return { ...prev, moves: prev.moves.filter((m) => m.nameZh !== move.nameZh) };
      }
      const next = [...prev.moves, move];
      return { ...prev, moves: next.length > 4 ? next.slice(next.length - 4) : next };
    });
  }, []);

  const handleRemoveMove = useCallback((moveNameZh: string) => {
    setLoadout((prev) => ({
      ...prev,
      moves: prev.moves.filter((m) => m.nameZh !== moveNameZh),
    }));
  }, []);

  const abilityUsage = useMemo(() => {
    const map = new Map<string, number>();
    for (const ability of effectiveUsage?.abilities || []) {
      if (ability.nameZh) map.set(ability.nameZh, ability.usage);
    }
    return map;
  }, [effectiveUsage]);

  const hasUsagePresets = Boolean(
    hasSeason &&
      effectiveUsage &&
      (effectiveUsage.items.length > 0 ||
        effectiveUsage.natures.length > 0 ||
        effectiveUsage.spreads.length > 0 ||
        effectiveUsage.teammates.length > 0),
  );
  const equippedMoveNames = useMemo(() => loadout.moves.map((m) => m.nameZh), [loadout.moves]);

  const displayNameZh = (!display.form?.isDefault && display.form?.nameZh)
    ? display.form.nameZh
    : detail.nameZh;
  const displayNameEn = (!display.form?.isDefault && display.form?.nameEn)
    ? display.form.nameEn
    : (detail.nameEn || "");

  const activeArtworkUrl = useMemo(() => {
    const asset = resolveDrawerImageAsset(display.images, imageMode);
    return asset?.url ? proxyImageUrl(asset.url) : "";
  }, [display.images, imageMode]);

  const { palette: themePalette, themeStyle, handleArtworkReady } = usePokemonTheme({
    primaryType: display.primaryType,
    secondaryType: display.secondaryType,
    imageUrl: activeArtworkUrl,
  });

  const metaParts = useMemo(() => {
    const parts: string[] = [];
    if (display.category) parts.push(display.category);
    if (display.heightM) parts.push(`${display.heightM}m`);
    if (display.weightKg) parts.push(`${display.weightKg}kg`);
    return parts;
  }, [display.category, display.heightM, display.weightKg]);

  const hasFormSelector = display.formOptions.length > 1;
  const useFormDropdown = display.formOptions.length >= 6;
  const formSelectOptions = useMemo(
    () => display.formOptions.map((f) => ({ value: String(f.id), label: f.nameZh })),
    [display.formOptions],
  );

  const useGenDropdown = Boolean(genSwitcher && genSwitcher.options.length >= 4);
  const genSelectOptions = useMemo(
    () => (genSwitcher ? genSwitcher.options.map((o) => ({ value: String(o.targetGen), label: o.label })) : []),
    [genSwitcher],
  );
  const activeGenTargetValue = genSwitcher
    ? String(genSwitcher.options[genSwitcher.activeIndex]?.targetGen ?? "")
    : "";

  return (
    <div
      className={`drawer-content dex-bento${hasUsagePresets ? " has-presets" : " is-compact-stats"}`}
      style={themeStyle}
      data-theme-source={themePalette.source}
    >
      {/* ── Bento Two-Column Split: Row 1 (Hero | Rank), Row 2 (Stats+Coverage | Moves) ── */}
      <div className={`dex-bento-columns${hasSeason ? " has-rank" : ""}`}>
        <section className={`dex-bento-card dex-bento-hero${hasFormSelector || genSwitcher ? " has-context-bar" : ""}`}>
          <div className="drawer-img-box">
            <DrawerImage
              images={display.images}
              mode={imageMode}
              onModeChange={setImageMode}
              onArtworkReady={handleArtworkReady}
            />
          </div>

          <div className="drawer-intro">
            <div className="drawer-title-row">
              <span className="drawer-dex">#{String(detail.dexNumber).padStart(4, "0")}</span>
              <h3 className="drawer-name">{displayNameZh}</h3>
              {(displayNameEn || detail.nameJa) && (
                <span className="drawer-subnames">
                  {displayNameEn && <span className="drawer-en">{displayNameEn}</span>}
                  {displayNameEn && detail.nameJa && <span className="drawer-subname-sep" aria-hidden="true">/</span>}
                  {detail.nameJa && <span className="drawer-ja">{detail.nameJa}</span>}
                </span>
              )}
              <WikiLink url={detail.source?.url} title={detail.source?.title || "Wiki"} className="drawer-wiki-link" />
            </div>

            <div className="drawer-types-meta-row">
              <div className="drawer-types-row">
                <TypeChip type={display.primaryType} />
                <TypeChip type={display.secondaryType} />
              </div>
              {metaParts.length > 0 && (
                <div className="drawer-meta-inline" aria-label="基本资料">
                  {metaParts.map((part, idx) => (
                    <span key={idx} className="drawer-meta-inline-item">
                      {idx > 0 && <span className="drawer-meta-dot" aria-hidden="true">·</span>}
                      <span>{part}</span>
                    </span>
                  ))}
                </div>
              )}
            </div>

            <div className="drawer-abilities">
              <span className="drawer-ability-label">特性</span>
              {(display.abilitiesDetailed || []).map((ab, i) => {
                const isSelected = loadout.abilityName === ab.nameZh;
                const pct = hasSeason && abilityUsage.has(ab.nameZh)
                  ? formatUsagePercent(abilityUsage.get(ab.nameZh))
                  : null;
                return (
                  <div
                    key={`${currentFormId ?? "d"}-${ab.nameZh}-${i}`}
                    className={`drawer-ability-pill${ab.isHidden ? " is-hidden" : ""}${isSelected ? " is-active" : ""}`}
                  >
                    <button
                      type="button"
                      className="drawer-ability-pill-btn"
                      onClick={() => handleToggleAbility(ab)}
                      title={ab.description ? `${ab.description}（点击装配特性）` : "点击装配特性"}
                    >
                      <span className="drawer-ability-chip-text">
                        {ab.nameZh}{ab.isHidden ? " ✦" : ""}
                      </span>
                      {pct && <em className="drawer-ability-pct">{pct}</em>}
                      {ab.description && (
                        <span className="ability-tooltip">{ab.description}</span>
                      )}
                    </button>
                    <a
                      className="drawer-ability-ext"
                      href={ab.abilityId ? `/abilities?expand=${ab.abilityId}` : "/abilities"}
                      title={`查看「${ab.nameZh}」详情`}
                    >
                      ↗
                    </a>
                  </div>
                );
              })}
            </div>
          </div>

          {(hasFormSelector || genSwitcher) && (
            <div className="dex-hero-context-bar">
              {hasFormSelector && (
                <div className="dex-hero-ctx-group dex-hero-ctx-forms">
                  <span className="drawer-ability-label">形态</span>
                  {useFormDropdown ? (
                    <div className="dex-hero-ctx-select-wrap">
                      <CustomSelect
                        value={String(currentFormId ?? "")}
                        options={formSelectOptions}
                        onChange={(val) => handleFormChange(Number(val))}
                        className="dex-hero-ctx-select"
                      />
                      <span className="dex-hero-ctx-count">共 {display.formOptions.length} 种</span>
                    </div>
                  ) : (
                    <div className="drawer-form-chips">
                      {display.formOptions.map((form) => (
                        <button
                          key={form.id}
                          type="button"
                          className={`drawer-form-chip ${form.id === currentFormId ? "drawer-form-chip-active" : ""}`}
                          onClick={() => handleFormChange(form.id)}
                        >
                          {form.nameZh}
                        </button>
                      ))}
                    </div>
                  )}
                </div>
              )}

              {genSwitcher && (
                <div className="dex-hero-ctx-group dex-hero-ctx-gen">
                  <span className="drawer-ability-label">世代</span>
                  {useGenDropdown ? (
                    <CustomSelect
                      value={activeGenTargetValue}
                      options={genSelectOptions}
                      onChange={(val) => onDetailGenerationChange(String(val))}
                      className="dex-hero-ctx-select"
                      align="right"
                    />
                  ) : (
                    <div className="dex-hero-gen-segmented">
                      {genSwitcher.options.map((opt, idx) => (
                        <button
                          key={opt.key}
                          type="button"
                          className={`dex-hero-gen-btn${idx === genSwitcher.activeIndex ? " is-active" : ""}`}
                          onClick={() => onDetailGenerationChange(String(opt.targetGen))}
                        >
                          {opt.label}
                        </button>
                      ))}
                    </div>
                  )}
                  <span
                    className="dex-hero-gen-dims"
                    title={`${genSwitcher.changedDimensions.join("、")}在不同世代有所调整`}
                  >
                    {genSwitcher.changedDimensions.join("·")}
                  </span>
                </div>
              )}
            </div>
          )}
        </section>

        {hasSeason && (
          <section className="dex-bento-card dex-bento-rank">
            <UsageRankPanel
              usage={effectiveUsage}
              loading={effectiveUsageLoading}
              error={effectiveUsageError}
              isFallback={effectiveUsageIsFallback}
              pokemonId={detail.id}
              pokemonName={displayNameZh}
              effectiveFormId={effectiveUsageFormId}
              themeStyle={themeStyle}
            />
          </section>
        )}

        <div className="dex-bento-left-body">
          <section className="dex-bento-card dex-bento-stats">
            <StatsTab
              detail={detail}
              display={display}
              championsSeasonId={championsSeasonId}
              battleFormat={battleFormat}
              usageData={effectiveUsage}
              loadout={loadout}
              applyPreset={applyPreset}
              onApplyNature={handleApplyNature}
              onApplySpread={handleApplySpread}
              onApplySpeedTarget={handleApplySpeedTarget}
              onSelectItem={handleSelectItem}
              onRemoveMove={handleRemoveMove}
              onFillMainstream={handleFillMainstream}
              onClearLoadout={handleClearLoadout}
              onSelectPokemon={onSelectPokemon}
            />
          </section>

          <section className="dex-bento-card dex-bento-coverage">
            <TypeCoverageSummary
              primaryType={display.primaryType || null}
              secondaryType={display.secondaryType || null}
            />
          </section>
        </div>

        <section className="dex-bento-card dex-bento-moves">
          <SideMovesPanel
            pokemonId={detail.id}
            formId={currentFormId}
            detailGeneration={detailGeneration}
            onDetailGenerationChange={onDetailGenerationChange}
            usageMoves={effectiveUsage?.moves}
            sortByUsage={hasSeason && Boolean(effectiveUsage?.moves?.length)}
            championsSeasonSelected={hasSeason}
            equippedMoveNames={equippedMoveNames}
            onToggleEquipMove={handleToggleEquipMove}
          />
        </section>
      </div>

      {/* ── Bento Bottom: Evolution (full width so multi-stage/branch chains never clip) ── */}
      <section className="dex-bento-card dex-bento-evolution">
        <div className="dex-evolution-section">
          <h4 className="ov-heading">进化链</h4>
          <EvolutionTab
            detail={detail}
            evolutionChain={evolutionChain}
            loading={evolutionLoading}
            currentFormId={currentFormId}
            onSelectForm={handleFormChange}
          />
        </div>
      </section>
    </div>
  );
}
