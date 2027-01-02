import { useEffect, useMemo, useRef, useState } from "react";
import { NATURE_EFFECTS, STAT_KEYS, STAT_LABELS_COMPACT } from "@pokemon-localdex/store-types/constants";
import TypeChip from "../TypeChip.tsx";
import ExternalImage from "../ExternalImage.tsx";
import { calculateFinalStat } from "../../utils/statCalcModel";
import { BOX_DRAG_MIME } from "../box/BoxDrawer";
import type { HydratedPokemonConfig } from "../../utils/entityHydration.ts";

export const TEAM_SLOT_DRAG_MIME = "application/x-localdex-team-slot";

interface TeamMemberSlotProps {
  slot: number;
  member: HydratedPokemonConfig | null;
  highlighted?: boolean;
  editing?: boolean;
  hasLinkedBoxSource?: boolean;
  onPickFromBox: (slot: number) => void;
  onCreateMember: (slot: number) => void;
  onEditMember: (slot: number, member: HydratedPokemonConfig) => void;
  onRemoveMember: (slot: number) => void;
  onSyncToBox: (member: HydratedPokemonConfig, createNew: boolean, fromEl: Element | null) => void;
  onSendToDamage: (member: HydratedPokemonConfig, side: "atk" | "def") => void;
  onDropBoxConfig: (slot: number, boxConfigId: string) => void;
  onReorderSlots: (fromSlot: number, toSlot: number) => void;
}

export default function TeamMemberSlot({
  slot,
  member,
  highlighted = false,
  editing = false,
  hasLinkedBoxSource = false,
  onPickFromBox,
  onCreateMember,
  onEditMember,
  onRemoveMember,
  onSyncToBox,
  onSendToDamage,
  onDropBoxConfig,
  onReorderSlots,
}: TeamMemberSlotProps) {
  const [dragOver, setDragOver] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!menuOpen) return;
    const handler = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setMenuOpen(false);
      }
    };
    document.addEventListener("mousedown", handler);
    return () => document.removeEventListener("mousedown", handler);
  }, [menuOpen]);

  const finalStats = useMemo(() => {
    if (!member?.baseStats) return null;
    const detail = { baseStats: member.baseStats };
    return Object.fromEntries(
      STAT_KEYS.map((k) => [k, calculateFinalStat(member, detail, k)]),
    ) as Record<string, number>;
  }, [member]);

  const activeNature = member?.statMode === "champions"
    ? (member.champNature || member.nature || "认真")
    : (member?.nature || "认真");
  const natureEff = NATURE_EFFECTS[activeNature];

  const handleDragOver = (e: React.DragEvent) => {
    const types = Array.from(e.dataTransfer.types || []);
    if (types.includes(BOX_DRAG_MIME) || types.includes(TEAM_SLOT_DRAG_MIME) || types.includes("text/plain")) {
      e.preventDefault();
      e.dataTransfer.dropEffect = types.includes(TEAM_SLOT_DRAG_MIME) ? "move" : "copy";
      if (!dragOver) setDragOver(true);
    }
  };

  const handleDragLeave = (e: React.DragEvent) => {
    if (!e.currentTarget.contains(e.relatedTarget as Node)) {
      setDragOver(false);
    }
  };

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault();
    setDragOver(false);

    const fromSlotStr = e.dataTransfer.getData(TEAM_SLOT_DRAG_MIME);
    if (fromSlotStr) {
      const fromSlot = Number(fromSlotStr);
      if (Number.isInteger(fromSlot) && fromSlot >= 1 && fromSlot <= 6 && fromSlot !== slot) {
        onReorderSlots(fromSlot, slot);
      }
      return;
    }

    const boxConfigId = e.dataTransfer.getData(BOX_DRAG_MIME) || e.dataTransfer.getData("text/plain");
    if (boxConfigId) {
      onDropBoxConfig(slot, boxConfigId);
    }
  };

  // ── 空槽位 ──
  if (!member || !member.pokemonId) {
    return (
      <div
        data-team-slot={slot}
        className={`tm-slot tm-slot-empty${dragOver ? " is-drag-over" : ""}${highlighted ? " is-highlighted" : ""}${editing ? " is-editing" : ""}`}
        onDragOver={handleDragOver}
        onDragLeave={handleDragLeave}
        onDrop={handleDrop}
      >
        <span className="tm-slot-num">#{slot}</span>
        {editing && <span className="tm-editing-badge">新建中</span>}
        <div className="tm-empty-content">
          <div className="tm-empty-hint">{dragOver ? "松开以放入此槽位" : editing ? "正在下方配置此槽位" : `空槽位 ${slot}`}</div>
          <div className="tm-empty-actions">
            <button
              type="button"
              className="tm-empty-btn tm-empty-btn-primary"
              onClick={() => onPickFromBox(slot)}
            >
              从盒子选取
            </button>
            <button
              type="button"
              className="tm-empty-btn"
              onClick={() => onCreateMember(slot)}
            >
              + 新建宝可梦
            </button>
          </div>
        </div>
      </div>
    );
  }

  // ── 已填充成员槽位 ──
  const imgUrl = member.isShiny && member.shinyImageUrl ? member.shinyImageUrl : (member.imageUrl || "");
  const displayTitle = member.configName || member.nameZh || `#${member.pokemonId}`;
  const formSub = member.formName && member.formName !== member.nameZh ? member.formName : "";
  const isChamp = member.statMode === "champions";

  return (
    <article
      data-team-slot={slot}
      className={`tm-slot tm-slot-filled${dragOver ? " is-drag-over" : ""}${highlighted ? " is-highlighted" : ""}${editing ? " is-editing" : ""}`}
      draggable
      onDragStart={(e) => {
        e.dataTransfer.setData(TEAM_SLOT_DRAG_MIME, String(slot));
        e.dataTransfer.effectAllowed = "move";
      }}
      onDragOver={handleDragOver}
      onDragLeave={handleDragLeave}
      onDrop={handleDrop}
    >
      {/* 顶栏 */}
      <div className="tm-card-head">
        <span className="tm-slot-handle" title="按住拖拽调整队伍顺序">
          <svg width="10" height="14" viewBox="0 0 10 14" fill="currentColor" opacity="0.45">
            <circle cx="2.5" cy="3" r="1.2" /><circle cx="7.5" cy="3" r="1.2" />
            <circle cx="2.5" cy="7" r="1.2" /><circle cx="7.5" cy="7" r="1.2" />
            <circle cx="2.5" cy="11" r="1.2" /><circle cx="7.5" cy="11" r="1.2" />
          </svg>
          #{slot}
        </span>

        <div className="tm-title-group" onClick={() => onEditMember(slot, member)} role="button" tabIndex={0}>
          <strong className="tm-name" title={displayTitle}>{displayTitle}</strong>
          {editing && <span className="tm-editing-pill">编辑中</span>}
          {formSub && <span className="tm-form-sub">{formSub}</span>}
          <span className="tm-lv">Lv.{member.level || 50}</span>
        </div>

        <div className="tm-head-ops">
          <button
            type="button"
            className="tm-op-btn"
            onClick={() => onEditMember(slot, member)}
            title="编辑该成员配置"
          >
            编辑
          </button>
          <button
            type="button"
            className="tm-op-btn"
            onClick={() => onPickFromBox(slot)}
            title="从盒子替换此位置"
          >
            替换
          </button>
          <div className="tm-menu-wrap" ref={menuRef}>
            <button
              type="button"
              className="tm-op-btn tm-op-more"
              onClick={() => setMenuOpen((v) => !v)}
              title="更多操作"
              aria-label="更多操作"
            >
              <svg width="14" height="14" viewBox="0 0 14 14" fill="currentColor" aria-hidden="true">
                <circle cx="3" cy="7" r="1.25" />
                <circle cx="7" cy="7" r="1.25" />
                <circle cx="11" cy="7" r="1.25" />
              </svg>
            </button>
            {menuOpen && (
              <div className="tm-dropdown">
                <button
                  type="button"
                  onClick={(e) => {
                    setMenuOpen(false);
                    onSyncToBox(member, !hasLinkedBoxSource, e.currentTarget);
                  }}
                >
                  {hasLinkedBoxSource ? "同步更新回盒子" : "存入宝可梦盒子"}
                </button>
                {hasLinkedBoxSource && (
                  <button
                    type="button"
                    onClick={(e) => {
                      setMenuOpen(false);
                      onSyncToBox(member, true, e.currentTarget);
                    }}
                  >
                    另存为新盒子配置
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => {
                    setMenuOpen(false);
                    onSendToDamage(member, "atk");
                  }}
                >
                  发去算伤（攻击方）
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setMenuOpen(false);
                    onSendToDamage(member, "def");
                  }}
                >
                  发去算伤（防守方）
                </button>
                <button
                  type="button"
                  className="danger-text"
                  onClick={() => {
                    setMenuOpen(false);
                    onRemoveMember(slot);
                  }}
                >
                  移出队伍
                </button>
              </div>
            )}
          </div>
        </div>
      </div>

      {/* 中部：立绘 + 属性/特性/性格 + 2x2 招式 */}
      <div className="tm-card-body">
        <div className="tm-visual-col" onClick={() => onEditMember(slot, member)}>
          <div className="tm-avatar">
            {imgUrl ? (
              <ExternalImage src={imgUrl} alt={member.nameZh || ""} fallbackClassName="tm-avatar-empty" />
            ) : (
              <span className="tm-avatar-empty">?</span>
            )}
            {member.itemImageUrl && (
              <ExternalImage
                className="tm-item-badge"
                src={member.itemImageUrl}
                alt={member.itemName || ""}
                title={member.itemName || ""}
                fallbackText=""
              />
            )}
            {member.isShiny && <span className="tm-shiny-badge" title="异色">✦</span>}
          </div>
          <div className="tm-types">
            {member.primaryType && <TypeChip type={member.primaryType} size="xs" />}
            {member.secondaryType && <TypeChip type={member.secondaryType} size="xs" />}
          </div>
        </div>

        <div className="tm-info-col">
          <div className="tm-meta-tags">
            <span className="tm-meta-tag" title="特性">
              {member.abilityName || "未选特性"}
            </span>
            <span className="tm-meta-tag" title="性格">
              {activeNature}
            </span>
            <span className={`tm-meta-tag${member.itemName ? " tm-meta-item" : " is-empty"}`} title="道具">
              {member.itemName || "无道具"}
            </span>
            <span className="tm-meta-mode">{isChamp ? "SP" : "EV"}</span>
          </div>

          <div className="tm-moves-grid">
            {[0, 1, 2, 3].map((idx) => {
              const mvName = member.moves?.[idx] || "";
              const mvInfo = mvName ? member._movesInfo?.[mvName] : null;
              if (!mvName) {
                return (
                  <span key={idx} className="tm-move-pill tm-move-empty">
                    —
                  </span>
                );
              }
              return (
                <span
                  key={`${mvName}-${idx}`}
                  className={`tm-move-pill${mvInfo?.type ? ` type-bg-${mvInfo.type}` : ""}`}
                  title={`${mvName}${mvInfo?.type ? ` · ${mvInfo.type}` : ""}${mvInfo?.power ? ` · 威力 ${mvInfo.power}` : ""}`}
                >
                  {mvInfo?.type && (
                    <img
                      className="tm-move-icon"
                      src={`${import.meta.env.BASE_URL}assets/type-icons/type-${mvInfo.type}@sm.png`}
                      alt=""
                    />
                  )}
                  <span className="tm-move-name">{mvName}</span>
                </span>
              );
            })}
          </div>
        </div>
      </div>

      {/* 底部：紧凑能力值条 */}
      {finalStats && (
        <div className="tm-stats-strip">
          {STAT_KEYS.map((k) => {
            const isUp = natureEff?.up === k;
            const isDown = natureEff?.down === k;
            const invested = isChamp ? Number(member.sps?.[k] || 0) : Number(member.evs?.[k] || 0);
            return (
              <div
                key={k}
                className={`tm-stat-cell${invested > 0 ? " is-invested" : ""}${isUp ? " is-up" : isDown ? " is-down" : ""}`}
                title={`${STAT_LABELS_COMPACT[k]}：实数 ${finalStats[k]}（${isChamp ? `${invested} SP` : `${invested} EV`}）`}
              >
                <span className="tm-stat-k">
                  {STAT_LABELS_COMPACT[k]}
                  {isUp ? "↑" : isDown ? "↓" : ""}
                </span>
                <strong className="tm-stat-v">{finalStats[k]}</strong>
              </div>
            );
          })}
        </div>
      )}
    </article>
  );
}
