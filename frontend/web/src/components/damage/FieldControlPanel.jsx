import { WEATHER_UI_OPTIONS, TERRAIN_UI_OPTIONS } from "@pokemon-localdex/store-types/constants";

export default function FieldControlPanel({ field, setField, toggleField, onResetField }) {
  const activeCount =
    (field.weather && field.weather !== "none" ? 1 : 0) +
    (field.terrain && field.terrain !== "none" ? 1 : 0) +
    (field.gravity ? 1 : 0) +
    (field.magicRoom ? 1 : 0) +
    (field.wonderRoom ? 1 : 0) +
    (field.beadsOfRuin ? 1 : 0) +
    (field.tabletsOfRuin ? 1 : 0) +
    (field.swordOfRuin ? 1 : 0) +
    (field.vesselOfRuin ? 1 : 0);

  return (
    <div className="dc-card dc-field-section">
      <div className="dc-card-head">
        <div className="dc-card-title-group">
          <span className="dc-section-title">战场环境</span>
          {activeCount > 0 && <span className="dc-count-pill">{activeCount}</span>}
        </div>
        {activeCount > 0 && onResetField && (
          <button type="button" className="dc-ghost-link" onClick={onResetField}>
            清空场地
          </button>
        )}
      </div>

      <div className="dc-field-groups">
        <div className="dc-sp-group">
          <span className="dc-sp-group-label">天气</span>
          <div className="dc-sp-chips">
            {WEATHER_UI_OPTIONS.map((w) => (
              <button
                key={w.v}
                type="button"
                className={"dc-chip" + (field.weather === w.v ? " dc-chip-on" : "")}
                aria-pressed={field.weather === w.v}
                onClick={() => setField("weather", field.weather === w.v ? "none" : w.v)}
              >
                {w.l}
              </button>
            ))}
          </div>
        </div>

        <div className="dc-sp-group">
          <span className="dc-sp-group-label">场地</span>
          <div className="dc-sp-chips">
            {TERRAIN_UI_OPTIONS.map((t) => (
              <button
                key={t.v}
                type="button"
                className={"dc-chip" + (field.terrain === t.v ? " dc-chip-on" : "")}
                aria-pressed={field.terrain === t.v}
                onClick={() => setField("terrain", field.terrain === t.v ? "none" : t.v)}
              >
                {t.l}
              </button>
            ))}
          </div>
        </div>

        <div className="dc-sp-group">
          <span className="dc-sp-group-label">空间与效果</span>
          <div className="dc-sp-chips">
            <button type="button" className={"dc-chip" + (field.gravity ? " dc-chip-on" : "")} aria-pressed={field.gravity} onClick={() => toggleField("gravity")}>重力</button>
            <button type="button" className={"dc-chip" + (field.magicRoom ? " dc-chip-on" : "")} aria-pressed={field.magicRoom} onClick={() => toggleField("magicRoom")}>魔法空间</button>
            <button type="button" className={"dc-chip" + (field.wonderRoom ? " dc-chip-on" : "")} aria-pressed={field.wonderRoom} onClick={() => toggleField("wonderRoom")}>奇妙空间</button>
          </div>
        </div>

        <div className="dc-sp-group">
          <span className="dc-sp-group-label">灾厄特性</span>
          <div className="dc-sp-chips">
            <button type="button" className={"dc-chip" + (field.beadsOfRuin ? " dc-chip-on" : "")} aria-pressed={field.beadsOfRuin} onClick={() => toggleField("beadsOfRuin")}>灾祸之珠</button>
            <button type="button" className={"dc-chip" + (field.tabletsOfRuin ? " dc-chip-on" : "")} aria-pressed={field.tabletsOfRuin} onClick={() => toggleField("tabletsOfRuin")}>灾祸之碑</button>
            <button type="button" className={"dc-chip" + (field.swordOfRuin ? " dc-chip-on" : "")} aria-pressed={field.swordOfRuin} onClick={() => toggleField("swordOfRuin")}>灾祸之剑</button>
            <button type="button" className={"dc-chip" + (field.vesselOfRuin ? " dc-chip-on" : "")} aria-pressed={field.vesselOfRuin} onClick={() => toggleField("vesselOfRuin")}>灾祸之鼎</button>
          </div>
        </div>
      </div>
    </div>
  );
}
