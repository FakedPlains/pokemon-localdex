import { useEffect, useState } from "react";
import {
  NATURE_EFFECTS_BY_ID,
  STAT_KEYS,
  STAT_LABELS_BY_ID,
  STAT_LABELS_SHORT,
  natureNameToId,
} from "@pokemon-localdex/store-types/constants";
import type { PokemonUsageData, PokemonUsageItem } from "@pokemon-localdex/store-types";
import { formatUsagePercent } from "../../utils/usageLearnset.ts";
import ExternalImage from "../ExternalImage.tsx";

function getNatureHint(natureName: string): string {
  const id = natureNameToId(natureName);
  const eff = id ? NATURE_EFFECTS_BY_ID[id] : undefined;
  if (!eff) return "无修正";
  return `+${STAT_LABELS_BY_ID[eff.up]} -${STAT_LABELS_BY_ID[eff.down]}`;
}

function isSameSpread(
  current: Record<string, number> | undefined,
  target: { hp: number; atk: number; def: number; spa: number; spd: number; spe: number },
): boolean {
  if (!current) return false;
  return STAT_KEYS.every((k) => Number(current[k] || 0) === Number(target[k as keyof typeof target] || 0));
}

interface UsagePresetsSectionProps {
  resetKey: string;
  usageData: PokemonUsageData;
  activeItemName: string;
  activeNatureName?: string;
  statMode: "classic" | "champions";
  currentSps?: Record<string, number>;
  onSelectItem: (item: PokemonUsageItem) => void;
  onApplyNature: (natureName: string) => void;
  onApplySpread: (spread: { hp: number; atk: number; def: number; spa: number; spd: number; spe: number }) => void;
  onSelectPokemon?: (pokemonId: number, formId?: number) => void;
}

export default function UsagePresetsSection({
  resetKey,
  usageData,
  activeItemName,
  activeNatureName,
  statMode,
  currentSps,
  onSelectItem,
  onApplyNature,
  onApplySpread,
  onSelectPokemon,
}: UsagePresetsSectionProps) {
  const [showAllItems, setShowAllItems] = useState(false);
  const [showAllNatures, setShowAllNatures] = useState(false);
  const [showAllSpreads, setShowAllSpreads] = useState(false);
  const [showAllTeammates, setShowAllTeammates] = useState(false);

  useEffect(() => {
    setShowAllItems(false);
    setShowAllNatures(false);
    setShowAllSpreads(false);
    setShowAllTeammates(false);
  }, [resetKey]);

  const items = usageData.items || [];
  const natures = usageData.natures || [];
  const spreads = usageData.spreads || [];
  const teammates = usageData.teammates || [];

  if (items.length === 0 && natures.length === 0 && spreads.length === 0 && teammates.length === 0) {
    return null;
  }

  const visibleItems = showAllItems ? items : items.slice(0, 5);
  const visibleNatures = showAllNatures ? natures : natures.slice(0, 4);
  const visibleSpreads = showAllSpreads ? spreads : spreads.slice(0, 3);
  const visibleTeammates = showAllTeammates ? teammates : teammates.slice(0, 6);

  return (
    <div className="dex-usage-presets">
      {items.length > 0 && (
        <div className="dex-usage-block">
          <div className="dex-usage-block-head">
            <span className="dex-usage-inline-label">常用道具</span>
            {items.length > 5 && (
              <button type="button" className="dex-usage-more" onClick={() => setShowAllItems((v) => !v)}>
                {showAllItems ? "收起" : `展开全部 (${items.length})`}
              </button>
            )}
          </div>
          <div className="dex-usage-chip-row">
            {visibleItems.map((item) => {
              const isActive = activeItemName === item.nameZh;
              return (
                <div
                  key={`${item.id || item.nameZh}-${item.rank}`}
                  className={`dex-usage-pill${isActive ? " is-active" : ""}`}
                >
                  <button
                    type="button"
                    className="dex-usage-pill-main"
                    onClick={() => onSelectItem(item)}
                    title={isActive ? "当前已装备，点击取消" : "点击装配到当前配装"}
                  >
                    {item.imageUrl && <ExternalImage className="dex-usage-item-icon" src={item.imageUrl} alt="" />}
                    <span>{item.nameZh}</span>
                    <em>{formatUsagePercent(item.usage)}</em>
                  </button>
                  <a
                    className="dex-usage-pill-ext"
                    href={item.id ? `#/items?expand=${item.id}` : "#/items"}
                    title={`查看「${item.nameZh}」详情`}
                  >
                    ↗
                  </a>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {natures.length > 0 && (
        <div className="dex-usage-block">
          <div className="dex-usage-block-head">
            <span className="dex-usage-inline-label">常用性格</span>
            {natures.length > 4 && (
              <button type="button" className="dex-usage-more" onClick={() => setShowAllNatures((v) => !v)}>
                {showAllNatures ? "收起" : `展开全部 (${natures.length})`}
              </button>
            )}
          </div>
          <div className="dex-usage-chip-row">
            {visibleNatures.map((nat) => {
              const isActive = activeNatureName === nat.nameZh;
              return (
                <button
                  key={nat.natureId}
                  type="button"
                  className={`dex-usage-chip${isActive ? " is-active" : ""}`}
                  onClick={() => onApplyNature(nat.nameZh)}
                  title={`填入性格：${nat.nameZh}（${getNatureHint(nat.nameZh)}）`}
                >
                  <span className="dex-usage-chip-name">{nat.nameZh}</span>
                  <span className="dex-usage-chip-sub">{getNatureHint(nat.nameZh)}</span>
                  <em>{formatUsagePercent(nat.usage)}</em>
                </button>
              );
            })}
          </div>
        </div>
      )}

      {spreads.length > 0 && (
        <div className="dex-usage-block">
          <div className="dex-usage-block-head">
            <span className="dex-usage-inline-label">常用 SP 分配</span>
            {spreads.length > 3 && (
              <button type="button" className="dex-usage-more" onClick={() => setShowAllSpreads((v) => !v)}>
                {showAllSpreads ? "收起" : `展开全部 (${spreads.length})`}
              </button>
            )}
          </div>
          <div className="dex-usage-spread-list">
            {visibleSpreads.map((spread) => {
              const isActive = statMode === "champions" && isSameSpread(currentSps, spread);
              return (
                <button
                  key={spread.rank}
                  type="button"
                  className={`dex-usage-spread${isActive ? " is-active" : ""}`}
                  onClick={() => onApplySpread(spread)}
                  title="点击将此 SP 分配填入计算器"
                >
                  <span className="dex-usage-spread-stats">
                    {STAT_KEYS.map((key) => {
                      const val = Number(spread[key as keyof typeof spread] || 0);
                      return (
                        <span key={key} className={`dex-spread-cell${val > 0 ? " is-nonzero" : ""}`}>
                          <small>{STAT_LABELS_SHORT[key]}</small>
                          <b>{val}</b>
                        </span>
                      );
                    })}
                  </span>
                  <em className="dex-usage-spread-pct">{formatUsagePercent(spread.usage)}</em>
                </button>
              );
            })}
          </div>
        </div>
      )}

      {teammates.length > 0 && (
        <div className="dex-usage-block">
          <div className="dex-usage-block-head">
            <span className="dex-usage-inline-label">常见队友</span>
            {teammates.length > 6 && (
              <button type="button" className="dex-usage-more" onClick={() => setShowAllTeammates((v) => !v)}>
                {showAllTeammates ? "收起" : `展开全部 (${teammates.length})`}
              </button>
            )}
          </div>
          <div className="dex-usage-chip-row">
            {visibleTeammates.map((tm) => (
              <a
                key={`${tm.pokemonId}-${tm.formId || "d"}-${tm.rank}`}
                className="dex-teammate-chip"
                href={tm.pokemonId ? `#/pokemon?id=${tm.pokemonId}${tm.formId ? `&formId=${tm.formId}` : ""}` : "#/pokedex"}
                onClick={(e) => {
                  if (tm.pokemonId && onSelectPokemon) {
                    e.preventDefault();
                    onSelectPokemon(tm.pokemonId, tm.formId ?? undefined);
                  }
                }}
                title={`#${tm.rank} ${tm.nameZh}（点击查看详情）`}
              >
                <span className="dex-teammate-chip-rank">#{tm.rank}</span>
                <ExternalImage className="dex-teammate-chip-sprite" src={tm.iconUrl} alt="" />
                <span className="dex-teammate-chip-name">{tm.nameZh}</span>
              </a>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
