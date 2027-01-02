import { formatIntroducedGeneration } from "../../utils/helpers.ts";
import { CatalogDetailSkeleton } from "../Skeleton.tsx";
import GenerationTimeline from "../GenerationTimeline.jsx";
import WikiLink from "../WikiLink.tsx";
import {
  FIELD_EFFECT_SOURCE_TYPE_LABELS,
  FIELD_EFFECT_TRIGGER_METHOD_LABELS,
  EFFECT_TYPE_LABELS,
  TRIGGER_LABELS,
  TARGET_LABELS,
  MODIFIER_TYPE_LABELS,
  BATTLE_STAT_LABELS,
} from "@pokemon-localdex/store-types/battle-effects";

export default function FieldEffectDetailContent({ detail, error, onRetry }) {
  if (error && !detail) {
    return (
      <div className="detail-error-state detail-error-state-compact" role="alert">
        <span className="detail-error-text">场地效果详情加载失败：{error}</span>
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
      <div className="fe-detail-names">
        {detail.nameJa && <span className="shared-name-tag shared-name-ja">{detail.nameJa}</span>}
        {detail.nameEn && <span className="shared-name-tag shared-name-en">{detail.nameEn}</span>}
        {detail.introducedGeneration && (
          <span className="shared-name-tag shared-name-gen">{formatIntroducedGeneration(detail.introducedGeneration)}</span>
        )}
        <WikiLink url={detail.source?.url} title={detail.source?.title || "Wiki"} />
      </div>

      {detail.description && (
        <div className="fe-detail-section">
          <div className="fe-detail-section-title">效果说明</div>
          <div className="fe-detail-description">{detail.description}</div>
        </div>
      )}

      {detail.sources && detail.sources.length > 0 && (
        <div className="fe-detail-section">
          <div className="fe-detail-section-title">触发来源</div>
          <div className="fe-sources-list">
            {detail.sources.map((src) => (
              <div key={src.id} className="fe-source-item">
                <span className="fe-source-type-badge" data-type={src.sourceType}>
                  {FIELD_EFFECT_SOURCE_TYPE_LABELS[src.sourceType] || "未知"}
                </span>
                <span className="fe-source-name">{src.sourceName || `#${src.sourceId}`}</span>
                <span className="fe-source-trigger">
                  {FIELD_EFFECT_TRIGGER_METHOD_LABELS[src.triggerMethod] || ""}
                </span>
                {src.probability != null && src.probability < 1 && (
                  <span className="fe-source-note">{Math.round(src.probability * 100)}%</span>
                )}
                {src.note && <span className="fe-source-note">{src.note}</span>}
              </div>
            ))}
          </div>
        </div>
      )}

      {detail.modifiers && detail.modifiers.length > 0 && (
        <div className="fe-detail-section">
          <div className="fe-detail-section-title">对战修正</div>
          <table className="fe-modifiers-table">
            <thead>
              <tr>
                <th>效果类型</th>
                <th>触发条件</th>
                <th>目标</th>
                <th>修正方式</th>
                <th>数值</th>
                <th>备注</th>
              </tr>
            </thead>
            <tbody>
              {detail.modifiers.map((mod) => (
                <tr key={mod.id}>
                  <td>{EFFECT_TYPE_LABELS[mod.effectType] || mod.effectType}</td>
                  <td>{TRIGGER_LABELS[mod.trigger] || mod.trigger}</td>
                  <td>{TARGET_LABELS[mod.target] || mod.target}</td>
                  <td>
                    {MODIFIER_TYPE_LABELS[mod.modifierType] || mod.modifierType}
                    {mod.affectedStat != null && ` (${BATTLE_STAT_LABELS[mod.affectedStat] || mod.affectedStat})`}
                  </td>
                  <td>{mod.modifierValue != null ? mod.modifierValue : "—"}</td>
                  <td>{mod.note || ""}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <GenerationTimeline generations={detail.generations} />
    </>
  );
}
