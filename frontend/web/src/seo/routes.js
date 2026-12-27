export const SITE_ORIGIN = "https://pokechampdex.win";
export const SITE_NAME = "PokeChampDex";
export const SITE_OG_IMAGE = `${SITE_ORIGIN}/assets/site-icon.png`;

export const HOME_SEO = {
  key: "home",
  path: "/",
  label: "首页",
  title: "PokeChampDex - 宝可梦全世代图鉴、Champions使用率、伤害计算器与队伍联防",
  description:
    "PokeChampDex 是免费纯中文宝可梦对战排位助手，提供全世代图鉴、Champions 每日使用率排行、TOP10 攻防速算、全世代伤害计算器、18属性联防热力表与 Showdown 一键导入导出，免登录打开即用。",
  keywords:
    "宝可梦图鉴,宝可梦伤害计算器,宝可梦排位,宝可梦Champions,使用率排行,属性联防,VGC,Showdown中文,PokeChampDex",
  ogTitle: "PokeChampDex - 免费中文宝可梦排位与对战助手",
  ogDescription:
    "全世代图鉴、Champions 每日使用率、TOP10 攻防速算、伤害计算器与 18 属性联防热力表。",
  noscriptHeading: "PokeChampDex — 免费中文宝可梦全世代图鉴与排位对战助手",
  noscriptSummary:
    "PokeChampDex 提供全世代宝可梦图鉴（含形态与世代种族值/属性/特性差异）、Champions 排位单双打每日使用率与跨赛季排名趋势、TOP10 主流对手攻防速算、全世代伤害计算器、18 属性联防热力表以及 Showdown / Pokepaste 一键导入导出。",
  priority: "1.0",
  changefreq: "daily",
};

export const SEO_ROUTES = [
  {
    key: "pokedex",
    path: "/pokedex",
    label: "图鉴",
    title: "宝可梦全世代图鉴与 Champions 使用率排行 - PokeChampDex",
    description:
      "查询全世代宝可梦种族值、属性、特性、招式表、进化链与 Champions 赛季单双打每日使用率排行，支持形态切换、EV/SP 能力值计算与 TOP10 攻防速算。",
    keywords:
      "宝可梦图鉴,全世代图鉴,宝可梦种族值,宝可梦Champions,使用率排行,宝可梦配招,PokeChampDex",
    ogTitle: "宝可梦全世代图鉴与 Champions 使用率排行 - PokeChampDex",
    ogDescription:
      "全世代形态种族值、属性、特性、可学招式与 Champions 排位单双打使用率排行。",
    noscriptHeading: "宝可梦全世代图鉴与 Champions 使用率排行",
    noscriptSummary:
      "覆盖全世代宝可梦及其 Mega、地区形态、太晶与异形态资料，集成 Champions 赛季单双打使用率排行、主流配置预设、跨赛季排名趋势及页内能力值与 TOP10 攻防速算。",
    priority: "0.9",
    changefreq: "daily",
  },
  {
    key: "damage",
    path: "/damage",
    label: "伤害计算器",
    title: "宝可梦全世代伤害计算器（支持 Champions SP 与双打） - PokeChampDex",
    description:
      "免费纯中文宝可梦伤害计算器，支持 Gen 1–9 经典努力值与 Champions SP 分配自动互转、单双打分伤、太晶化、天气场地、双墙及 16 档乱数 KO 概率精确计算。",
    keywords:
      "宝可梦伤害计算器,伤害计算,Champions SP,VGC双打计算器,太晶化伤害,确一概率,PokeChampDex",
    ogTitle: "宝可梦全世代伤害计算器 - PokeChampDex",
    ogDescription:
      "支持经典 EV 与 Champions SP 自动互转、单双打分伤、太晶化、天气场地与 16 档乱数 KO 概率。",
    noscriptHeading: "宝可梦全世代伤害计算器",
    noscriptSummary:
      "支持第 1 至第 9 世代与 Champions（SP 模式）精确伤害计算，内置单双打规则、性格、努力值/SP 互转、太晶化、天气、场地、双墙、能力变化及 16 档乱数击杀概率分析。",
    priority: "0.9",
    changefreq: "weekly",
  },
  {
    key: "teams",
    path: "/teams",
    label: "队伍构筑",
    title: "宝可梦队伍构筑、18属性联防热力表与 Showdown 导入导出 - PokeChampDex",
    description:
      "可视化宝可梦 6 槽队伍工作台与本地盒子管理，实时计算 18 属性联防热力表、全队打击面、速度轴对比与 Champions 规则合规校验，支持 Showdown / Pokepaste 一键导入导出与分享长图。",
    keywords:
      "宝可梦队伍构筑,属性联防表,18属性联防,Showdown中文,Pokepaste导出,宝可梦配队,PokeChampDex",
    ogTitle: "宝可梦队伍构筑与 18 属性联防分析 - PokeChampDex",
    ogDescription:
      "6 槽队伍工作台、18 属性联防热力表、速度轴对比、赛制合规检查与 Showdown 导入导出。",
    noscriptHeading: "宝可梦队伍构筑与 18 属性联防分析",
    noscriptSummary:
      "在浏览器本地管理宝可梦盒子与多套 6 人队伍，实时查看全队 18 属性弱点/抗性联防热力表、打击面覆盖、速度线分布与赛制合规校验，支持 Showdown 文本互转与生成队伍分享图。",
    priority: "0.9",
    changefreq: "weekly",
  },
  {
    key: "moves",
    path: "/moves",
    label: "招式图鉴",
    title: "宝可梦招式图鉴 - 全世代威力命中效果与可学宝可梦查询 - PokeChampDex",
    description:
      "中文宝可梦全世代招式图鉴，按属性、物理/特殊/变化分类与世代筛选，查看招式威力、命中率、PP、历代效果差异及可学习该招式的宝可梦列表。",
    keywords:
      "宝可梦招式图鉴,招式查询,招式威力命中,可学宝可梦,全世代招式,PokeChampDex",
    ogTitle: "宝可梦全世代招式图鉴 - PokeChampDex",
    ogDescription:
      "按属性、分类与世代查询全世代招式威力、命中、PP、效果及可学宝可梦反查。",
    noscriptHeading: "宝可梦全世代招式图鉴",
    noscriptSummary:
      "收录全世代宝可梦招式的属性、分类、威力、命中、PP、世代效果差异说明，并支持按招式反查可学习该招式的宝可梦。",
    priority: "0.8",
    changefreq: "weekly",
  },
  {
    key: "abilities",
    path: "/abilities",
    label: "特性图鉴",
    title: "宝可梦特性图鉴 - 特性效果说明与拥有宝可梦形态反查 - PokeChampDex",
    description:
      "中文宝可梦全世代特性图鉴，快速检索特性对战效果与历代描述变化，支持反查拥有该普通特性或隐藏特性的所有宝可梦及其异形态。",
    keywords:
      "宝可梦特性图鉴,特性查询,隐藏特性,梦特查询,宝可梦形态反查,PokeChampDex",
    ogTitle: "宝可梦全世代特性图鉴 - PokeChampDex",
    ogDescription:
      "查询全世代宝可梦特性效果说明与历代变化，支持形态级普通特性与隐藏特性反查。",
    noscriptHeading: "宝可梦全世代特性图鉴",
    noscriptSummary:
      "提供全世代宝可梦特性中英文名称、对战效果与世代文本差异查询，支持按特性精确反查对应宝可梦及特殊形态。",
    priority: "0.8",
    changefreq: "weekly",
  },
  {
    key: "items",
    path: "/items",
    label: "道具图鉴",
    title: "宝可梦道具图鉴 - 对战携带道具效果与世代变更查询 - PokeChampDex",
    description:
      "中文宝可梦对战道具与树果图鉴，涵盖 Mega 进化石、气势披带、讲究系列、生命宝珠等携带道具的详细效果与世代变更记录。",
    keywords:
      "宝可梦道具图鉴,对战道具,携带道具,树果效果,Mega进化石,PokeChampDex",
    ogTitle: "宝可梦对战道具图鉴 - PokeChampDex",
    ogDescription:
      "查询全世代宝可梦携带道具、树果与 Mega 进化石效果及世代变更记录。",
    noscriptHeading: "宝可梦对战道具图鉴",
    noscriptSummary:
      "收录宝可梦对战常用携带道具、树果与专属道具的中文效果说明、图标及跨世代机制变更记录。",
    priority: "0.7",
    changefreq: "weekly",
  },
  {
    key: "field-effects",
    path: "/field-effects",
    label: "场地效果",
    title: "宝可梦场地效果图鉴 - 天气、场地、异常状态与场侧修正 - PokeChampDex",
    description:
      "汇总宝可梦对战天气、电气/青草/精神/薄雾场地、异常状态、顺风/双墙/撒菱等场侧及戏法空间等全场效果的触发来源与倍率修正。",
    keywords:
      "宝可梦场地效果,对战天气,电气场地,戏法空间,顺风,双墙,异常状态,PokeChampDex",
    ogTitle: "宝可梦场地效果与天气图鉴 - PokeChampDex",
    ogDescription:
      "天气、场地、异常状态、场侧与全场效果的触发招式/特性及数值修正一览。",
    noscriptHeading: "宝可梦场地效果图鉴",
    noscriptSummary:
      "按天气、场地、异常状态、场侧效果与全场效果分类展示宝可梦对战环境机制、持续回合、叠加层数与触发来源。",
    priority: "0.7",
    changefreq: "weekly",
  },
];

export const SEO_ROUTES_BY_KEY = Object.fromEntries(
  SEO_ROUTES.map((route) => [route.key, route]),
);

export function buildCanonicalUrl(path) {
  if (!path || path === "/") return `${SITE_ORIGIN}/`;
  const normalized = path.startsWith("/") ? path : `/${path}`;
  return `${SITE_ORIGIN}${normalized}`;
}

export function getSeoEntry(routeKey, isRoot = false) {
  if (isRoot) return HOME_SEO;
  return SEO_ROUTES_BY_KEY[routeKey] || SEO_ROUTES_BY_KEY.pokedex;
}
