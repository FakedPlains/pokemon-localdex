import { useMemo, useState } from "react";
import { TYPE_OPTIONS } from "@pokemon-localdex/store-types/constants";
import SideDrawer from "../layout/SideDrawer";
import CustomSelect from "../CustomSelect.jsx";
import TypeChip from "../TypeChip.tsx";
import ExternalImage from "../ExternalImage.tsx";
import { BOX_SORT_OPTIONS, getDisplayedBoxConfigs } from "../teams/boxSort.ts";
import { calcMemberDefenseMultiplier } from "../../utils/teamAnalysis.ts";
import { deleteBoxConfig, duplicateBoxConfig, saveBoxConfig } from "../../utils/teamStorage.js";
import { saveDamageTransfer } from "../../utils/usagePreset.ts";
import { navigate } from "../../utils/router.ts";
import { useToast } from "../Toast.jsx";
import type { BoxConfigItem } from "../../hooks/useBoxStore";
import type { ActiveTeamBridge } from "../../contexts/BoxWorkspaceContext";

export const BOX_DRAG_MIME = "application/x-localdex-box-config";

interface BoxDrawerProps {
  open: boolean;
  mode: "overlay" | "docked";
  onClose: () => void;
  box: BoxConfigItem[];
  loading?: boolean;
  highlightId?: string | null;
  teamBridge: ActiveTeamBridge | null;
  pickSlot: number | null;
  onClearPickSlot: () => void;
  resistTypeFilter: string;
  onResistTypeFilterChange: (type: string) => void;
  onOpenManager: () => void;
  onNewConfig: () => void;
  onEditConfig: (config: BoxConfigItem) => void;
  onPickTeamForConfig: (config: BoxConfigItem) => void;
}

function formatResistMult(mult: number): string {
  if (mult === 0) return "0× 免疫";
  if (mult <= 0.25) return "¼× 强抗";
  if (mult < 1) return "½× 抵抗";
  return `${mult}×`;
}

export default function BoxDrawer({
  open,
  mode,
  onClose,
  box,
  loading = false,
  highlightId,
  teamBridge,
  pickSlot,
  onClearPickSlot,
  resistTypeFilter,
  onResistTypeFilterChange,
  onOpenManager,
  onNewConfig,
  onEditConfig,
  onPickTeamForConfig,
}: BoxDrawerProps) {
  const toast = useToast();
  const [search, setSearch] = useState("");
  const [sortMode, setSortMode] = useState("current");
  const [openMenuId, setOpenMenuId] = useState<string | null>(null);

  // 当前队伍已存在的宝可梦映射（pokemonId -> slot）
  const inTeamSlotByPokemon = useMemo(() => {
    const map = new Map<string, number>();
    if (!teamBridge) return map;
    for (const m of teamBridge.members || []) {
      if (m?.pokemonId) map.set(String(m.pokemonId), Number(m.slot) || 1);
    }
    return map;
  }, [teamBridge]);

  const displayed = useMemo(() => {
    const base = getDisplayedBoxConfigs(box, search, sortMode);
    if (!resistTypeFilter) return base.map((config) => ({ config, resistMult: null as number | null, abilityAdjusted: false }));

    const matched: Array<{ config: BoxConfigItem; resistMult: number; abilityAdjusted: boolean }> = [];
    for (const config of base) {
      const { multiplier, abilityAdjusted } = calcMemberDefenseMultiplier(config, resistTypeFilter);
      if (multiplier < 1) {
        matched.push({ config, resistMult: multiplier, abilityAdjusted });
      }
    }
    // 免疫 > ¼× > ½×
    matched.sort((a, b) => a.resistMult - b.resistMult);
    return matched;
  }, [box, search, sortMode, resistTypeFilter]);

  const handleSendToDamage = (config: BoxConfigItem, side: "atk" | "def") => {
    saveDamageTransfer({
      side,
      generation: config.statMode === "champions" ? "0" : "9",
      battleMode: teamBridge?.format === "singles" ? "singles" : "doubles",
      member: config as unknown as Record<string, unknown>,
    });
    setOpenMenuId(null);
    if (mode === "overlay") onClose();
    navigate("/damage");
  };

  const handleDelete = (config: BoxConfigItem) => {
    if (!config.configId) return;
    deleteBoxConfig(config.configId);
    setOpenMenuId(null);
    toast.info(`已删除「${config.configName || config.nameZh || "配置"}」`, {
      duration: 5000,
      actionLabel: "撤销",
      onAction: () => {
        saveBoxConfig(config);
      },
    });
  };

  const handleDuplicate = (config: BoxConfigItem) => {
    if (!config.configId) return;
    duplicateBoxConfig(config.configId);
    setOpenMenuId(null);
    toast.success("已复制配置");
  };

  const resistOptions = useMemo(
    () => [
      { value: "", label: "全部属性" },
      ...TYPE_OPTIONS.map((t) => ({ value: t.nameZh, label: `抵抗 / 免疫：${t.nameZh}` })),
    ],
    [],
  );

  const isTeamsLinked = Boolean(teamBridge);

  return (
    <SideDrawer
      open={open}
      onClose={onClose}
      side="right"
      mode={mode}
      width={mode === "docked" ? "344px" : "min(420px, 94vw)"}
      title={`宝可梦盒子 · ${box.length}`}
      className={`box-drawer-panel${isTeamsLinked ? " box-drawer-linked" : ""}`}
      headerActions={(
        <div className="box-drawer-head-actions">
          <button
            type="button"
            className="box-drawer-head-btn"
            onClick={onNewConfig}
            title="新建宝可梦配置"
          >
            + 新建
          </button>
          <button
            type="button"
            className="box-drawer-head-btn box-drawer-head-btn-ghost"
            onClick={onOpenManager}
            title="全屏卡片/表格整理盒子"
          >
            全屏整理
          </button>
        </div>
      )}
      footer={!isTeamsLinked ? (
        <a className="box-drawer-teams-link" href="/teams" onClick={onClose}>
          打开队伍工作台
        </a>
      ) : (
        <div className="box-drawer-dock-foot">
          <span>支持点击「+ 入队」或直接拖拽卡片到左侧槽位</span>
        </div>
      )}
    >
      {/* 队伍页联动情境横幅 */}
      {isTeamsLinked && teamBridge && (
        <div className={`box-drawer-context-bar${pickSlot ? " is-picking" : ""}`}>
          <div className="box-drawer-context-text">
            {pickSlot ? (
              <>
                为 <strong>{teamBridge.teamName || "当前队伍"}</strong> 位置 <strong>#{pickSlot}</strong> 选人
              </>
            ) : (
              <>
                正在联动：<strong>{teamBridge.teamName || "当前队伍"}</strong>（{teamBridge.members.length}/6）
              </>
            )}
          </div>
          {pickSlot && (
            <button type="button" className="box-drawer-context-clear" onClick={onClearPickSlot}>
              取消定向
            </button>
          )}
        </div>
      )}

      {/* 搜索、排序与抗性补盲筛选 */}
      <div className="box-drawer-tools">
        <input
          className="box-drawer-search"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder="搜索宝可梦 / 配置名…"
        />
        <CustomSelect
          className="box-drawer-sort-select"
          value={sortMode}
          options={BOX_SORT_OPTIONS}
          onChange={setSortMode}
          align="right"
        />
      </div>

      <div className="box-drawer-resist-bar">
        <label className="box-drawer-resist-label" htmlFor="box-resist-select">抗性补盲</label>
        <CustomSelect
          id="box-resist-select"
          className="box-drawer-resist-select"
          value={resistTypeFilter}
          options={resistOptions}
          onChange={onResistTypeFilterChange}
        />
        {resistTypeFilter && (
          <button
            type="button"
            className="box-drawer-resist-clear"
            onClick={() => onResistTypeFilterChange("")}
            title="清除抗性筛选"
            aria-label="清除抗性筛选"
          >
            <svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
              <path d="M4 4l8 8M12 4l-8 8" />
            </svg>
          </button>
        )}
      </div>

      {loading && box.length > 0 && (
        <div className="box-drawer-loading-hint">正在批量加载宝可梦详情…</div>
      )}

      {displayed.length === 0 ? (
        <div className="box-drawer-empty">
          {box.length === 0
            ? "盒子还是空的。可在图鉴详情里一键存盒子，或点右上角「+ 新建」。"
            : resistTypeFilter
              ? `盒子中暂无抵抗或免疫「${resistTypeFilter}」属性的宝可梦。`
              : "没有匹配的宝可梦配置。"}
        </div>
      ) : (
        <ul className="box-drawer-list">
          {displayed.map(({ config, resistMult, abilityAdjusted }) => {
            const cfgId = String(config.configId || "");
            const imgUrl = config.isShiny && config.shinyImageUrl ? config.shinyImageUrl : (config.imageUrl || "");
            const displayTitle = config.configName || config.nameZh || `#${config.pokemonId || "?"}`;
            const formSub = config.formName && config.formName !== config.nameZh ? config.formName : "";
            const inTeamSlot = inTeamSlotByPokemon.get(String(config.pokemonId || ""));
            const isSameSpeciesBlocked = Boolean(inTeamSlot && inTeamSlot !== pickSlot);
            const isMenuOpen = openMenuId === cfgId;

            return (
              <li
                key={cfgId || displayTitle}
                className={`box-drawer-card${highlightId && cfgId === highlightId ? " box-drawer-card-highlight" : ""}${isSameSpeciesBlocked ? " box-drawer-card-inteam" : ""}`}
                draggable={isTeamsLinked}
                onDragStart={(e) => {
                  if (!isTeamsLinked || !cfgId) return;
                  e.dataTransfer.setData(BOX_DRAG_MIME, cfgId);
                  e.dataTransfer.setData("text/plain", cfgId);
                  e.dataTransfer.effectAllowed = "copy";
                }}
              >
                <div className="box-drawer-card-main">
                  <span className="box-drawer-thumb">
                    {imgUrl
                      ? <ExternalImage src={imgUrl} alt={config.nameZh || ""} />
                      : <span>?</span>}
                    {config.itemImageUrl && (
                      <ExternalImage
                        className="box-drawer-item-badge"
                        src={config.itemImageUrl}
                        alt={config.itemName || ""}
                        title={config.itemName || ""}
                        fallbackText=""
                      />
                    )}
                    {config.isShiny && <span className="box-drawer-shiny-dot" title="异色">✦</span>}
                  </span>

                  <div className="box-drawer-meta">
                    <div className="box-drawer-name-row">
                      <span className="box-drawer-name" title={displayTitle}>{displayTitle}</span>
                      {resistMult !== null && (
                        <span
                          className={`box-drawer-resist-pill${resistMult === 0 ? " is-immune" : ""}`}
                          title={abilityAdjusted ? `计入特性「${config.abilityName}」` : undefined}
                        >
                          {formatResistMult(resistMult)}{abilityAdjusted ? "✦" : ""}
                        </span>
                      )}
                    </div>
                    <div className="box-drawer-sub">
                      {config.configName ? config.nameZh : ""}
                      {config.configName && formSub ? ` · ${formSub}` : formSub}
                      {(config.configName || formSub) && config.abilityName ? " · " : ""}
                      {config.abilityName || ""}
                      {config.nature ? ` · ${config.nature}` : ""}
                      {config.itemName ? ` · ${config.itemName}` : ""}
                    </div>
                    <div className="box-drawer-chips-row">
                      {config.primaryType && <TypeChip type={config.primaryType} size="xs" />}
                      {config.secondaryType && <TypeChip type={config.secondaryType} size="xs" />}
                      {config.statMode === "champions" && <span className="box-drawer-mode-tag">SP</span>}
                    </div>
                  </div>

                  <div className="box-drawer-card-ops">
                    {isTeamsLinked && teamBridge ? (
                      isSameSpeciesBlocked ? (
                        <button
                          type="button"
                          className="box-drawer-inteam-badge"
                          onClick={() => teamBridge.onHighlightSlot?.(inTeamSlot!)}
                          title="已在当前队伍中，点击定位该槽位"
                        >
                          位置 {inTeamSlot}
                        </button>
                      ) : (
                        <button
                          type="button"
                          className="box-drawer-add-btn"
                          onClick={(e) => {
                            const ok = teamBridge.onAddFromBox(config, pickSlot, e.currentTarget);
                            if (ok && pickSlot) onClearPickSlot();
                          }}
                          title={pickSlot ? `放入位置 ${pickSlot}` : "加入当前队伍"}
                        >
                          {pickSlot ? `放#${pickSlot}` : "+ 入队"}
                        </button>
                      )
                    ) : (
                      <button
                        type="button"
                        className="box-drawer-add-btn box-drawer-add-btn-soft"
                        onClick={() => onPickTeamForConfig(config)}
                        title="加入指定队伍"
                      >
                        + 入队
                      </button>
                    )}

                    <button
                      type="button"
                      className="box-drawer-more-btn"
                      onClick={() => setOpenMenuId(isMenuOpen ? null : cfgId)}
                      title="更多操作"
                      aria-label="更多操作"
                    >
                      <svg width="14" height="14" viewBox="0 0 14 14" fill="currentColor" aria-hidden="true">
                        <circle cx="3" cy="7" r="1.25" />
                        <circle cx="7" cy="7" r="1.25" />
                        <circle cx="11" cy="7" r="1.25" />
                      </svg>
                    </button>
                  </div>
                </div>

                {/* 招式紧凑预览 */}
                {(() => {
                  const filledMoves = (config.moves || []).filter(Boolean).slice(0, 4);
                  if (filledMoves.length === 0) return null;
                  return (
                    <div className="box-drawer-moves">
                      {filledMoves.map((mv, idx) => {
                        const mvInfo = config._movesInfo?.[mv];
                        const mvType = mvInfo?.type || "";
                        return (
                          <span
                            key={`${mv}-${idx}`}
                            className={`box-drawer-move-pill${mvType ? ` is-typed type-bg-${mvType}` : ""}`}
                            title={`${mv}${mvType ? ` · ${mvType}` : ""}${mvInfo?.power ? ` · 威力 ${mvInfo.power}` : ""}`}
                          >
                            {mvType && (
                              <img
                                className="box-drawer-move-icon"
                                src={`${import.meta.env.BASE_URL}assets/type-icons/type-${mvType}@sm.png`}
                                alt=""
                              />
                            )}
                            <span className="box-drawer-move-name">{mv}</span>
                          </span>
                        );
                      })}
                    </div>
                  );
                })()}

                {/* 展开快捷操作条 */}
                {isMenuOpen && (
                  <div className="box-drawer-quick-bar">
                    <button type="button" onClick={() => { setOpenMenuId(null); onEditConfig(config); }}>编辑</button>
                    <button type="button" onClick={() => handleDuplicate(config)}>复制</button>
                    <button type="button" onClick={() => handleSendToDamage(config, "atk")}>算伤(攻)</button>
                    <button type="button" onClick={() => handleSendToDamage(config, "def")}>算伤(守)</button>
                    <button type="button" className="danger-text" onClick={() => handleDelete(config)}>删除</button>
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </SideDrawer>
  );
}
