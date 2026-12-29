import { formatIntroducedGeneration } from "../../utils/helpers.js";
import { CatalogDetailSkeleton } from "../Skeleton.tsx";
import PokemonGrid from "../PokemonGrid.jsx";
import GenerationTimeline from "../GenerationTimeline.jsx";
import WikiLink from "../WikiLink.jsx";

export default function AbilityDetailContent({ detail, error, onRetry, abilityId, pokemonExpanded, onTogglePokemon }) {
  if (error && !detail) {
    return (
      <div className="detail-error-state detail-error-state-compact" role="alert">
        <span className="detail-error-text">特性详情加载失败：{error}</span>
        {onRetry && (
          <button type="button" className="detail-retry-btn" onClick={onRetry}>
            重试
          </button>
        )}
      </div>
    );
  }
  if (!detail) return <CatalogDetailSkeleton />;
  return (
    <>
      <div className="ab-detail-names">
        {detail.nameJa && <span className="shared-name-tag shared-name-ja">{detail.nameJa}</span>}
        {detail.nameEn && <span className="shared-name-tag shared-name-en">{detail.nameEn}</span>}
        {detail.introducedGeneration && (
          <span className="shared-name-tag shared-name-gen">{formatIntroducedGeneration(detail.introducedGeneration)}</span>
        )}
        <WikiLink url={detail.source?.url} title={detail.source?.title || "Wiki"} />
      </div>

      <div className="shared-detail-effect">
        <div className="shared-detail-effect-title">特性效果</div>
        <div className="shared-detail-effect-text">
          {detail.effectDetail || detail.description || "暂无详细说明"}
        </div>
      </div>

      <GenerationTimeline generations={detail.generations} />

      <div className="shared-pokemon-section">
        <button
          className={`shared-pokemon-toggle${pokemonExpanded ? " shared-pokemon-toggle-open" : ""}`}
          onClick={() => onTogglePokemon(abilityId)}
        >
          <span className="shared-pokemon-section-title">拥有该特性的宝可梦</span>
          <span className={`shared-pokemon-toggle-arrow${pokemonExpanded ? " shared-pokemon-toggle-arrow-open" : ""}`}>▾</span>
        </button>
        {pokemonExpanded && (
          <div className="shared-pokemon-content">
            <PokemonGrid
              apiPath={`/abilities/${abilityId}/pokemon`}
              emptyText="暂无拥有该特性的宝可梦数据"
              labelFn={(p) => p.isHidden ? "隐藏特性" : null}
            />
          </div>
        )}
      </div>

      {detail.source?.url && (
        <div className="shared-source">
          <a href={detail.source.url} target="_blank" rel="noopener noreferrer">
            来源：{detail.source.title || "52Poké Wiki"}
          </a>
        </div>
      )}
    </>
  );
}
