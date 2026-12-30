import { useState } from "react";
import SearchSelect from "../SearchSelect.jsx";

const STATUS_SELECT_OPTIONS = [
  { value: "none", label: "健康" },
  { value: "burn", label: "烧伤" },
  { value: "paralysis", label: "麻痹" },
  { value: "poison", label: "中毒" },
  { value: "tox", label: "剧毒" },
  { value: "sleep", label: "睡眠" },
  { value: "freeze", label: "冰冻" },
];

//  子组件：单侧状态效果面板（高频直达 + 低频修正折叠）
// ══════════════════════════════════════════════════════════════

export default function StatusPanel({
  label,
  side,
  status,
  setStatus,
  toxicCounter,
  setToxicCounter,
  stealthRock,
  setStealthRock,
  spikes,
  setSpikes,
  steelsurge,
  setSteelsurge,
  reflect,
  setReflect,
  lightScreen,
  setLightScreen,
  auroraVeil,
  setAuroraVeil,
  protect,
  setProtect,
  helpingHand,
  setHelpingHand,
  tailwind,
  setTailwind,
  friendGuard,
  setFriendGuard,
  switchingOut,
  setSwitchingOut,
  seeded,
  setSeeded,
  nightmared,
  setNightmared,
  saltCured,
  setSaltCured,
  foresight,
  setForesight,
  charge,
  setCharge,
  fireBoost,
  setFireBoost,
  flowerGift,
  setFlowerGift,
  powerTrick,
  setPowerTrick,
  steelySpirit,
  setSteelySpirit,
  battery,
  setBattery,
  powerSpot,
  setPowerSpot,
  isDynamaxed,
  setIsDynamaxed,
  alliesFainted,
  setAlliesFainted,
  generation,
}) {
  const [moreOpen, setMoreOpen] = useState(false);

  const extraActiveCount =
    (steelsurge ? 1 : 0) +
    (switchingOut ? 1 : 0) +
    (seeded ? 1 : 0) +
    (nightmared ? 1 : 0) +
    (saltCured ? 1 : 0) +
    (foresight ? 1 : 0) +
    (charge ? 1 : 0) +
    (fireBoost ? 1 : 0) +
    (flowerGift ? 1 : 0) +
    (steelySpirit ? 1 : 0) +
    (battery ? 1 : 0) +
    (powerSpot ? 1 : 0) +
    (powerTrick ? 1 : 0) +
    (Number(generation) === 8 && isDynamaxed ? 1 : 0) +
    (alliesFainted > 0 ? 1 : 0);

  return (
    <div className={`dc-card dc-status-panel${side === "atk" ? " dc-status-panel-atk" : side === "def" ? " dc-status-panel-def" : ""}`}>
      <div className="dc-sp-header">
        <div className="dc-sp-title-row">
          <span className={`dc-side-dot${side === "atk" ? " dc-side-dot-atk" : " dc-side-dot-def"}`} />
          <span className="dc-sp-title">{label}</span>
        </div>
        <div className="dc-sp-status-row">
          <div className="dc-status-select-wrap">
            <SearchSelect
              value={status || "none"}
              options={STATUS_SELECT_OPTIONS}
              onChange={(val) => setStatus(val)}
              placeholder="健康"
            />
          </div>
          {status === "tox" && (
            <label className="dc-toxic-counter">
              <span>回合</span>
              <input
                type="number"
                className="dc-toxic-input"
                min={0}
                max={15}
                value={toxicCounter || 0}
                onChange={(e) => setToxicCounter(Math.max(0, Math.min(15, Number(e.target.value) || 0)))}
              />
            </label>
          )}
        </div>
      </div>

      {/* 高频对战状态：默认常驻 */}
      <div className="dc-sp-group">
        <span className="dc-sp-group-label">屏障与钉</span>
        <div className="dc-sp-chips">
          <button type="button" className={"dc-chip" + (reflect ? " dc-chip-on" : "")} aria-pressed={reflect} onClick={() => setReflect(!reflect)}>反射壁</button>
          <button type="button" className={"dc-chip" + (lightScreen ? " dc-chip-on" : "")} aria-pressed={lightScreen} onClick={() => setLightScreen(!lightScreen)}>光墙</button>
          <button type="button" className={"dc-chip" + (auroraVeil ? " dc-chip-on" : "")} aria-pressed={auroraVeil} onClick={() => setAuroraVeil(!auroraVeil)}>极光幕</button>
          <button type="button" className={"dc-chip" + (stealthRock ? " dc-chip-on" : "")} aria-pressed={stealthRock} onClick={() => setStealthRock(!stealthRock)}>隐石</button>
          <button type="button" className={"dc-chip" + (spikes > 0 ? " dc-chip-on" : "")} aria-pressed={spikes > 0} onClick={() => setSpikes(spikes >= 3 ? 0 : spikes + 1)}>
            撒菱{spikes > 0 ? `×${spikes}` : ""}
          </button>
        </div>
      </div>

      <div className="dc-sp-group">
        <span className="dc-sp-group-label">常用辅助</span>
        <div className="dc-sp-chips">
          <button type="button" className={"dc-chip" + (protect ? " dc-chip-on" : "")} aria-pressed={protect} onClick={() => setProtect(!protect)}>守住</button>
          <button type="button" className={"dc-chip" + (helpingHand ? " dc-chip-on" : "")} aria-pressed={helpingHand} onClick={() => setHelpingHand(!helpingHand)}>帮助</button>
          <button type="button" className={"dc-chip" + (tailwind ? " dc-chip-on" : "")} aria-pressed={tailwind} onClick={() => setTailwind(!tailwind)}>顺风</button>
          <button type="button" className={"dc-chip" + (friendGuard ? " dc-chip-on" : "")} aria-pressed={friendGuard} onClick={() => setFriendGuard(!friendGuard)}>友情防守</button>
        </div>
      </div>

      {/* 低频状态与队友修正：按需展开，带激活计数角标 */}
      <div className="dc-sp-more">
        <button
          type="button"
          className={`dc-sp-more-toggle${moreOpen ? " is-open" : ""}`}
          aria-expanded={moreOpen}
          onClick={() => setMoreOpen((v) => !v)}
        >
          <span>更多状态修正</span>
          {extraActiveCount > 0 && <span className="dc-count-pill">{extraActiveCount}</span>}
          <svg className="dc-chevron-svg" width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
            <path d="M3 4.5L6 7.5L9 4.5" />
          </svg>
        </button>

        {moreOpen && (
          <div className="dc-sp-more-body">
            <div className="dc-sp-group">
              <span className="dc-sp-group-label">异常与场况</span>
              <div className="dc-sp-chips">
                <button type="button" className={"dc-chip" + (seeded ? " dc-chip-on" : "")} aria-pressed={seeded} onClick={() => setSeeded(!seeded)}>寄生种子</button>
                <button type="button" className={"dc-chip" + (nightmared ? " dc-chip-on" : "")} aria-pressed={nightmared} onClick={() => setNightmared(!nightmared)}>噩梦</button>
                <button type="button" className={"dc-chip" + (saltCured ? " dc-chip-on" : "")} aria-pressed={saltCured} onClick={() => setSaltCured(!saltCured)}>盐腌</button>
                <button type="button" className={"dc-chip" + (foresight ? " dc-chip-on" : "")} aria-pressed={foresight} onClick={() => setForesight(!foresight)}>识破</button>
                <button type="button" className={"dc-chip" + (charge ? " dc-chip-on" : "")} aria-pressed={charge} onClick={() => setCharge(!charge)}>充电</button>
                <button type="button" className={"dc-chip" + (fireBoost ? " dc-chip-on" : "")} aria-pressed={fireBoost} onClick={() => setFireBoost(!fireBoost)}>引火增益</button>
                <button type="button" className={"dc-chip" + (switchingOut ? " dc-chip-on" : "")} aria-pressed={switchingOut} onClick={() => setSwitchingOut(!switchingOut)}>换入中</button>
                <button type="button" className={"dc-chip" + (steelsurge ? " dc-chip-on" : "")} aria-pressed={steelsurge} onClick={() => setSteelsurge(!steelsurge)}>钢刺</button>
              </div>
            </div>

            <div className="dc-sp-group">
              <span className="dc-sp-group-label">队友与特殊</span>
              <div className="dc-sp-chips">
                <button type="button" className={"dc-chip" + (flowerGift ? " dc-chip-on" : "")} aria-pressed={flowerGift} onClick={() => setFlowerGift(!flowerGift)}>花之礼</button>
                <button type="button" className={"dc-chip" + (steelySpirit ? " dc-chip-on" : "")} aria-pressed={steelySpirit} onClick={() => setSteelySpirit(!steelySpirit)}>钢之意志</button>
                <button type="button" className={"dc-chip" + (battery ? " dc-chip-on" : "")} aria-pressed={battery} onClick={() => setBattery(!battery)}>蓄电池</button>
                <button type="button" className={"dc-chip" + (powerSpot ? " dc-chip-on" : "")} aria-pressed={powerSpot} onClick={() => setPowerSpot(!powerSpot)}>能量点</button>
                <button type="button" className={"dc-chip" + (powerTrick ? " dc-chip-on" : "")} aria-pressed={powerTrick} onClick={() => setPowerTrick(!powerTrick)}>力量戏法</button>
                {Number(generation) === 8 && (
                  <button type="button" className={"dc-chip" + (isDynamaxed ? " dc-chip-on" : "")} aria-pressed={isDynamaxed} onClick={() => setIsDynamaxed(!isDynamaxed)}>极巨化</button>
                )}
              </div>
              <label className="dc-sp-inline-field">
                <span className="dc-sp-inline-label">倒下队友</span>
                <input
                  type="number"
                  className="dc-sp-mini-input"
                  min={0}
                  max={5}
                  value={alliesFainted || 0}
                  onChange={(e) => setAlliesFainted(Math.max(0, Math.min(5, Number(e.target.value) || 0)))}
                />
              </label>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
