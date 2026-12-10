/**
 * 小程序端共享常量
 *
 * 属性颜色等多页面复用的常量集中在此，避免各页面重复定义导致不一致。
 */

/** 属性 → 背景色 */
export const TYPE_BG_COLORS = {
  '一般': '#A8A878', '火': '#F08030', '水': '#6890F0', '电': '#F8D030',
  '草': '#78C850', '冰': '#98D8D8', '格斗': '#C03028', '毒': '#A040A0',
  '地面': '#E0C068', '飞行': '#A890F0', '超能力': '#F85888', '虫': '#A8B820',
  '岩石': '#B8A038', '幽灵': '#705898', '龙': '#7038F8', '恶': '#705848',
  '钢': '#B8B8D0', '妖精': '#EE99AC',
}

/** 属性 → 渐变色对 [浅, 深] */
export const TYPE_GRADIENT_COLORS = {
  '一般': ['#A8A878', '#C8C8A0'], '火': ['#F08030', '#F4A060'],
  '水': ['#6890F0', '#88B0F8'], '电': ['#F8D030', '#FAE060'],
  '草': ['#78C850', '#A0D870'], '冰': ['#98D8D8', '#B8E8E8'],
  '格斗': ['#C03028', '#D05048'], '毒': ['#A040A0', '#C060C0'],
  '地面': ['#E0C068', '#E8D090'], '飞行': ['#A890F0', '#C0B0F8'],
  '超能力': ['#F85888', '#F880A0'], '虫': ['#A8B820', '#C0D040'],
  '岩石': ['#B8A038', '#D0B850'], '幽灵': ['#705898', '#9070B0'],
  '龙': ['#7038F8', '#9060FA'], '恶': ['#705848', '#907060'],
  '钢': ['#B8B8D0', '#D0D0E0'], '妖精': ['#EE99AC', '#F4B8C8'],
}

/** Champions 世代编号 */
export const CHAMPIONS_GENERATION = 99

/** 格式化世代展示名：99 → "Champions"，其余 → "第N世代" */
export function formatGenerationLabel(gen) {
  const n = Number(gen)
  if (!Number.isFinite(n) || n <= 0) return ''
  return n === CHAMPIONS_GENERATION ? 'Champions' : `第${n}世代`
}

/** 格式化引入世代展示名：99 → "Champions 引入"，其余 → "第N世代" */
export function formatIntroducedGeneration(gen) {
  const n = Number(gen)
  if (!Number.isFinite(n) || n <= 0) return ''
  return n === CHAMPIONS_GENERATION ? 'Champions 引入' : `第${n}世代`
}
