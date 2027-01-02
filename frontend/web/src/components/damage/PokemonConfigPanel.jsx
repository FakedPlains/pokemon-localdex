import { useEffect, useMemo, useRef, useState } from "react";
import { STAT_KEYS, natureNameToId } from "@pokemon-localdex/store-types/constants";
import {
  createDefaultStats,
  createDraftMember,
  getPokemonPreviewImage,
} from "../../utils/helpers.ts";
import { calculateFinalStat, convertEvsToSps, convertSpsToEvs } from "../../utils/statCalcModel";
import { unifiedApi } from "../../utils/api.ts";
import { isAbortError } from "../../utils/latestRequest.ts";
import CustomSelect from "../CustomSelect.jsx";
import ExternalImage from "../ExternalImage.tsx";
import SearchSelect from "../SearchSelect.tsx";
import TypeChip from "../TypeChip.tsx";
import { useToast } from "../Toast.jsx";
import { resolveTeamMembers } from "../../utils/teamStorage.js";
import { useBoxStore, useTeamsStore } from "../../hooks/useBoxStore.ts";
import { useHydratedConfigs } from "../../utils/entityHydration.ts";
import SimplePokemonList from "./SimplePokemonList.jsx";
import SimpleStatEditor from "./SimpleStatEditor.jsx";
import { NATURE_SELECT_OPTIONS, TERA_TYPE_OPTIONS, isToggleableAbility } from "./damageConstants.ts";
import { buildConfigWithUsagePreset, buildMemberPatchFromUsage } from "../../utils/usagePreset.ts";

function formatSeasonShort(s) {
  if (!s) return "";
  const rawCode = String(s.seasonCode || "").trim();
  const seasonLabel = /^s/i.test(rawCode) ? rawCode : `S${rawCode}`;
  const rawReg = String(s.regulationCode || "").trim();
  const regLabel = rawReg ? (/^reg\b/i.test(rawReg) ? rawReg : `Reg ${rawReg}`) : "";
  return regLabel ? `${seasonLabel} · ${regLabel}` : seasonLabel;
}

//  子组件：宝可梦配置面板（攻击方/防守方通用 Bento 卡片）
// ══════════════════════════════════════════════════════════════

export default function PokemonConfigPanel({
  title,
  side = "atk",
  isActiveAttacker = false,
  member,
  detail,
  isChampions,
  onChange,
  onClear,
  boosts,
  onBoostChange,
  level,
  onMovesSync,
  curHP,
  onCurHPChange,
  abilityOn = false,
  setAbilityOn,
  teraType,
  setTeraType,
  generation,
  battleMode = "doubles",
  championsSeasons = [],
  seasonsLoading = false,
}) {
  const toast = useToast();
  const [pickerSearch, setPickerSearch] = useState("");
  const [pickerTab, setPickerTab] = useState("search"); // "search" | "box" | "team"
  const [manualMode, setManualMode] = useState(null); // null = follow default ("usage" if season exists)
  const [selectedSeasonId, setSelectedSeasonId] = useState(() => (
    championsSeasons?.[0]?.id ? String(championsSeasons[0].id) : ""
  ));
  const [quickAddingKey, setQuickAddingKey] = useState(null);
  const [itemQuery, setItemQuery] = useState("");
  const [itemResults, setItemResults] = useState([]);
  const [itemOpen, setItemOpen] = useState(false);
  const [usageData, setUsageData] = useState(null);
  const itemWrapRef = useRef(null);
  const img = member.imageUrl || (detail ? getPokemonPreviewImage(detail)?.url : "") || "";

  // Populate initial season once seasons arrive without overriding a user's manual selection.
  useEffect(() => {
    if (championsSeasons.length > 0) {
      setSelectedSeasonId((prev) => prev || String(championsSeasons[0].id));
    }
  }, [championsSeasons]);

  const effectiveSeasonId = selectedSeasonId || (championsSeasons?.[0]?.id ? String(championsSeasons[0].id) : "");
  const effectiveMode = manualMode ?? (effectiveSeasonId ? "usage" : "all");
  const isUsageMode = effectiveMode === "usage" && Boolean(effectiveSeasonId);

  const sourceOptions = useMemo(() => {
    const opts = [];
    for (const s of championsSeasons) {
      opts.push({ value: `season:${s.id}`, label: `使用率 · ${formatSeasonShort(s)}` });
    }
    opts.push({ value: "all", label: "全部图鉴" });
    return opts;
  }, [championsSeasons]);

  const currentSourceValue = isUsageMode ? `season:${effectiveSeasonId}` : "all";

  // Match formId when detail arrives; fall back to default form and auto-bind requiredItem.
  useEffect(() => {
    if (!detail) return;
    const forms = detail.forms || [];

    if (member.formId) {
      const matched = forms.find((f) => String(f.id) === String(member.formId));
      if (matched) return;
    }

    const defaultForm = forms.find((f) => f.isDefault) || forms[0];
    if (defaultForm?.id) {
      const updates = { formId: String(defaultForm.id) };
      if (defaultForm.requiredItem) {
        updates.itemId = defaultForm.requiredItem.id ? String(defaultForm.requiredItem.id) : "";
        updates.itemName = defaultForm.requiredItem.nameZh || "";
        updates.itemImageUrl = defaultForm.requiredItem.imageUrl || "";
      }
      onChange({ ...member, ...updates });
    }
  }, [detail]); // eslint-disable-line react-hooks/exhaustive-deps

  // Form selector options (exclude Gigantamax forms).
  const formOptions = useMemo(() => {
    if (!detail) return [];
    const forms = detail.forms || [];
    return forms
      .filter((f) => f.formType !== "gmax" && !/超极巨化/.test(f.nameZh || ""))
      .map((f) => ({
        value: String(f.id),
        label: f.nameZh || f.formType || "默认形态",
      }));
  }, [detail]);

  const handleFormChange = (formId) => {
    if (!detail) return;
    const forms = detail.forms || [];
    const form = forms.find((f) => String(f.id) === String(formId)) || forms[0];
    if (!form) return;
    const imgs = form.images || detail.images;
    const officialImg = imgs?.official || imgs?.sprite;
    const formAbilities = form.abilities || [];
    const normalAbilities = formAbilities.filter((ab) => !ab.isHidden);
    const firstAbility = normalAbilities[0] || formAbilities[0];
    const defaultAbilityId = firstAbility?.abilityId ? String(firstAbility.abilityId) : "";
    const defaultAbilityName = firstAbility
      ? (firstAbility.nameZh || "")
      : (detail.abilities?.[0] || "");
    const hasOwnTypes = Boolean(form.primaryType);
    const updates = {
      formId: form.id ? String(form.id) : "",
      formName: form.nameZh || "",
      primaryType: hasOwnTypes ? form.primaryType : (detail.primaryType || ""),
      secondaryType: hasOwnTypes ? (form.secondaryType || "") : (detail.secondaryType || ""),
      imageUrl: officialImg?.url || member.imageUrl || "",
      abilityId: defaultAbilityId,
      abilityName: defaultAbilityName,
    };
    if (form.requiredItem) {
      updates.itemId = form.requiredItem.id ? String(form.requiredItem.id) : "";
      updates.itemName = form.requiredItem.nameZh || "";
      updates.itemImageUrl = form.requiredItem.imageUrl || "";
    } else {
      const prevForm = member.formId ? forms.find((f) => String(f.id) === String(member.formId)) : null;
      if (prevForm?.requiredItem) {
        updates.itemId = "";
        updates.itemName = "";
        updates.itemImageUrl = "";
      }
    }
    if (setAbilityOn && !isToggleableAbility(defaultAbilityName)) {
      setAbilityOn(false);
    }
    onChange({ ...member, ...updates });
  };

  const currentForm = useMemo(() => {
    if (!detail) return null;
    const forms = detail.forms || [];
    if (forms.length === 0) return null;
    if (member.formId) {
      const byId = forms.find((f) => String(f.id) === String(member.formId));
      if (byId) return byId;
    }
    return forms.find((f) => f.isDefault) || forms[0];
  }, [detail, member.formId]);

  const isItemLocked = Boolean(currentForm?.requiredItem);

  // Fetch Champions season usage preset for current form & format.
  const usageFormat = battleMode === "singles" ? "single" : "double";
  useEffect(() => {
    if (!member.pokemonId || !effectiveSeasonId) {
      setUsageData(null);
      return;
    }
    let cancelled = false;
    const params = new URLSearchParams({ seasonId: effectiveSeasonId, format: usageFormat });
    const fid = currentForm?.id || member.formId;
    if (fid) params.set("formId", String(fid));
    unifiedApi(`/pokemon/${member.pokemonId}/usage?${params.toString()}`)
      .then((r) => {
        if (!cancelled) setUsageData(r?.data || null);
      })
      .catch(() => {
        if (!cancelled) setUsageData(null);
      });
    return () => { cancelled = true; };
  }, [member.pokemonId, member.formId, currentForm?.id, effectiveSeasonId, usageFormat]);

  const handleApplyUsagePreset = (spreadIndex = 0) => {
    if (!usageData) return;
    const patch = buildMemberPatchFromUsage(usageData, {
      isChampions,
      spreadIndex,
      lockItem: isItemLocked,
    });
    const nextNatureId = patch.natureId || natureNameToId(patch.nature) || 13;
    const nextChampNature = patch.champNature || patch.nature || "认真";
    const nextChampNatureId = patch.champNatureId || natureNameToId(nextChampNature) || nextNatureId;
    const nextMember = {
      ...member,
      nature: patch.nature,
      natureId: nextNatureId,
      champNature: nextChampNature,
      champNatureId: nextChampNatureId,
      abilityId: patch.abilityId || member.abilityId,
      abilityName: patch.abilityName || member.abilityName,
      statMode: patch.statMode,
      sps: patch.sps,
      evs: patch.evs,
      ivs: patch.ivs,
      moves: patch.moves,
      _movesInfo: patch._movesInfo,
    };
    if (!isItemLocked) {
      nextMember.itemId = patch.itemId;
      nextMember.itemName = patch.itemName;
      nextMember.itemImageUrl = patch.itemImageUrl;
    }
    onChange(nextMember);
    if (onMovesSync) onMovesSync(nextMember);
  };

  // Preserve previous ability list during form transitions to avoid flicker.
  const abilityListRef = useRef([]);
  const abilityList = useMemo(() => {
    if (!detail) return abilityListRef.current;
    const abilities = currentForm?.abilities || [];
    let result;
    if (abilities.length > 0) {
      result = abilities.map((ab) => ({
        id: ab.abilityId ? String(ab.abilityId) : "",
        name: ab.nameZh || ab.abilityId || "",
        isHidden: !!ab.isHidden,
      }));
    } else {
      const topAbilities = (detail.abilities || []).map((a) => ({ id: "", name: a, isHidden: false }));
      if (detail.hiddenAbility) topAbilities.push({ id: "", name: detail.hiddenAbility, isHidden: true });
      result = topAbilities;
    }
    if (result.length > 0 || abilityListRef.current.length === 0) {
      abilityListRef.current = result;
    }
    return abilityListRef.current;
  }, [detail, currentForm]);

  // Debounced item search.
  useEffect(() => {
    if (!itemQuery.trim()) { setItemResults([]); return; }
    let cancelled = false;
    const controller = new AbortController();
    const timer = setTimeout(() => {
      unifiedApi(`/items?q=${encodeURIComponent(itemQuery.trim())}&limit=20`, {
        signal: controller.signal,
      }).then((r) => {
        if (!cancelled) setItemResults(r.data?.list || []);
      }).catch((err) => {
        if (!cancelled && !isAbortError(err)) setItemResults([]);
      });
    }, 300);
    return () => {
      cancelled = true;
      controller.abort();
      clearTimeout(timer);
    };
  }, [itemQuery]);

  // Close item dropdown on outside click or Escape.
  useEffect(() => {
    if (!itemOpen) return;
    const handlePointer = (e) => {
      if (itemWrapRef.current && !itemWrapRef.current.contains(e.target)) setItemOpen(false);
    };
    const handleKey = (e) => {
      if (e.key === "Escape") setItemOpen(false);
    };
    document.addEventListener("mousedown", handlePointer);
    document.addEventListener("keydown", handleKey);
    return () => {
      document.removeEventListener("mousedown", handlePointer);
      document.removeEventListener("keydown", handleKey);
    };
  }, [itemOpen]);

  const handlePickPokemon = (p) => {
    const pImg = getPokemonPreviewImage(p);
    if (setAbilityOn) setAbilityOn(false);
    onChange({
      ...createDraftMember(),
      pokemonId: String(p.id),
      formId: p.formId ? String(p.formId) : "",
      formName: p.formName || "",
      nameZh: p.nameZh || "",
      primaryType: p.primaryType || "",
      secondaryType: p.secondaryType || "",
      imageUrl: pImg ? pImg.url || "" : "",
      statMode: isChampions ? "champions" : "classic",
      sps: isChampions ? createDefaultStats("ev") : {},
    });
    setPickerSearch("");
  };

  // One-click usage preset loader matching Box's "+ 主流" flow.
  const handleQuickAddUsage = async (pokemon, ctx) => {
    if (quickAddingKey) return;
    setQuickAddingKey(ctx.rowKey);
    try {
      const { config, usage } = await buildConfigWithUsagePreset({
        pokemon,
        seasonId: ctx.seasonId,
        format: ctx.format,
        baseDraft: { ...createDraftMember(), level: level || 50 },
        isChampions,
      });
      onChange({
        ...createDraftMember(),
        ...config,
        statMode: isChampions ? "champions" : "classic",
      });
      if (onMovesSync) onMovesSync(config);
      setPickerSearch("");
      const label = config.nameZh || pokemon.nameZh || String(pokemon.id);
      toast.success(usage ? `已按主流配置载入「${label}」至${title}` : `已载入「${label}」基础配置至${title}`);
    } catch {
      toast.error("读取主流配置失败，请重试或点击该行手动配置。");
    } finally {
      setQuickAddingKey(null);
    }
  };

  // Load full config from Box or Team with automatic Classic EV <-> Champions SP conversion.
  const handlePickFromConfig = (cfg) => {
    const draft = createDraftMember();
    const cfgMode = cfg.statMode || "classic";
    const targetMode = isChampions ? "champions" : "classic";

    let finalIvs = cfg.ivs && Object.keys(cfg.ivs).length > 0 ? cfg.ivs : draft.ivs;
    let finalEvs = cfg.evs && Object.keys(cfg.evs).length > 0 ? cfg.evs : draft.evs;
    let finalSps = cfg.sps && Object.keys(cfg.sps).length > 0 ? cfg.sps : {};
    let finalNature = targetMode === "champions"
      ? (cfg.champNature || cfg.nature || "认真")
      : (cfg.nature || cfg.champNature || "认真");

    if (cfgMode === "classic" && targetMode === "champions") {
      finalSps = convertEvsToSps(finalEvs);
      finalNature = cfg.nature || cfg.champNature || "认真";
    } else if (cfgMode === "champions" && targetMode === "classic") {
      finalEvs = convertSpsToEvs(finalSps);
      finalIvs = Object.fromEntries(STAT_KEYS.map((k) => [k, 31]));
      finalNature = cfg.champNature || cfg.nature || "认真";
    }
    const finalNatureId = natureNameToId(finalNature) || 13;

    onChange({
      ...draft,
      pokemonId: cfg.pokemonId || "",
      nameZh: cfg.nameZh || "",
      primaryType: cfg.primaryType || "",
      secondaryType: cfg.secondaryType || "",
      imageUrl: cfg.imageUrl || "",
      level: cfg.level || 50,
      nature: finalNature,
      natureId: finalNatureId,
      champNature: finalNature,
      champNatureId: finalNatureId,
      abilityId: cfg.abilityId || "",
      abilityName: cfg.abilityName || "",
      itemId: cfg.itemId || "",
      itemName: cfg.itemName || "",
      itemImageUrl: cfg.itemImageUrl || "",
      formId: cfg.formId || "",
      formName: cfg.formName || "",
      ivs: finalIvs,
      evs: finalEvs,
      sps: finalSps,
      statMode: targetMode,
    });
    if (onMovesSync) onMovesSync(cfg);
    setPickerSearch("");
  };

  // Hydrate Box and Team entries via shared batch resolver (zero N+1).
  const { box: boxConfigs } = useBoxStore();
  const { teams } = useTeamsStore();
  const teamMembersFlat = useMemo(() => {
    const arr = [];
    for (const t of teams) {
      for (const m of resolveTeamMembers(t)) {
        arr.push({ ...m, __teamId: t.teamId });
      }
    }
    return arr;
  }, [teams]);
  const { items: hydratedTeamMembers } = useHydratedConfigs(teamMembersFlat);
  const membersByTeamId = useMemo(() => {
    const map = new Map();
    for (const m of hydratedTeamMembers) {
      const list = map.get(m.__teamId) || [];
      list.push(m);
      map.set(m.__teamId, list);
    }
    return map;
  }, [hydratedTeamMembers]);

  return (
    <div className="dc-card dc-pokemon-panel">
      <div className="dc-panel-title-row">
        <div className="dc-card-title-group">
          <span className={`dc-side-dot${side === "atk" ? " dc-side-dot-atk" : " dc-side-dot-def"}`} />
          <strong>{title}</strong>
          {isActiveAttacker && <span className="dc-active-role-badge">出招中</span>}
        </div>
        {member.pokemonId && (
          <button
            type="button"
            className="dc-ghost-link"
            onClick={() => { onClear(); setPickerSearch(""); }}
          >
            更换
          </button>
        )}
      </div>

      {!member.pokemonId ? (
        <div className="dc-picker-wrap">
          <div className="dc-picker-tabs" role="tablist" aria-label={`${title}选择来源`}>
            <button type="button" role="tab" aria-selected={pickerTab === "search"} className={"dc-picker-tab" + (pickerTab === "search" ? " dc-picker-tab-active" : "")} onClick={() => setPickerTab("search")}>搜索</button>
            <button type="button" role="tab" aria-selected={pickerTab === "box"} className={"dc-picker-tab" + (pickerTab === "box" ? " dc-picker-tab-active" : "")} onClick={() => setPickerTab("box")}>
              盒子{boxConfigs.length > 0 && <span className="dc-picker-tab-count">{boxConfigs.length}</span>}
            </button>
            <button type="button" role="tab" aria-selected={pickerTab === "team"} className={"dc-picker-tab" + (pickerTab === "team" ? " dc-picker-tab-active" : "")} onClick={() => setPickerTab("team")}>
              队伍{teams.length > 0 && <span className="dc-picker-tab-count">{teams.length}</span>}
            </button>
          </div>

          {/* Keep search pane mounted so switching to box/team and back does not discard list or re-fetch. */}
          <div
            className={`dc-picker-pane${pickerTab === "search" ? " shared-tab-pane" : ""}`}
            hidden={pickerTab !== "search"}
          >
            <div className="dc-picker-search-row">
              <div className="dc-search-box dc-picker-search-input-box">
                <svg className="dc-search-svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                  <circle cx="8.5" cy="8.5" r="5.5" /><path d="M13 13l4 4" />
                </svg>
                <input
                  className="dc-search-field"
                  placeholder={`搜索${title}名称 / 编号…`}
                  value={pickerSearch}
                  onChange={(e) => setPickerSearch(e.target.value)}
                />
                {pickerSearch && (
                  <button type="button" className="dc-search-clear" aria-label="清空搜索" onClick={() => setPickerSearch("")}>
                    <svg width="9" height="9" viewBox="0 0 10 10" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
                      <path d="M2 2l6 6M8 2L2 8" />
                    </svg>
                  </button>
                )}
              </div>
              <CustomSelect
                className="dc-picker-source-select"
                value={currentSourceValue}
                options={sourceOptions}
                align="right"
                onChange={(val) => {
                  if (val === "all") {
                    setManualMode("all");
                  } else if (val.startsWith("season:")) {
                    setSelectedSeasonId(val.slice("season:".length));
                    setManualMode("usage");
                  }
                }}
              />
            </div>
            <SimplePokemonList
              search={pickerSearch}
              onSelect={handlePickPokemon}
              onQuickAddUsage={handleQuickAddUsage}
              quickAddingKey={quickAddingKey}
              seasonId={effectiveSeasonId}
              isUsageMode={isUsageMode}
              battleFormat={usageFormat}
              seasonsLoading={seasonsLoading}
              awaitingSeasons={!effectiveSeasonId && manualMode === null}
            />
          </div>

          {pickerTab === "box" && (
            <div key="box" className="dc-simple-list shared-tab-pane">
              {boxConfigs.length === 0 && (
                <div className="dc-simple-list-hint">盒子中暂无配置，可点击右下角「宝可梦盒子」快速添加</div>
              )}
              {boxConfigs.map((cfg) => (
                <button key={cfg.configId} type="button" className="dc-simple-list-item" onClick={() => handlePickFromConfig(cfg)}>
                  <ExternalImage
                    className="dc-simple-list-img"
                    fallbackClassName="dc-simple-list-img dc-simple-list-img-fallback"
                    src={cfg.imageUrl}
                    alt={cfg.nameZh || ""}
                    fallbackText="?"
                  />
                  <span className="dc-simple-list-info">
                    <span className="dc-simple-list-name">{cfg.nameZh || cfg.pokemonId}</span>
                    {(cfg.configName || cfg.itemName || cfg.nature) && (
                      <span className="dc-simple-list-sub">
                        {[cfg.configName, cfg.itemName, cfg.nature].filter(Boolean).join(" · ")}
                      </span>
                    )}
                  </span>
                  <span className="dc-simple-list-types">
                    {cfg.primaryType && <TypeChip type={cfg.primaryType} size="xs" />}
                    {cfg.secondaryType && <TypeChip type={cfg.secondaryType} size="xs" />}
                  </span>
                </button>
              ))}
            </div>
          )}

          {pickerTab === "team" && (
            <div key="team" className="dc-simple-list shared-tab-pane">
              {teams.length === 0 && (
                <div className="dc-simple-list-hint">暂无队伍，请先前往「队伍」页面创建</div>
              )}
              {teams.map((team) => {
                const members = membersByTeamId.get(team.teamId) || [];
                return (
                  <div key={team.teamId} className="dc-team-group">
                    <div className="dc-team-group-title">{team.name || "未命名队伍"}</div>
                    {members.filter((m) => m.pokemonId).map((m, i) => (
                      <button key={m.memberId || m.configId || i} type="button" className="dc-simple-list-item" onClick={() => handlePickFromConfig(m)}>
                        <ExternalImage
                          className="dc-simple-list-img"
                          fallbackClassName="dc-simple-list-img dc-simple-list-img-fallback"
                          src={m.imageUrl}
                          alt={m.nameZh || ""}
                          fallbackText="?"
                        />
                        <span className="dc-simple-list-info">
                          <span className="dc-simple-list-name">{m.nameZh || m.pokemonId}</span>
                          {(m.itemName || m.nature) && (
                            <span className="dc-simple-list-sub">
                              {[m.itemName, m.nature].filter(Boolean).join(" · ")}
                            </span>
                          )}
                        </span>
                        <span className="dc-simple-list-types">
                          {m.primaryType && <TypeChip type={m.primaryType} size="xs" />}
                          {m.secondaryType && <TypeChip type={m.secondaryType} size="xs" />}
                        </span>
                      </button>
                    ))}
                  </div>
                );
              })}
            </div>
          )}
        </div>
      ) : (
        <div className="dc-pokemon-config">
          {/* 宝可梦头部信息 */}
          <div className="dc-pokemon-header">
            <div className="dc-pokemon-avatar-wrap">
              <ExternalImage
                className="dc-pokemon-avatar"
                fallbackClassName="dc-pokemon-avatar dc-pokemon-avatar-fallback"
                src={img}
                alt={member.nameZh || ""}
                fallbackText="?"
              />
              {member.itemImageUrl && (
                <ExternalImage
                  className="dc-item-overlay"
                  fallbackClassName="dc-item-overlay-hidden"
                  src={member.itemImageUrl}
                  alt={member.itemName || ""}
                  fallbackText=""
                />
              )}
            </div>
            <div className="dc-pokemon-info">
              <div className="dc-pokemon-name-row">
                <span className="dc-pokemon-name">{member.nameZh || member.pokemonId}</span>
                <span className="dc-pokemon-types dc-pokemon-types-sm">
                  {(member.primaryType || detail?.primaryType) && <TypeChip type={member.primaryType || detail?.primaryType} size="xs" />}
                  {(member.secondaryType || detail?.secondaryType) && <TypeChip type={member.secondaryType || detail?.secondaryType} size="xs" />}
                </span>
                {Number(generation) >= 9 && (
                  <div className="dc-tera-inline">
                    <SearchSelect
                      value={String(teraType || 0)}
                      options={TERA_TYPE_OPTIONS}
                      onChange={(val) => setTeraType(Number(val) || 0)}
                      placeholder="太晶"
                    />
                  </div>
                )}
              </div>
              <div className="dc-ability-inline">
                {abilityList.length > 0 ? abilityList.map((ab) => {
                  const isActive = (ab.id && member.abilityId === ab.id) || member.abilityName === ab.name || member.abilityId === ab.name;
                  return (
                    <button
                      key={ab.name}
                      type="button"
                      className={"dc-ability-btn" + (isActive ? " dc-ability-btn-active" : "") + (ab.isHidden ? " dc-ability-btn-hidden" : "")}
                      aria-pressed={isActive}
                      onClick={() => {
                        if (setAbilityOn && !isToggleableAbility(ab.name)) setAbilityOn(false);
                        onChange({ ...member, abilityId: ab.id || "", abilityName: ab.name });
                      }}
                    >
                      {ab.name}{ab.isHidden ? " (隐)" : ""}
                    </button>
                  );
                }) : (
                  <input
                    className="dc-ability-input"
                    type="text"
                    value={member.abilityId || ""}
                    placeholder="输入特性"
                    onChange={(e) => onChange({ ...member, abilityId: e.target.value })}
                  />
                )}
                {setAbilityOn && isToggleableAbility(member.abilityName) && (
                  <button
                    type="button"
                    className={"dc-chip" + (abilityOn ? " dc-chip-on" : "")}
                    aria-pressed={abilityOn}
                    title="切换条件特性是否触发（如威吓、分析、电力转换、监视、慢启动等）"
                    onClick={() => setAbilityOn(!abilityOn)}
                  >
                    特性触发
                  </button>
                )}
              </div>
            </div>
          </div>

          {/* 形态切换 */}
          {formOptions.length > 1 && (
            <div className="dc-form-switcher">
              {formOptions.map((opt) => (
                <button
                  key={opt.value}
                  type="button"
                  className={"dc-form-btn" + (String(currentForm?.id || member.formId || "") === opt.value ? " dc-form-btn-active" : "")}
                  onClick={() => handleFormChange(opt.value)}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          )}

          {/* 热门使用率配置快捷载入 */}
          {usageData && (
            <div className="dc-usage-bar">
              <span className="dc-usage-badge" title={`${usageData.seasonCode} ${usageFormat === "double" ? "双打" : "单打"}使用率排名`}>
                热门 #{usageData.rank}
              </span>
              <div className="dc-usage-btns">
                {(usageData.spreads?.length > 0 ? usageData.spreads.slice(0, 3) : [null]).map((sp, idx) => (
                  <button
                    key={idx}
                    type="button"
                    className="dc-usage-preset-btn"
                    onClick={() => handleApplyUsagePreset(idx)}
                    title={
                      sp
                        ? `套用热门配置 #${idx + 1} (${sp.usage.toFixed(1)}%): ${usageData.items?.[0]?.nameZh || "无道具"} / ${usageData.natures?.[0]?.nameZh || "认真"} / SP ${sp.hp}-${sp.atk}-${sp.def}-${sp.spa}-${sp.spd}-${sp.spe}`
                        : "套用当前赛季 TOP 1 主流配置（道具/特性/性格/招式）"
                    }
                  >
                    {idx === 0 ? "载入主流" : `配置#${idx + 1}`}
                  </button>
                ))}
              </div>
            </div>
          )}

          {/* 性格 + 道具（一行） */}
          <div className="dc-config-row dc-nature-item-row">
            <div className="dc-config-field dc-nature-field">
              <span className="dc-field-label">性格</span>
              <SearchSelect
                value={isChampions ? (member.champNature || member.nature || "认真") : (member.nature || "认真")}
                options={NATURE_SELECT_OPTIONS}
                onChange={(val) => {
                  const nid = natureNameToId(val) || 13;
                  onChange({
                    ...member,
                    nature: val,
                    natureId: nid,
                    champNature: val,
                    champNatureId: nid,
                  });
                }}
                placeholder="选择性格"
              />
            </div>
            <div className="dc-config-field">
              <span className="dc-field-label">道具</span>
              {isItemLocked ? (
                <div className="dc-item-locked">
                  {member.itemImageUrl && (
                    <ExternalImage
                      className="dc-item-locked-img"
                      fallbackClassName="dc-item-overlay-hidden"
                      src={member.itemImageUrl}
                      alt=""
                      fallbackText=""
                    />
                  )}
                  <span className="dc-item-selected-name">{member.itemName || member.itemId || "—"}</span>
                </div>
              ) : (
                <div className="dc-item-search-wrap" ref={itemWrapRef}>
                  {member.itemId && !itemOpen ? (
                    <div className="dc-item-selected" onClick={() => setItemOpen(true)}>
                      {member.itemImageUrl && (
                        <ExternalImage
                          className="dc-item-selected-img"
                          fallbackClassName="dc-item-overlay-hidden"
                          src={member.itemImageUrl}
                          alt=""
                          fallbackText=""
                        />
                      )}
                      <span className="dc-item-selected-name">{member.itemName || member.itemId}</span>
                      <button
                        type="button"
                        className="dc-item-clear"
                        aria-label="清除道具"
                        onClick={(e) => {
                          e.stopPropagation();
                          onChange({ ...member, itemId: "", itemName: "", itemImageUrl: "" });
                          setItemQuery("");
                        }}
                      >
                        <svg width="9" height="9" viewBox="0 0 10 10" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
                          <path d="M2 2l6 6M8 2L2 8" />
                        </svg>
                      </button>
                    </div>
                  ) : (
                    <input
                      className="dc-item-search-input"
                      type="text"
                      placeholder="搜索道具…"
                      value={itemQuery}
                      onChange={(e) => { setItemQuery(e.target.value); setItemOpen(true); }}
                      onFocus={() => setItemOpen(true)}
                    />
                  )}
                  {itemOpen && itemQuery.trim() && itemResults.length > 0 && (
                    <div className="dc-item-dropdown">
                      {itemResults.map((item) => (
                        <button
                          key={item.id}
                          type="button"
                          className="dc-item-option"
                          onClick={() => {
                            onChange({ ...member, itemId: String(item.id), itemName: item.nameZh || "", itemImageUrl: item.imageUrl || "" });
                            setItemQuery("");
                            setItemOpen(false);
                          }}
                        >
                          {item.imageUrl && (
                            <ExternalImage
                              className="dc-item-option-img"
                              fallbackClassName="dc-item-overlay-hidden"
                              src={item.imageUrl}
                              alt=""
                              fallbackText=""
                            />
                          )}
                          <span>{item.nameZh || ""}</span>
                        </button>
                      ))}
                    </div>
                  )}
                  {itemOpen && itemQuery.trim() && itemResults.length === 0 && (
                    <div className="dc-item-dropdown"><div className="dc-item-dropdown-hint">无匹配道具</div></div>
                  )}
                </div>
              )}
            </div>
          </div>

          {/* 能力值 */}
          <SimpleStatEditor
            member={member}
            detail={(() => {
              if (!detail) return null;
              if (currentForm && currentForm.baseStats) return { ...detail, baseStats: currentForm.baseStats };
              return detail;
            })()}
            isChampions={isChampions}
            onChange={onChange}
            boosts={boosts}
            onBoostChange={onBoostChange}
            level={level}
          />

          {/* 当前 HP */}
          {detail && (() => {
            const memberWithLevel = { ...member, level: level || member.level || 50 };
            const maxHP = calculateFinalStat(memberWithLevel, detail, "hp") || 1;
            const hpVal = curHP > 0 ? curHP : maxHP;
            const pct = Math.round((hpVal / maxHP) * 100);
            const isDamaged = curHP > 0 && curHP < maxHP;
            return (
              <div className="dc-curhp-section">
                <span className="dc-curhp-label">当前 HP</span>
                <input
                  className="dc-curhp-num"
                  type="number"
                  min={0}
                  max={maxHP}
                  value={hpVal}
                  aria-label="当前 HP 数值"
                  onChange={(e) => {
                    const v = Math.max(0, Math.min(maxHP, Number(e.target.value) || 0));
                    onCurHPChange(v >= maxHP ? 0 : v);
                  }}
                />
                <span className="dc-curhp-sep">/</span>
                <span className="dc-curhp-max">{maxHP}</span>
                <span className="dc-curhp-paren">(</span>
                <input
                  className="dc-curhp-pct"
                  type="number"
                  min={0}
                  max={100}
                  value={pct}
                  aria-label="当前 HP 百分比"
                  onChange={(e) => {
                    const p = Math.max(0, Math.min(100, Number(e.target.value) || 0));
                    const v = Math.round((p / 100) * maxHP);
                    onCurHPChange(v >= maxHP ? 0 : v);
                  }}
                />
                <span className="dc-curhp-paren">%)</span>
                {isDamaged && (
                  <button
                    type="button"
                    className="dc-curhp-reset"
                    onClick={() => onCurHPChange(0)}
                  >
                    满血
                  </button>
                )}
              </div>
            );
          })()}
        </div>
      )}
    </div>
  );
}
