import { formatIntroducedGeneration } from "../../utils/helpers.ts";
import ExternalImage from "../ExternalImage.tsx";
import { CatalogDetailSkeleton } from "../Skeleton.tsx";
import GenerationTimeline from "../GenerationTimeline.jsx";
import WikiLink from "../WikiLink.tsx";

export default function ItemDetailContent({ detail, error, onRetry }) {
  if (error && !detail) {
    return (
      <div className="detail-error-state detail-error-state-compact" role="alert">
        <span className="detail-error-text">道具详情加载失败：{error}</span>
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
      {detail.imageUrl && (
        <div className="it-detail-image">
          <ExternalImage src={detail.imageUrl} alt={detail.nameZh} loading="eager" />
        </div>
      )}

      <div className="it-detail-names">
        {detail.nameJa && <span className="shared-name-tag shared-name-ja">{detail.nameJa}</span>}
        {detail.nameEn && <span className="shared-name-tag shared-name-en">{detail.nameEn}</span>}
        {detail.introducedGeneration && (
          <span className="shared-name-tag shared-name-gen">{formatIntroducedGeneration(detail.introducedGeneration)}</span>
        )}
        {detail.category && (
          <span className="shared-name-tag it-name-cat">{detail.category}</span>
        )}
        <WikiLink url={detail.source?.url} title={detail.source?.title || "Wiki"} />
      </div>

      <div className="shared-detail-effect">
        <div className="shared-detail-effect-title">效果说明</div>
        <div className="shared-detail-effect-text">
          {detail.effectSummary || "暂无说明"}
        </div>
      </div>

      {detail.effectDetail && (
        <div className="shared-detail-effect">
          <div className="shared-detail-effect-title">效果详情</div>
          <div className="shared-detail-effect-text">
            {detail.effectDetail}
          </div>
        </div>
      )}

      <GenerationTimeline generations={detail.generations} />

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
