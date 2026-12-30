import { STELLAR_TYPE_ID } from "@pokemon-localdex/store-types/constants";

function clampMoveCount(value) {
  return Math.max(0, Math.min(10, Number(value) || 0));
}

export default function MoveExtrasPanel({
  generation,
  critical,
  setCritical,
  moveHits,
  setMoveHits,
  timesUsed,
  setTimesUsed,
  useZ,
  setUseZ,
  useMax,
  setUseMax,
  teraType,
  isStellarFirstUse,
  setIsStellarFirstUse,
  itemName,
  timesUsedWithMetronome,
  setTimesUsedWithMetronome,
}) {
  const gen = Number(generation);
  const isStellarTera = Number(teraType) === STELLAR_TYPE_ID;
  const hasMetronome = itemName === "节拍器";
  const hasConditionalExtras = gen === 7 || gen === 8 || isStellarTera || hasMetronome;

  return (
    <div className="dc-move-extras-wrap">
      <div className="dc-move-extras">
        <button
          type="button"
          className={"dc-chip" + (critical ? " dc-chip-on" : "")}
          aria-pressed={critical}
          onClick={() => setCritical(!critical)}
        >
          暴击
        </button>

        <label className="dc-mini-field">
          <span className="dc-move-extras-label">连击</span>
          <input
            type="number"
            className="dc-hits-input"
            min={0}
            max={10}
            value={moveHits}
            onChange={(e) => setMoveHits(clampMoveCount(e.target.value))}
          />
          <span className="dc-hits-hint">{moveHits === 0 ? "默认" : `${moveHits}次`}</span>
        </label>

        <label className="dc-mini-field">
          <span className="dc-move-extras-label">已用</span>
          <input
            type="number"
            className="dc-hits-input"
            min={0}
            max={10}
            value={timesUsed}
            onChange={(e) => setTimesUsed(clampMoveCount(e.target.value))}
          />
        </label>
      </div>

      {hasConditionalExtras && (
        <div className="dc-move-extras dc-move-extras-sub">
          {gen === 7 && (
            <button type="button" className={"dc-chip" + (useZ ? " dc-chip-on" : "")} aria-pressed={useZ} onClick={() => setUseZ(!useZ)}>
              Z招式
            </button>
          )}
          {gen === 8 && (
            <button type="button" className={"dc-chip" + (useMax ? " dc-chip-on" : "")} aria-pressed={useMax} onClick={() => setUseMax(!useMax)}>
              极巨招式
            </button>
          )}
          {isStellarTera && (
            <button
              type="button"
              className={"dc-chip" + (isStellarFirstUse ? " dc-chip-on" : "")}
              aria-pressed={isStellarFirstUse}
              onClick={() => setIsStellarFirstUse(!isStellarFirstUse)}
            >
              星晶首次
            </button>
          )}
          {hasMetronome && (
            <label className="dc-mini-field">
              <span className="dc-move-extras-label">节拍器</span>
              <input
                type="number"
                className="dc-hits-input"
                min={0}
                max={10}
                value={timesUsedWithMetronome}
                onChange={(e) => setTimesUsedWithMetronome(clampMoveCount(e.target.value))}
              />
            </label>
          )}
        </div>
      )}
    </div>
  );
}
