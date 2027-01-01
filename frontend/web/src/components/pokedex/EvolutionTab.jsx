import TypeChip from "../TypeChip.jsx";
import { EvolutionSkeleton } from "../Skeleton.tsx";
import ExternalImage from "../ExternalImage.tsx";

/**
 * 格式化进化条件为简短的展示文本。
 * 优先显示等级/道具等关键信息，condition 作为补充。
 */
function formatCondition(evo) {
  const parts = [];
  if (evo.level) parts.push(`Lv.${evo.level}`);
  if (evo.item) parts.push(evo.item);
  if (evo.condition && !parts.some((p) => evo.condition.includes(p))) {
    parts.push(evo.condition);
  }
  if (parts.length === 0 && evo.method) parts.push(evo.method);
  return parts.join(" ");
}

function isFormChangeStep(step) {
  return (
    step.method === "mega" ||
    step.method === "gigantamax" ||
    (step.fromPokemonId != null && Number(step.fromPokemonId) === Number(step.toPokemonId))
  );
}

/**
 * 基于有向边 `(fromPokemonId, fromFormId) -> (toPokemonId, toFormId)` 构建进化树：
 * - 修复 mega / gigantamax 步骤在库中 `stage = 0` 被误当成根节点的错乱问题；
 * - 为缺失 `stage = 0` 根记录的链自动补出初始形态根节点（如圆陆鲨、敲音猴、妙蛙种子）。
 */
function buildTree(chain, detail) {
  // 收集作为“跨物种目标”出现过的默认形态节点（toFormId 为空）
  const hasDefaultNode = new Set();
  for (const step of chain) {
    if (!step.toFormId) hasDefaultNode.add(Number(step.toPokemonId));
    if (step.fromPokemonId != null && !step.fromFormId) hasDefaultNode.add(Number(step.fromPokemonId));
  }

  const nodeKey = (pid, fid) => `${Number(pid)}:${fid ? Number(fid) : "default"}`;

  // 归一化每条边的起止节点键
  const normalized = chain.map((step, idx) => {
    const isSelfForm = isFormChangeStep(step);
    let fromKey = null;
    if (step.fromPokemonId != null) {
      // 超级进化/超极巨化携带的是默认形态 formId（如 570），需挂接到主链的 `${pid}:default` 节点下
      if (isSelfForm && hasDefaultNode.has(Number(step.fromPokemonId))) {
        fromKey = nodeKey(step.fromPokemonId, null);
      } else {
        fromKey = nodeKey(step.fromPokemonId, step.fromFormId);
      }
    }
    const toKey = nodeKey(step.toPokemonId, step.toFormId);
    return { step, idx, fromKey, toKey };
  });

  const incoming = new Set(normalized.filter((n) => n.fromKey).map((n) => n.toKey));
  const childrenByKey = new Map();
  for (const item of normalized) {
    if (!item.fromKey) continue;
    if (!childrenByKey.has(item.fromKey)) childrenByKey.set(item.fromKey, []);
    childrenByKey.get(item.fromKey).push(item);
  }

  // 构建根节点列表：优先取 `fromPokemonId == null` 的显式根，再补出没有入边的 `fromKey`
  const rootMap = new Map();
  for (const item of normalized) {
    if (!item.fromKey && !rootMap.has(item.toKey)) {
      rootMap.set(item.toKey, item.step);
    }
  }
  for (const item of normalized) {
    if (!item.fromKey) continue;
    if (incoming.has(item.fromKey) || rootMap.has(item.fromKey)) continue;

    const pid = Number(item.step.fromPokemonId);
    const fid = isFormChangeStep(item.step) && hasDefaultNode.has(pid)
      ? null
      : (item.step.fromFormId || null);

    // 优先使用接口返回的 fromImage/fromTypes/fromFormName；缺失且正好是当前查看宝可梦时再从 detail 兜底
    let toImage = item.step.fromImage || null;
    let toTypes = Array.isArray(item.step.fromTypes) ? item.step.fromTypes : [];
    let toFormName = item.step.fromFormName || null;
    if ((!toImage || toTypes.length === 0) && detail && Number(detail.id) === pid) {
      const form = fid
        ? (detail.forms || []).find((f) => Number(f.id) === Number(fid))
        : (detail.forms || []).find((f) => f.isDefault) || detail.forms?.[0];
      if (!toImage) {
        toImage = form?.images?.official || detail.images?.official || detail.image || null;
      }
      if (toTypes.length === 0) {
        toTypes = [form?.primaryType || detail.primaryType, form?.secondaryType || detail.secondaryType].filter(Boolean);
      }
      if (!toFormName && form && !form.isDefault) toFormName = form.displayNameZh || form.nameZh;
    }

    rootMap.set(item.fromKey, {
      toPokemonId: pid,
      toNameZh: item.step.fromNameZh || `#${pid}`,
      toFormId: fid,
      toFormName,
      toImage,
      toTypes,
      stage: 0,
    });
  }

  const visitedEdges = new Set();
  function expand(key, evo, ancestors) {
    const rawChildren = childrenByKey.get(key) || [];
    const children = [];
    for (const child of rawChildren) {
      if (visitedEdges.has(child.idx) || ancestors.has(child.toKey)) continue;
      visitedEdges.add(child.idx);
      const nextAnc = new Set(ancestors);
      nextAnc.add(child.toKey);
      children.push(expand(child.toKey, child.step, nextAnc));
    }
    return { evo, children };
  }

  const roots = [];
  for (const [key, evo] of rootMap.entries()) {
    roots.push(expand(key, evo, new Set([key])));
  }

  // 兜底：若存在孤立边未被任何根节点触达
  const uncovered = normalized.filter((item) => !visitedEdges.has(item.idx) && item.fromKey);
  if (uncovered.length > 0) {
    roots.push({
      evo: null,
      children: uncovered.map((item) => ({ evo: item.step, children: [] })),
    });
  }

  return roots;
}

/** 渲染单个宝可梦成员卡片 */
function EvoMember({ evo, detail, currentFormId, onSelectForm }) {
  const defaultFormId = (detail.forms || []).find((f) => f.isDefault)?.id ?? detail.forms?.[0]?.id ?? null;
  const targetFormId = evo.toFormId ? Number(evo.toFormId) : defaultFormId;
  const isSamePokemon = Number(evo.toPokemonId) === Number(detail.id);
  const isCurrent =
    isSamePokemon &&
    (evo.toFormId
      ? Number(evo.toFormId) === Number(currentFormId)
      : !currentFormId || Number(currentFormId) === Number(defaultFormId)
    );

  const href = !isCurrent && evo.toPokemonId
    ? `/pokemon?id=${evo.toPokemonId}${evo.toFormId ? `&formId=${evo.toFormId}` : ""}`
    : undefined;

  return (
    <a
      className={`evo-member${isCurrent ? " evo-member-current" : ""}`}
      href={href}
      onClick={(e) => {
        if (!isCurrent && isSamePokemon && onSelectForm && targetFormId != null) {
          e.preventDefault();
          onSelectForm(targetFormId);
        }
      }}
    >
      {evo.toImage?.url ? (
        <ExternalImage
          className="evo-member-img"
          src={evo.toImage.url}
          alt={evo.toImage.alt || evo.toNameZh}
          fallbackText={`#${String(evo.toPokemonId || "?").padStart(4, "0")}`}
          fallbackClassName="evo-member-placeholder"
        />
      ) : (
        <span className="evo-member-placeholder" aria-hidden="true">
          #{String(evo.toPokemonId || "?").padStart(4, "0")}
        </span>
      )}
      <span className="evo-member-name">
        {evo.toFormName || evo.toNameZh}
      </span>
      {evo.toTypes && evo.toTypes.length > 0 && (
        <div className="evo-member-types">
          {evo.toTypes.map((t) => (
            <TypeChip key={t} type={t} />
          ))}
        </div>
      )}
    </a>
  );
}

/**
 * 递归渲染树节点的子分支。
 * 共享前缀水平排列，分叉点后的多个子分支纵向堆叠。
 */
function TreeNode({ node, detail, isRoot, currentFormId, onSelectForm }) {
  const linear = [];
  let cur = node;
  while (cur.children.length === 1) {
    linear.push(cur.children[0]);
    cur = cur.children[0];
  }

  const forkChildren = cur.children;

  return (
    <div className="evo-tree-node">
      <div className="evo-tree-linear">
        {node.evo && (
          <div className="evo-branch-step">
            {!isRoot && (
              <div className="evo-arrow-cell">
                {formatCondition(node.evo) && (
                  <span className="evo-arrow-cond">{formatCondition(node.evo)}</span>
                )}
                <span className="evo-arrow-icon">→</span>
              </div>
            )}
            <EvoMember
              evo={node.evo}
              detail={detail}
              currentFormId={currentFormId}
              onSelectForm={onSelectForm}
            />
          </div>
        )}
        {linear.map((child, i) => {
          const cond = formatCondition(child.evo);
          return (
            <div key={`${child.evo.toPokemonId}-${child.evo.toFormId || "d"}-${i}`} className="evo-branch-step">
              <div className="evo-arrow-cell">
                {cond && <span className="evo-arrow-cond">{cond}</span>}
                <span className="evo-arrow-icon">→</span>
              </div>
              <EvoMember
                evo={child.evo}
                detail={detail}
                currentFormId={currentFormId}
                onSelectForm={onSelectForm}
              />
            </div>
          );
        })}

        {forkChildren.length > 1 && (
          <div className="evo-tree-fork">
            {forkChildren.map((child, i) => (
              <TreeNode
                key={`${child.evo.toPokemonId}-${child.evo.toFormId || "d"}-${i}`}
                node={child}
                detail={detail}
                isRoot={false}
                currentFormId={currentFormId}
                onSelectForm={onSelectForm}
              />
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

/* ─── Evolution Tab ─── */
export default function EvolutionTab({ detail, evolutionChain, loading, currentFormId, onSelectForm }) {
  if (loading) {
    return <EvolutionSkeleton delayMs={180} />;
  }

  if (!evolutionChain || evolutionChain.length === 0) {
    return (
      <div className="tab-evolution">
        <p className="muted">该宝可梦没有进化链数据。</p>
      </div>
    );
  }

  const roots = buildTree(evolutionChain, detail);

  return (
    <div className="tab-evolution">
      <div className="evo-branches">
        {roots.map((root, i) => (
          <TreeNode
            key={i}
            node={root}
            detail={detail}
            isRoot={true}
            currentFormId={currentFormId}
            onSelectForm={onSelectForm}
          />
        ))}
      </div>
    </div>
  );
}
