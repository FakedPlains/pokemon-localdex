import { formatIntroducedGeneration } from "../../utils/helpers.ts";
import { CatalogDetailSkeleton } from "../Skeleton.tsx";
import PokemonGrid from "../PokemonGrid.jsx";
import GenerationTimeline from "../GenerationTimeline.jsx";
import WikiLink from "../WikiLink.tsx";
import { typeIconSrc, categoryIconSrc } from "../../utils/iconPaths.js";
import { CATEGORY_COLORS } from "@pokemon-localdex/store-types/constants";

function TypeIconChip({ type }) {
  if (!type) return null;
  return (
    <span className={`type-chip type-${type} mv-icon-chip`}>
      <img className="mv-chip-icon" src={typeIconSrc(type)} alt="" />
      {type}
    </span>
  );
}

function CategoryChip({ category }) {
  if (!category) return <span>—</span>;
  const colors = CATEGORY_COLORS[category] || { bg: "#999999", text: "#EEEEEE" };
  return (
    <span className="mv-cat-chip" style={{ background: colors.bg, color: colors.text }}>
      <img className="mv-chip-icon" src={categoryIconSrc(category)} alt="" />
      {category}
    </span>
  );
}

const LEARN_METHOD_NAMES = {
  "升级": "升级",
  "招式机": "招式机",
  "遗传": "遗传",
  "教学": "教学",
  "level-up": "升级",
  "machine": "招式机",
  "egg": "遗传",
  "tutor": "教学",
};

function formatLearnMethods(methods) {
  if (!methods || methods.length === 0) return null;
  return methods.map((m) => LEARN_METHOD_NAMES[m] || m).join("/");
}

export default function MoveDetailContent({ detail, error, onRetry, moveId, pokemonExpanded, onTogglePokemon }) {
  if (error && !detail) {
    return (
      <div className="detail-error-state detail-error-state-compact" role="alert">
        <span className="detail-error-text">招式详情加载失败：{error}</span>
        {onRetry && (
          <button type="button" className="detail-retry-btn" onClick={onRetry}>
            重试
          </button>
        )}
      </div>
    );
  }
  if (!detail) return <CatalogDetailSkeleton variant="move" />;
  return (
    <>
      <div className="mv-detail-names">
        {detail.nameJa && <span className="shared-name-tag shared-name-ja">{detail.nameJa}</span>}
        {detail.nameEn && <span className="shared-name-tag shared-name-en">{detail.nameEn}</span>}
        {detail.introducedGeneration && (
          <span className="shared-name-tag shared-name-gen">{formatIntroducedGeneration(detail.introducedGeneration)}</span>
        )}
        <WikiLink url={detail.source?.url} title={detail.source?.title || "Wiki"} />
      </div>

      <div className="mv-detail-stats-grid">
        <div className="mv-detail-stat">
          <span className="mv-detail-stat-label">属性</span>
          <span className="mv-detail-stat-value">
            {detail.type ? <TypeIconChip type={detail.type} /> : "—"}
          </span>
        </div>
        <div className="mv-detail-stat">
          <span className="mv-detail-stat-label">分类</span>
          <span className="mv-detail-stat-value">
            <CategoryChip category={detail.category} />
          </span>
        </div>
        <div className="mv-detail-stat">
          <span className="mv-detail-stat-label">威力</span>
          <span className="mv-detail-stat-value">{detail.power ?? "—"}</span>
        </div>
        <div className="mv-detail-stat">
          <span className="mv-detail-stat-label">命中</span>
          <span className="mv-detail-stat-value">{detail.accuracy != null ? `${detail.accuracy}%` : "—"}</span>
        </div>
        <div className="mv-detail-stat">
          <span className="mv-detail-stat-label">PP</span>
          <span className="mv-detail-stat-value">{detail.pp ?? "—"}</span>
        </div>
      </div>

      <div className="shared-detail-effect">
        <div className="shared-detail-effect-title">招式效果</div>
        <div className="shared-detail-effect-text">
          {detail.effectDetail || detail.description || "暂无详细说明"}
        </div>
      </div>

      <GenerationTimeline generations={detail.generations} />

      <div className="shared-pokemon-section">
        <button
          className={`shared-pokemon-toggle${pokemonExpanded ? " shared-pokemon-toggle-open" : ""}`}
          onClick={() => onTogglePokemon(moveId)}
        >
          <span className="shared-pokemon-section-title">能学习该招式的宝可梦</span>
          <span className={`shared-pokemon-toggle-arrow${pokemonExpanded ? " shared-pokemon-toggle-arrow-open" : ""}`}>▾</span>
        </button>
        {pokemonExpanded && (
          <div className="shared-pokemon-content">
            <PokemonGrid
              apiPath={`/moves/${moveId}/pokemon`}
              emptyText="暂无能学习该招式的宝可梦数据"
              labelFn={(p) => formatLearnMethods(p.learnMethods)}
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
