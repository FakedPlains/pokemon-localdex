/**
 * 图鉴列表与详情的形态辅助工具
 *
 * 供 PokedexCardList / PokedexTableList / DrawerContent / PokedexPage 等组件共用，
 * 避免形态名与形态道具匹配规则调整时多处改漏。
 */

export interface FormItemRef {
  id?: string | number | null;
  nameZh?: string | null;
}

export interface FormWithRequiredItem {
  id: number;
  formType?: string | null;
  nameZh?: string | null;
  displayNameZh?: string | null;
  isDefault?: boolean;
  sortOrder?: number;
  requiredItem?: FormItemRef | null;
}

/** 从完整形态名中提取括号内的短名称，如 "洛托姆(清洗洛托姆)" → "清洗洛托姆" */
export function getShortFormName(formName: string): string {
  const match = formName.match(/[（(](.+?)[）)]/);
  return match ? match[1] : formName;
}

function formTypeKey(form: FormWithRequiredItem | null | undefined): string {
  return (form?.formType || "").trim().toLowerCase();
}

function formVariantLabel(form: FormWithRequiredItem | null | undefined): string {
  const raw = (form?.displayNameZh || form?.nameZh || "").trim();
  if (!raw) return "";
  const match = raw.match(/[（(](.+?)[）)]/);
  return match ? match[1].trim() : raw;
}

/**
 * Pick the best candidate form when multiple forms share the same held item
 * (e.g. Tatsugiri Curly/Droopy/Stretchy -> Curly-Mega/Droopy-Mega/Stretchy-Mega,
 *  Magearna Default/Original -> Mega/Original-Mega, Meowstic Male/Female -> Mega/F-Mega).
 */
function pickCandidateForSourceForm<T extends FormWithRequiredItem>(
  candidates: readonly T[],
  sourceForm: FormWithRequiredItem | null | undefined,
): T {
  if (candidates.length === 1) return candidates[0];

  const srcType = formTypeKey(sourceForm);
  const isSourceDefault = !sourceForm || Boolean(sourceForm.isDefault) || srcType === "" || srcType === "default";

  if (isSourceDefault) {
    // 1. Prefer canonical "mega" (e.g. Magearna default -> mega, skipping original-mega)
    const exactMega = candidates.find((c) => formTypeKey(c) === "mega");
    if (exactMega) return exactMega;

    // 2. For multi-posture species whose default form is a named posture (e.g. Tatsugiri Curly -> curly-mega)
    const curlyMega = candidates.find(
      (c) => formTypeKey(c) === "curly-mega" || (c.nameZh || "").includes("上弓姿势"),
    );
    if (curlyMega) return curlyMega;

    return [...candidates].sort((a, b) => (a.sortOrder ?? 9999) - (b.sortOrder ?? 9999))[0];
  }

  // Non-default source form (e.g. droopy, stretchy, original, female, eternal):
  // 1. Exact "<srcType>-mega" or prefix "<srcType>-"
  const byExactPrefix = candidates.find((c) => {
    const ct = formTypeKey(c);
    return ct === `${srcType}-mega` || ct.startsWith(`${srcType}-`);
  });
  if (byExactPrefix) return byExactPrefix;

  // 2. Alias match for gender-keyed formType ("female" <-> "f-mega")
  if (srcType === "female") {
    const byFemale = candidates.find((c) => {
      const ct = formTypeKey(c);
      return ct === "f-mega" || ct.startsWith("f-") || ct.includes("female");
    });
    if (byFemale) return byFemale;
  }

  // 3. Parenthesized Chinese variant name match (e.g. "下垂姿势" in "超级米立龙（下垂姿势）")
  const srcVariant = formVariantLabel(sourceForm);
  if (srcVariant) {
    const byZhVariant = candidates.find((c) => {
      const candLabel = `${c.displayNameZh || ""} ${c.nameZh || ""}`;
      return candLabel.includes(srcVariant);
    });
    if (byZhVariant) return byZhVariant;
  }

  return candidates[0];
}

/**
 * Resolve a non-default item-bound form whose `requiredItem` matches the #1 held item in usage data
 * (covers Mega Stones, Primal Orbs, Rusted Sword/Shield, Ogerpon Masks, Griseous Core, etc.).
 *
 * Works for BOTH default forms AND non-default base forms (e.g. Eternal Flower Floette -> Mega Floette,
 * Tatsugiri Droopy/Stretchy -> Mega Tatsugiri Droopy/Stretchy, Original Color Magearna -> Mega Magearna).
 * Returns null if `currentForm` itself is already an item-bound form.
 */
export function findFormByTopItem<T extends FormWithRequiredItem>(
  forms: readonly T[] | null | undefined,
  topItem: FormItemRef | null | undefined,
  currentForm?: FormWithRequiredItem | null,
): T | null {
  if (!forms || forms.length === 0 || !topItem) return null;
  // Already viewing an item-bound form (e.g. Mega Charizard X): never override
  if (currentForm?.requiredItem) return null;

  const topId = topItem.id != null && String(topItem.id).trim() !== "" ? String(topItem.id).trim() : "";
  const topName = (topItem.nameZh || "").trim();
  if (!topId && !topName) return null;

  const candidatesById: T[] = [];
  if (topId) {
    for (const form of forms) {
      if (form.isDefault || form.id === currentForm?.id || !form.requiredItem) continue;
      const reqId = form.requiredItem.id != null ? String(form.requiredItem.id).trim() : "";
      if (reqId && reqId === topId) candidatesById.push(form);
    }
  }
  if (candidatesById.length > 0) {
    return pickCandidateForSourceForm(candidatesById, currentForm);
  }

  const candidatesByName: T[] = [];
  if (topName) {
    for (const form of forms) {
      if (form.isDefault || form.id === currentForm?.id || !form.requiredItem) continue;
      const reqName = (form.requiredItem.nameZh || "").trim();
      if (reqName && reqName === topName) candidatesByName.push(form);
    }
  }
  if (candidatesByName.length > 0) {
    return pickCandidateForSourceForm(candidatesByName, currentForm);
  }

  return null;
}
