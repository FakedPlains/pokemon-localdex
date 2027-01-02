import type { SpeedAbilityHint, SpeedAbilityMod, SpeedItemMod } from "../../utils/speedTierModel.ts";

interface SpeedTierModifierStripProps {
  selfStage: number;
  selfTailwind: boolean;
  effectiveSelfItem: SpeedItemMod;
  itemSyncedFromLoadout: boolean;
  effectiveSelfAbility: SpeedAbilityMod;
  abilitySyncedFromLoadout: boolean;
  selfAbilityHints: SpeedAbilityHint[];
  loadoutAbilityName: string;
  selfParalyzed: boolean;
  trickRoom: boolean;
  oppTailwind: boolean;
  hasAnyModifier: boolean;
  onToggleTailwind: () => void;
  onSetItemOverride: (next: SpeedItemMod) => void;
  onSetAbilityOverride: (next: SpeedAbilityMod) => void;
  onAdjustStage: (updater: (prev: number) => number) => void;
  onToggleParalyzed: () => void;
  onToggleTrickRoom: () => void;
  onToggleOppTailwind: () => void;
  onResetModifiers: () => void;
}

export default function SpeedTierModifierStrip({
  selfStage,
  selfTailwind,
  effectiveSelfItem,
  itemSyncedFromLoadout,
  effectiveSelfAbility,
  abilitySyncedFromLoadout,
  selfAbilityHints,
  loadoutAbilityName,
  selfParalyzed,
  trickRoom,
  oppTailwind,
  hasAnyModifier,
  onToggleTailwind,
  onSetItemOverride,
  onSetAbilityOverride,
  onAdjustStage,
  onToggleParalyzed,
  onToggleTrickRoom,
  onToggleOppTailwind,
  onResetModifiers,
}: SpeedTierModifierStripProps) {
  return (
    <div className="dex-st-mod-strip">
      <button
        type="button"
        className={`dex-st-chip${selfTailwind ? " is-active" : ""}`}
        aria-pressed={selfTailwind}
        onClick={onToggleTailwind}
      >
        顺风 ×2
      </button>

      <button
        type="button"
        className={`dex-st-chip${effectiveSelfItem === "scarf" ? " is-active" : ""}`}
        aria-pressed={effectiveSelfItem === "scarf"}
        onClick={() => onSetItemOverride(effectiveSelfItem === "scarf" ? "none" : "scarf")}
        title={effectiveSelfItem === "scarf" && itemSyncedFromLoadout ? "已同步配装道具" : undefined}
      >
        讲究围巾 ×1.5
        {effectiveSelfItem === "scarf" && itemSyncedFromLoadout && <em className="dex-st-sync-dot">配装</em>}
      </button>

      {selfAbilityHints.length > 0 ? (
        selfAbilityHints.map((hint) => {
          if (hint.mod === "stage_plus") {
            const active = selfStage > 0;
            return (
              <button
                key={hint.nameZh}
                type="button"
                className={`dex-st-chip${active ? " is-active" : ""}`}
                aria-pressed={active}
                onClick={() => onAdjustStage((s) => (s > 0 ? 0 : 1))}
                title={`${hint.nameZh}（${hint.condition}）`}
              >
                {hint.nameZh} {hint.multiplierLabel}
                {loadoutAbilityName === hint.nameZh && <em className="dex-st-sync-dot">配装</em>}
              </button>
            );
          }
          const abilityMod: SpeedAbilityMod = hint.mod;
          const active = effectiveSelfAbility === abilityMod;
          const boosterSynced =
            active &&
            abilitySyncedFromLoadout &&
            (hint.nameZh === "古代活性" || hint.nameZh === "夸克充能");
          return (
            <button
              key={hint.nameZh}
              type="button"
              className={`dex-st-chip${active ? " is-active" : ""}`}
              aria-pressed={active}
              onClick={() => onSetAbilityOverride(active ? "none" : abilityMod)}
              title={
                boosterSynced
                  ? `${hint.nameZh}（已同步配装驱劲能量激活）`
                  : `${hint.nameZh}（${hint.condition}）`
              }
            >
              {hint.nameZh} {hint.multiplierLabel}
              {(boosterSynced || loadoutAbilityName === hint.nameZh) && <em className="dex-st-sync-dot">配装</em>}
            </button>
          );
        })
      ) : (
        <button
          type="button"
          className={`dex-st-chip${effectiveSelfAbility === "double" ? " is-active" : ""}`}
          aria-pressed={effectiveSelfAbility === "double"}
          onClick={() => onSetAbilityOverride(effectiveSelfAbility === "double" ? "none" : "double")}
          title="叶绿素 / 悠游自如 / 拨沙 / 拨雪 / 轻装等"
        >
          特性 ×2
        </button>
      )}

      <span className="dex-st-stage-ctrl" role="group" aria-label="速度能力等级">
        <button
          type="button"
          className="dex-st-stage-btn"
          disabled={selfStage <= -6}
          onClick={() => onAdjustStage((s) => Math.max(-6, s - 1))}
          title="速度等级 -1"
        >
          −
        </button>
        <span className={`dex-st-stage-val${selfStage > 0 ? " is-up" : selfStage < 0 ? " is-down" : ""}`}>
          {selfStage > 0 ? `+${selfStage}` : selfStage}级
        </span>
        <button
          type="button"
          className="dex-st-stage-btn"
          disabled={selfStage >= 6}
          onClick={() => onAdjustStage((s) => Math.min(6, s + 1))}
          title="速度等级 +1"
        >
          +
        </button>
      </span>

      <button
        type="button"
        className={`dex-st-chip is-warn${selfParalyzed ? " is-active" : ""}`}
        aria-pressed={selfParalyzed}
        onClick={onToggleParalyzed}
      >
        麻痹
      </button>

      <button
        type="button"
        className={`dex-st-chip is-tr${trickRoom ? " is-active" : ""}`}
        aria-pressed={trickRoom}
        onClick={onToggleTrickRoom}
      >
        戏法空间
      </button>

      <button
        type="button"
        className={`dex-st-chip is-opp${oppTailwind ? " is-active" : ""}`}
        aria-pressed={oppTailwind}
        onClick={onToggleOppTailwind}
      >
        对手顺风
      </button>

      {hasAnyModifier && (
        <button type="button" className="dex-st-reset-btn" onClick={onResetModifiers}>
          重置
        </button>
      )}
    </div>
  );
}
