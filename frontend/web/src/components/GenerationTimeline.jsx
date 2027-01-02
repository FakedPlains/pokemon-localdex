import { CATEGORY_COLORS, TYPE_COLORS } from "@pokemon-localdex/store-types/constants";
import { categoryIconSrc, typeIconSrc } from "../utils/iconPaths.js";

function renderKVValue(pair) {
  if (pair.label === "属性" && TYPE_COLORS[pair.value]) {
    return (
      <span className={`type-chip type-${pair.value} shared-gen-kv-chip`}>
        <img className="shared-gen-kv-icon" src={typeIconSrc(pair.value)} alt="" />
        {pair.value}
      </span>
    );
  }
  if (pair.label === "分类" && CATEGORY_COLORS[pair.value]) {
    const colors = CATEGORY_COLORS[pair.value];
    return (
      <span
        className="shared-gen-kv-cat-chip"
        style={{ background: colors.bg, color: colors.text }}
      >
        <img className="shared-gen-kv-icon" src={categoryIconSrc(pair.value)} alt="" />
        {pair.value}
      </span>
    );
  }
  return pair.value;
}

function shouldShowBlockTitle(title, record) {
  if (!title) return false;
  const clean = title.trim();
  const verName = (record.gameVersionName || "").trim();
  if (!clean) return false;
  // Skip redundant title when it merely repeats the version badge already shown above.
  if (verName && clean === verName) return false;
  if (record.generation === 99 && (clean === "Champions" || clean === "Pokémon Champions")) {
    return false;
  }
  return true;
}

function cellToneClass(text) {
  if (text === "迅疾") return " shared-gen-cell-agile";
  if (text === "刚猛") return " shared-gen-cell-strong";
  return "";
}

function GenerationBlock({ block, record }) {
  if (!block || !block.type) return null;

  switch (block.type) {
    case "text":
      return block.text ? <p className="shared-gen-block-text">{block.text}</p> : null;

    case "list":
      if (!block.items?.length) return null;
      return (
        <ul className="shared-gen-block-list">
          {block.items.map((item, idx) => (
            <li key={idx}>{item}</li>
          ))}
        </ul>
      );

    case "kv": {
      const pairs = block.pairs || [];
      if (!pairs.length) return null;
      const compactPairs = pairs.filter((p) => !p.full);
      const fullPairs = pairs.filter((p) => p.full);
      return (
        <div className="shared-gen-kv-card">
          {shouldShowBlockTitle(block.title, record) && (
            <div className="shared-gen-block-title">{block.title}</div>
          )}
          {compactPairs.length > 0 && (
            <div className="shared-gen-kv-grid">
              {compactPairs.map((pair, idx) => (
                <div key={idx} className="shared-gen-kv-cell">
                  <span className="shared-gen-kv-label">{pair.label}</span>
                  <span className="shared-gen-kv-value">{renderKVValue(pair)}</span>
                </div>
              ))}
            </div>
          )}
          {fullPairs.map((pair, idx) => (
            <div key={idx} className="shared-gen-kv-full">
              <span className="shared-gen-kv-full-label">{pair.label}</span>
              <span className="shared-gen-kv-full-value">{pair.value}</span>
            </div>
          ))}
        </div>
      );
    }

    case "table": {
      const rows = block.rows || [];
      if (!rows.length) return null;
      return (
        <div className="shared-gen-table-card">
          {shouldShowBlockTitle(block.title, record) && (
            <div className="shared-gen-block-title">{block.title}</div>
          )}
          <div className="shared-gen-table-wrap">
            <table className="shared-gen-table">
              <tbody>
                {rows.map((row, rIdx) => (
                  <tr key={rIdx}>
                    {row.map((cell, cIdx) => {
                      const Tag = cell.isHeader ? "th" : "td";
                      const spanProps = {};
                      if (cell.colSpan > 1) spanProps.colSpan = cell.colSpan;
                      if (cell.rowSpan > 1) spanProps.rowSpan = cell.rowSpan;
                      return (
                        <Tag
                          key={cIdx}
                          className={`${cell.isHeader ? "shared-gen-th" : "shared-gen-td"}${cellToneClass(cell.text)}`}
                          {...spanProps}
                        >
                          {cell.text || "—"}
                        </Tag>
                      );
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      );
    }

    case "collapsible":
      if (!block.children?.length) return null;
      return (
        <details className="shared-gen-collapsible">
          <summary className="shared-gen-collapsible-summary">
            <span>{block.title || "调整历史"}</span>
            <span className="shared-gen-collapsible-arrow" aria-hidden="true">▾</span>
          </summary>
          <div className="shared-gen-collapsible-body">
            {block.children.map((child, idx) => (
              <GenerationBlock key={idx} block={child} record={record} />
            ))}
          </div>
        </details>
      );

    default:
      return null;
  }
}

/**
 * 世代变更时间线组件
 * 通用于招式页、特性页、道具页、场地效果页
 *
 * @param {Array} generations - 世代变更记录数组
 * @param {string} [title="世代变更"] - 标题文字
 */
export default function GenerationTimeline({ generations, title = "世代变更" }) {
  if (!generations?.length) return null;

  return (
    <div className="shared-gen-section">
      <div className="shared-gen-title">{title}</div>
      <div className="shared-gen-timeline">
        {generations.map((record, i) => {
          const blocks = record.structured?.blocks;
          const hasStructured = Array.isArray(blocks) && blocks.length > 0;
          return (
            <div
              key={i}
              className={`shared-gen-item${record.versionExclusive ? " shared-gen-exclusive" : ""}${hasStructured ? " shared-gen-item-structured" : ""}`}
            >
              <div className="shared-gen-badges">
                <div className="shared-gen-badge">
                  {record.generation === 99 ? "Champions" : `Gen ${record.generation}`}
                </div>
                {(record.gameVersionName || record.gameVersionCode) && (
                  <div className="shared-gen-version">{record.gameVersionName || record.gameVersionCode}</div>
                )}
                {record.versionExclusive && (
                  <div className="shared-gen-exclusive-tag">仅限</div>
                )}
              </div>
              {hasStructured ? (
                <div className="shared-gen-blocks">
                  {blocks.map((block, bIdx) => (
                    <GenerationBlock key={bIdx} block={block} record={record} />
                  ))}
                </div>
              ) : (
                <div className="shared-gen-text">{record.description}</div>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}
