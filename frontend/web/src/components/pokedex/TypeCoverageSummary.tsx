import { useMemo } from "react";
import {
  TYPE_CHART_BY_ID,
  TYPE_IDS,
  TYPE_OPTIONS,
  typeNameToId,
} from "@pokemon-localdex/store-types/constants";

interface CoverageSummaryProps {
  primaryType: string | null;
  secondaryType: string | null;
}

function TypeChips({ items }: { items: { name: string; mult: number }[] }) {
  if (items.length === 0) return <span className="tcs-none">—</span>;
  return (
    <div className="tcs-chips">
      {items.map(({ name }) => (
        <span key={name} className={`type-chip type-${name}`}>
          <img
            className="type-chip-icon"
            src={`${import.meta.env.BASE_URL}assets/type-icons/type-${name}@sm.png`}
            alt=""
          />
          {name}
        </span>
      ))}
    </div>
  );
}

/**
 * Type offensive & defensive matchup summary for the Pokedex detail Bento bottom card.
 */
export function TypeCoverageSummary({ primaryType, secondaryType }: CoverageSummaryProps) {
  const coverage = useMemo(() => {
    const primaryId = typeNameToId(primaryType);
    const secondaryId = typeNameToId(secondaryType);

    const offSuper: { name: string; mult: number }[] = [];
    const offResist: { name: string; mult: number }[] = [];
    const offImmune: { name: string; mult: number }[] = [];

    for (let i = 0; i < TYPE_IDS.length; i++) {
      const defId = TYPE_IDS[i];
      let bestMult = 1;
      if (primaryId) {
        const idx = TYPE_IDS.indexOf(defId);
        if (idx >= 0) bestMult = TYPE_CHART_BY_ID[primaryId][idx];
      }
      if (secondaryId && secondaryId !== primaryId) {
        const idx = TYPE_IDS.indexOf(defId);
        if (idx >= 0) bestMult = Math.max(bestMult, TYPE_CHART_BY_ID[secondaryId][idx]);
      }
      const name = TYPE_OPTIONS[i].nameZh;
      if (bestMult >= 2) offSuper.push({ name, mult: bestMult });
      else if (bestMult > 0 && bestMult < 1) offResist.push({ name, mult: bestMult });
      else if (bestMult === 0) offImmune.push({ name, mult: bestMult });
    }

    const defWeak: { name: string; mult: number }[] = [];
    const defResist: { name: string; mult: number }[] = [];
    const defImmune: { name: string; mult: number }[] = [];

    for (let i = 0; i < TYPE_IDS.length; i++) {
      const atkId = TYPE_IDS[i];
      const row = TYPE_CHART_BY_ID[atkId];
      let mult = 1;
      if (primaryId) {
        const idx = TYPE_IDS.indexOf(primaryId);
        if (idx >= 0) mult *= row[idx];
      }
      if (secondaryId && secondaryId !== primaryId) {
        const idx = TYPE_IDS.indexOf(secondaryId);
        if (idx >= 0) mult *= row[idx];
      }
      const name = TYPE_OPTIONS[i].nameZh;
      if (mult >= 2) defWeak.push({ name, mult });
      else if (mult > 0 && mult < 1) defResist.push({ name, mult });
      else if (mult === 0) defImmune.push({ name, mult });
    }

    return {
      offSuper4: offSuper.filter((x) => x.mult === 4),
      offSuper2: offSuper.filter((x) => x.mult === 2),
      offResist,
      offImmune,
      defWeak4: defWeak.filter((x) => x.mult === 4),
      defWeak2: defWeak.filter((x) => x.mult === 2),
      defResistQuarter: defResist.filter((x) => x.mult === 0.25),
      defResistHalf: defResist.filter((x) => x.mult === 0.5),
      defImmune,
    };
  }, [primaryType, secondaryType]);

  if (!primaryType) return null;

  return (
    <div className="type-coverage-summary">
      <h4 className="ov-heading">属性克制</h4>
      <div className="tcs-grid">
        <div className="tcs-row">
          <span className="tcs-row-label">进攻端</span>
          <div className="tcs-groups">
            {coverage.offSuper4.length > 0 && (
              <div className="tcs-group tcs-bg-super">
                <span className="tcs-group-label tcs-col-super">4×</span>
                <TypeChips items={coverage.offSuper4} />
              </div>
            )}
            {coverage.offSuper2.length > 0 && (
              <div className="tcs-group tcs-bg-super">
                <span className="tcs-group-label tcs-col-super">2×</span>
                <TypeChips items={coverage.offSuper2} />
              </div>
            )}
            {coverage.offResist.length > 0 && (
              <div className="tcs-group tcs-bg-resist">
                <span className="tcs-group-label tcs-col-resist">½×</span>
                <TypeChips items={coverage.offResist} />
              </div>
            )}
            {coverage.offImmune.length > 0 && (
              <div className="tcs-group tcs-bg-immune">
                <span className="tcs-group-label tcs-col-immune">0×</span>
                <TypeChips items={coverage.offImmune} />
              </div>
            )}
          </div>
        </div>

        <div className="tcs-row">
          <span className="tcs-row-label">防守端</span>
          <div className="tcs-groups">
            {coverage.defWeak4.length > 0 && (
              <div className="tcs-group tcs-bg-super">
                <span className="tcs-group-label tcs-col-super">4×</span>
                <TypeChips items={coverage.defWeak4} />
              </div>
            )}
            {coverage.defWeak2.length > 0 && (
              <div className="tcs-group tcs-bg-super">
                <span className="tcs-group-label tcs-col-super">2×</span>
                <TypeChips items={coverage.defWeak2} />
              </div>
            )}
            {coverage.defResistHalf.length > 0 && (
              <div className="tcs-group tcs-bg-resist">
                <span className="tcs-group-label tcs-col-resist">½×</span>
                <TypeChips items={coverage.defResistHalf} />
              </div>
            )}
            {coverage.defResistQuarter.length > 0 && (
              <div className="tcs-group tcs-bg-resist">
                <span className="tcs-group-label tcs-col-resist">¼×</span>
                <TypeChips items={coverage.defResistQuarter} />
              </div>
            )}
            {coverage.defImmune.length > 0 && (
              <div className="tcs-group tcs-bg-immune">
                <span className="tcs-group-label tcs-col-immune">0×</span>
                <TypeChips items={coverage.defImmune} />
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
