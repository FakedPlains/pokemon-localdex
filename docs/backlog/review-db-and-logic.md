# 数据库设计与代码逻辑审查记录（结合宝可梦数据特点）

> **任务总览入口**：本文档中尚未完成的 P1/P2 行动项已统一编号纳入 [`INDEX.md`](./INDEX.md)（`BUG-01`~`BUG-05`、`DATA-01`、`DATA-03`~`DATA-05`、`ARCH-01`~`ARCH-03`）。
> 审查日期：2026-12-08  
> 审查范围：`backend/schema/schema.sql`、`backend/internal/{store,api,battle,crawler}`、`scripts/build-smogon-bundle.mjs`、`frontend/{shared-types,web}` 及当前 `data/sqlite/localdex.sqlite` 实库数据。

---

## 一、已验证的明确 Bug

### 1.1 性格修正表错误（Go 后端 + 前端共享常量双端同时错误）
- **位置**：
  - `backend/internal/store/store.go:77,79`（`natureDefs`）
  - `frontend/shared-types/src/constants.ts:157,159`（`NATURE_DEFS`）
- **问题**：
  - `17: 慢吞吞 (Mild)` 应为 `+特攻 / -防御`（`upStatId: 4, downStatId: 3`），当前写成了无修正（`0, 0` / 缺省）。
  - `19: 马虎 (Rash)` 应为 `+特攻 / -特防`（`upStatId: 4, downStatId: 5`），当前写成了 `+特攻 / -防御`（`4, 3`）。
- **影响**：前端能力值计算器选「慢吞吞 / 马虎」结果错误；Champions 使用率接口返回的性格 `Plus / Minus` 标签错误。

### 1.2 「双属性默认形态 → 单属性异形态」副属性回退污染
- **位置**：`frontend/web/src/utils/helpers.ts:308-309`
- **问题**：`secondaryType = selectedForm.secondaryType || detail.secondaryType`。当异形态本身为单属性（`secondaryType === ""`）而默认形态为双属性时，会把默认形态的副属性误回退叠加到异形态上。
- **实库受影响形态（5 个）**：
  - 伽勒尔呆呆兽（超能力）→ 误显示为「超能力 / 超能力」
  - 伽勒尔大葱鸭（格斗）→ 误显示为「格斗 / 飞行」
  - 伽勒尔太阳珊瑚（幽灵）→ 误显示为「幽灵 / 岩石」
  - 超级波士可多拉（钢）→ 误显示为「钢 / 岩石」
  - 超级烈咬陆鲨Z（龙）→ 误显示为「龙 / 地面」
- **修复思路**：仅当 `selectedForm.primaryType` 为空时整体回退 `detail.primaryType / detail.secondaryType`；若异形态已有主属性，副属性直接取 `selectedForm.secondaryType`。

### 1.3 `ShinyImage` 字段取错 `image_kind` 键，永远返回 `nil`
- **位置**：
  - `backend/internal/store/pokemon_list.go:386`（`ListPokemon`）
  - `backend/internal/store/pokemon_detail.go:401`（`buildBaseDetail`）
- **问题**：代码读取 `imgs["shiny"]`，但实库 `pokemon_form_images.image_kind` 只有 `official`、`shinyOfficial`、`sprite`、`shinySprite` 四种值，不存在 `"shiny"`。
- **修复思路**：改为 `imgs["shinyOfficial"]`（必要时 fallback `imgs["shinySprite"]`）。

### 1.4 `GetPokemonByAbility` 仅返回默认形态，异形态特性展示错误（已按方案 A 修复 `[x]`）
- **原位置**：`backend/internal/service/ability.go`（`GetPokemonByAbility`）与 `backend/internal/store/pokemon.go`（`ListFormAbilitiesByAbilityID`）
- **问题**：原先按 `PokemonID` 折叠并强制取默认形态的属性与立绘，且未过滤 `generation_end IS NULL`；导致亲子爱（超级袋兽）、始源之海（原始盖欧卡）、冲浪之尾（阿罗拉雷丘）、威吓（灵兽土地云/超级雷电兽/洗翠千针鱼）等异形态特性错误展示为普通形态或属性不匹配。
- **已实施策略（方案 A：排除超极巨 + 折叠纯外观重复形态）**：
  1. 查询当前有效世代的特性关联（`generation_end IS NULL`），同形态同时有普通与隐藏记录时以非隐藏优先；
  2. 排除 `form_category == "gigantamax"`（超极巨化与原形态对战特性/属性一致）；
  3. 若同物种默认形态也拥有该特性，则折叠 `form_category == "alternate"` 且 `isHidden` 及当前双属性与默认形态完全一致的纯外观/体型/性别差异形态（如四季鹿/萌芽鹿季节、南瓜精/南瓜怪人尺寸、怒鹦哥羽色、胖嘟嘟雌性、土龙节节三节形态等，实库减少 118 条重复卡片）；
  4. 其余非默认形态全部独立展示（含所有 Mega、原始回归、地区形态、太晶形态，以及属性或隐藏特性不同的 `alternate` 形态如洛托姆 6 形态、美洛耶塔舞步、飘浮泡泡、结草贵妇、花舞鸟、胡帕解放、奈克洛兹玛、灵兽三云等），返回 `formId` / `formType` / `formName` 及对应形态立绘；Web 与小程序端展示短形态名并支持点击直达对应形态。
- **备选策略记录（方案 B：全形态独立展示，仅过滤超极巨）**：
  - 规则：仅过滤 `form_category == "gigantamax"`，不对 `alternate` 形态做折叠，所有拥有该特性的形态（包括四季鹿 4 季节、南瓜精 4 尺寸、怒鹦哥 4 羽色等）全部作为独立卡片展示。
  - 取舍说明：规则最简单直观、零折叠特判（也避免少数同属性但种族值不同的 `alternate` 形态如强壮/灵巧等在同特性下被折叠），代价是列表里会出现 4 张同物种纯外观重复卡片；如后续希望按形态严格无损展开，只需移除 `GetPokemonByAbility` 中的 `alternate` 折叠判断即可切换至方案 B。

### 1.5 `GetPokemonLearnset` 分页翻页跳过形态回退逻辑
- **位置**：`backend/internal/store/learnset.go:177-179`
- **问题**：`isAppend := isPaginated && pagination.Offset > 0`，`if !isAppend` 才执行无自有招式时向默认形态回退的逻辑。若客户端对无自有招式的异形态（如 Mega 形态）沿用原 `formId` 请求 `offset > 0` 的下一页，会直接查该 `formId` 返回空列表。
- **修复思路**：翻页也应一致解析 `effectiveForm`（或要求并兜底处理 `formId` 回退）。

### 1.6 能力值计算未处理「脱壳忍者（HP 种族值 = 1）」特例
- **位置**：`frontend/web/src/utils/statCalcModel.ts:30-42`
- **问题**：宝可梦规则中脱壳忍者（`base === 1`）的 HP 在所有等级与模式（经典 / Champions）下恒为 `1`，当前套用通用公式在 Lv.50 会算出 `76`。

### 1.7 `ListMoves` / `ListAbilities` 的 `generation` 筛选语义错误
- **位置**：`backend/internal/store/catalog.go:28-55, 295-325`
- **问题**：按 `move_generation_records.generation` / `ability_generation_records.generation`（仅记录有世代文本差异的条目）过滤，而不是按 `introduced_generation` 过滤。实库中 Gen 1 有 165 个招式但 `?generation=1` 仅返回 22 条；Gen 3 有 76 个特性但 `?generation=3` 仅返回 20 条。

### 1.8 其他查询一致性缺陷
- **`GetPokemonCardPosition` 分支条件与 `ListPokemonCards` 不一致**（`pokemon_list.go:543` vs `777`）：列表仅在 `Sort == "usage" && ChampionsSeasonID != nil` 时走使用率模式，位置查询只要 `ChampionsSeasonID != nil` 就无条件走使用率模式，且忽略了 `Sort == "speed"`。
- **`ListPokemon` 与 `GetPokemonEvolution` 查询属性/特性传 `currentOnly = false`**（`pokemon_list.go:340,344`、`pokemon_detail.go:547`）：未来补齐历史世代属性/特性记录后会把历史记录和当前记录拼进同一切片。
- **`GetPokemonUsage` 细节问题**（`champions.go:63-66, 228-235`）：
  1. 未传 `formId` 时按 `pokemon_id` 查 `First()` 无 `ORDER BY`（多形态上榜宝可梦如洛托姆 6 形态、肯泰罗 4 形态结果不确定）；
  2. `teammateMap` 用单个 `map[int]` 混用 `PartnerFormID` / `PartnerPokemonID` / `Rank` 作为 key，不同 ID 空间可能冲突导致丢队友。

---

## 二、伤害计算链路专项复核（`@fakedplains/smogon-calc` 传参与包装层）

> 明确边界：**核心伤害公式由第三方包 `@fakedplains/smogon-calc`（通过 `scripts/build-smogon-bundle.mjs` 打包进 `backend/internal/battle/smogon_bundle.js`，由 `goja` 执行）完成**；以下逐项核实哪些已由第三方包正确处理、哪些是我们**传参层 / 包装层 / 展示拆解层**的真实问题。

### 2.1 确认无问题的部分（第三方包已按规范处理）
- **伤害本体计算**：包含天气/场地世代倍率差异（如 Gen 7 场地 1.5× vs Gen 8+ 1.3×）、暴击世代倍率（Gen 1–5 2.0× vs Gen 6+ 1.5×）、STAB/适应力/太晶加成、多段/连击/Z招式/极巨化、脱壳忍者 HP=1、Champions 模式（`generation = 0` + SP 传参）等，均由 `@fakedplains/smogon-calc` 正确计算。
- **编号招式英文名兼容性**：实库全部 902 个主系列编号招式 `moves.name_en` 在 Gen 9 下均能被 `smogon_bundle.js` 正常识别（0 错误）。

### 2.2 已实测证实的「我方传参层」Bug（直接影响第三方包计算结果）
1. **星晶太晶 `"星晶"` 未映射为 `"Stellar"`（严重）**
   - **位置**：`backend/internal/battle/constants.go:19-38`（`typeZhToEn` 缺少 `"星晶": "Stellar"`；`typeEnToZh` 有反向映射）、`frontend/web/src/components/damage/damageConstants.ts:26`（前端传 `"星晶"`）。
   - **实测后果**：
     - 攻击方 `teraType: "星晶"` + `isStellarFirstUse: true`：星晶首次 2.0× 加成失效（皮卡丘十万伏特对水箭龟算出 `60-72`，正确传 `"Stellar"` 应为 `80-96`）。
     - 防守方 `teraType: "星晶"`：**直接计算崩溃返回 `min: null, max: null`**（正确传 `"Stellar"` 为 `85-102`）。
2. **`weatherKeyToEn["hail"]` 误映射为 `"Snow"`（影响 Gen 3–8 冰系防御）**
   - **位置**：`backend/internal/battle/constants.go:94`（且 `weatherEnToZh` 缺少 `"Hail": "冰雹"`）。
   - **实测后果**：前端已按世代区分 Gen 3–8 传 `"hail"`、Gen 9+ 传 `"snow"`（`damageConstants.ts:53-54`），但后端把 `"hail"` 转成了 `"Snow"`。实测 Gen 8 怪力近身战 vs 拉普拉斯：传 `"Hail"` 为 `204-242`（正确），传 `"Snow"` 被 `smogon-calc` 套用了 Gen 9 的雪天冰系物防 ×1.5，错算成 `134-162`。
3. **部分异形态 `pokemon_forms.name_en` 与默认形态相同，导致传给 `smogon-calc` 的是错误形态**
   - **实测命中 3 个对战数值不同的形态**：
     - `爱管侍(雌性的样子)`：DB 存 `"Indeedee"`，应为 `"Indeedee-F"`（实测伤害 16–21 vs 16–19）
     - `飘香豚(雌性的样子)`：DB 存 `"Oinkologne"`，应为 `"Oinkologne-F"`（实测伤害 24–28 vs 22–27）
     - `小陨星(核心)` 与默认形态（流星形态）：DB 均存 `"Minior"`，流星形态应为 `"Minior-Meteor"`、核心形态为 `"Minior"`（实测伤害 11–13 vs 16–19）
4. **`Move.Overrides.Category` 未做中文→英文映射**
   - **位置**：`backend/internal/battle/engine.go:317-319`（直接透传，若传入 `"物理"/"特殊"/"变化"`，`smogon-calc` 仅识别 `"Physical"/"Special"/"Status"`）。
5. **Champions 模式（`generation = 0`）下 `smogon_bundle.js` 版本落后于当前 DB Champions 可用池**
   - 实测 `champions_regulation_pokemon` 377 个去重形态中，有 **105 个**（主要是后续赛季新增的 Z-A 新 Mega 如超级雷丘X/Y、超级烈咬陆鲨Z、超级巨金怪，以及部分 M-B/M-C 宝可梦）在当前打包的 `smogon_bundle.js` 的 `gen = 0` 图鉴中未收录，选择后会直接报错无法计算。后续需随 `@fakedplains/smogon-calc` 更新重新执行 `make build-smogon-bundle`。

### 2.3 已实测证实的「我方包装层 / Breakdown 展示拆解」Bug（不影响数值结果，但展示错误）
1. **包装脚本 `scripts/build-smogon-bundle.mjs:80-95` 自行查基础属性表算 `typeEffectiveness`**
   - 与 `smogon-calc` 内部真实克制逻辑脱节：
     - **冷冻干燥 vs 水箭龟（水）**：伤害按 ×2 算出 `66-78`，但包装层返回 `typeEffectiveness: 0.5`（前端显示「效果不佳 ×0.5」）。
     - **地震 vs 清洗洛托姆（飘浮）**：伤害为 `0-0`，但包装层返回 `typeEffectiveness: 2`（前端显示「效果拔群 ×2」）。
     - 同样影响飞身重压、千箭齐发、胆量/心眼无视免疫、太晶壳等特例。
2. **`pushModifierFactor` 防守方增减伤方向反转**
   - **位置**：`backend/internal/battle/engine.go:464-476`
   - **问题**：对 `side == "defender"` 统一用 `mod.Value > 1 ? "reduce" : "boost"`，仅对能力值倍率（如毛皮大衣防御 ×2）成立，对**受伤倍率**（如厚脂肪/多重鳞片/冰鳞粉 `effect_type=202, value=0.5`、过滤/坚硬岩石 `effect_type=203, value=0.75`）完全相反，把减伤标成了 `"boost"`，把毛茸茸火弱点 `2.0` 标成了 `"reduce"`。
3. **`GetDamageModifier` 查询过于粗粒度**
   - **位置**：`backend/internal/store/battle_lookup.go:120-135`
   - **问题**：(a) `generation == 0`（Champions）时跳过世代过滤，可能命中历史世代行；(b) 未按招式属性/分类/标签过滤直接 `First()`，多效果特性（如毛茸茸同时有接触 ×0.5 与火 ×2）会取错倍率。
4. **`buildBreakdown` 硬编码倍率与缺漏项**
   - **位置**：`backend/internal/battle/engine.go:509-683`、`backend/internal/battle/constants.go:3-15`
   - **问题**：STAB 写死 `×1.5`（忽略适应力/同属性太晶 2.0×）、场地写死 `×1.3`（忽略 Gen 7 为 1.5×）、暴击写死 `×1.5`（忽略 Gen 1–5 为 2.0× 与狙击手 2.25×）；仅展示 `AttackerTera`，未展示 `DefenderTera`；前端 `damageCalculation.ts:159-160` 用原始招式属性覆盖而非使用后端返回的实际 `moveType`（气象球/太晶爆发/皮肤特性变属性时不准）。
5. **Goja VM 池异常安全与执行中断**
   - **位置**：`backend/internal/battle/engine.go:372-386`
   - **问题**：`defer vmPool.Put(inst)` 在 `inst.calc` 抛错/panic 时仍将可能污染的 VM 放回池中；且未监听 `ctx.Done()` 调用 `rt.Interrupt` 做超时保护。

---

## 三、结合宝可梦数据特点的数据库设计优化

### 3.1 「形态优先」模型尚未下沉彻底的字段
1. **身高 / 体重（`height_m`、`weight_kg`）应支持形态级**：体重直接影响打草结、踢倒、重磅冲撞、高温重压威力，大量地区形态/Mega/起源形态体重与默认形态差异极大（如阿罗拉椰蛋树 415.6kg vs 120kg、超级巨金怪 942.9kg vs 550kg）。
2. **形态初登场世代（`pokemon_forms.introduced_generation`）**：地区形态、Mega 形态、Z-A 新形态与物种主表 `introduced_generation` 不同，补齐后可准确支撑按世代过滤与判断形态合法性。
3. **补齐 92 个缺失 `pokemon_form_stats` 的异形态**：
   - 实库目前有 92 个形态无种族值记录（50 alternate + 33 gigantamax + 6 alola + 1 galar + 2 paldea），其中包含**种族值与默认形态明显不同的重要对战形态**：
     - 洛托姆（加热 / 清洗 / 结冰 / 旋转 4 个形态缺失，仅切割洛托姆有记录；实际 520 vs 默认 440）
     - 肯泰罗（帕底亚火炽种 / 水澜种缺失，回退到了关都肯泰罗的错误种族值）
     - 甲贺忍蛙（牵绊变身甲贺忍蛙缺失，实际 640 vs 默认 530）

### 3.2 `evolution_chains` 存在家族重复与分支/Mega 断链
- **现状**：实库 1,414 行对应 854 个 `chain_id`（同家族每只宝可梦各写了一份）；`GenerateFormChangeChains` 把 Mega/Gmax 单独挂在各物种自身的 `chain_id` 下，导致分支进化家族断链（例如拉鲁拉丝 `280`/奇鲁莉安 `281` 缺 Mega 沙奈朵与 Mega 艾路雷朵，沙奈朵 `282` 缺艾路雷朵，艾路雷朵 `475` 仅剩自己 Mega）。
- **建议**：
  - 同进化家族统一归属到**单一规范 `chain_id`**（如基础形态 `pokemon_id` 或独立主表），建立唯一约束去重；
  - 形态变化（Mega / 超极巨化 / 原始回归 / 合体）不再以 `stage = 0, sort_order = 900+i` 魔数混写入 `evolution_chains`，改为查询时从链上物种的 `pokemon_forms` 动态组装。

### 3.3 跨世代演变与招式对战元数据缺口
- **`pokemon_form_types` 与 `pokemon_form_abilities` 跨世代记录目前为空**：实库 `type_gen_variants = 0`、`ability_gen_variants = 0`（`upsert_pokemon.go:347` 写死 `generation_start = NULL, generation_end = NULL`），导致皮可西（一般→妖精）、小磁怪（电→电/钢）、耿鬼（飘浮→咒术之躯）等经典历史变化未入库。
- **招式缺失关键对战元数据**：`moves` 表缺少 `priority`（先制度）、`target`（攻击范围，影响双打 0.75× 分摊）、`crit_rate` 等字段；`move_generation_records` 仅存描述文本，未记录威力/命中/PP/属性/分类的世代数值变化。
- **`ability_generation_records` / `item_generation_records` 唯一约束**：`UNIQUE(entity_id, generation)` 无法区分同世代不同版本（如 Gen 8 剑盾 vs 传说阿尔宙斯、Gen 9 朱紫 vs 传说 Z-A），建议统一为 `UNIQUE(entity_id, generation, game_version_code)`。

### 3.4 SQLite 约束陷阱、索引与数据清洗
1. **可空列参与 `UNIQUE` 与列表排序不统一**：
   - `pokemon_form_stats(form_id, generation_start)`、`pokemon_form_types(form_id, slot, generation_start)`、`pokemon_form_abilities(form_id, slot, generation_start)` 在 `generation_start IS NULL` 时无法防止重复行；`moves(number, name_zh)` 在 33 个 `number IS NULL` 的超极巨招式上同理。
   - 同时由于 `moves.number` 可空且列表需将无编号招式沉底，`ListMoves` 与 `GetMovePosition` 目前必须编写 `CASE WHEN number IS NULL OR number = 0 THEN 1 ELSE 0 END` 及有/无编号双分支 `COUNT`，与 `ListAbilities` / `ListItems` 写法不统一。
   - 建议改表结构时同步治理：为 `generation_start` 规范 `NOT NULL DEFAULT 1`（或 `COALESCE` 唯一索引），并为 `moves`（及 `abilities` / `items`）评估引入统一非空 `sort_order` 或规范化 `number`，消除 `ListMoves` / `GetMovePosition` 的特判排序分支。
2. **主表补齐自然键约束**：`pokemon.dex_number`、`items.name_zh` 补充 `UNIQUE` 约束。
3. **高频查询索引优化**：
   - `champions_usage_pokemon` 增加 `(season_id, format, event_id, form_id)` 与 `(season_id, format, event_id, rank)` 复合索引；
   - `pokemon_moves`（37.3 万行）：将 `game_version_code` 归一化为 `NOT NULL DEFAULT ''`（当前 20.8 万行 `NULL`），消除表达式索引与 `IS NULL OR = ''` 查询；将 `idx_pokemon_moves_move` 升级为覆盖索引 `(move_id, pokemon_id, learn_method)`；
   - `pokemon_forms` 为 `name_zh`、`display_name_zh`、`LOWER(name_en)` 补充查询索引。
4. **Champions 使用率空外键别名修复**：补充 `诅咒之符 → 咒术之符`（38 行）、`诅咒之躯 → 咒术之躯`（10 行）、`引爆 → 诱爆`（2 行）别名映射并执行 `relink`。

---

## 四、代码流程与架构逻辑优化

1. **恢复 `schema/schema.sql` 作为唯一 DDL 真实来源**：消除 `backend/internal/crawler/db.go` 中手动复制的 6 处 `CREATE TABLE` DDL（已出现漏建 `field_effect_sources`、`schema.sql` 与 `db.go` 表达式唯一约束不一致、开启 `foreign_keys = ON` 后单模块 `DROP TABLE` 触发外键报错等问题）。
2. **图鉴筛选与反查支持形态维度**：
   - 属性筛选（`formIDsMatchingTypes`）：明确双属性筛选的 AND（交集）与 OR（并集）语义；补齐 `generation_end IS NULL` 条件；评估支持按任意形态属性匹配（如搜「冰」可见阿罗拉九尾）。
   - `GetPokemonByMove` 支持展示形态专属可学招式的具体形态（如清洗洛托姆的水炮、阿罗拉九尾的极光幕）。
3. **消除跨语言重复常量**：性格表、游戏版本名目前在 Go（`store` / `battle` / `crawler`）与 TS（`shared-types`）重复维护 4 份，建议参照 `form_name_rules.json` 抽出共享 JSON 由 Go `//go:embed` 与前端共用。
4. **查询与写库性能**：
   - 百科主数据极低频变更、体量小（1,025 只宝可梦），后续可在 API 层增加轻量只读内存缓存降低高频列表/搜索开销；
   - `GlobalSearch` 改进排序优先级（精确匹配 > 前缀匹配 > 包含匹配），避免前导通配符 `LIKE '%q%'` 按图鉴号排序把非直观结果排前面；
   - `UpsertPokemonMoves` 在事务内预缓存 `moves(name_zh -> id)` 并复用 `tx.Prepare` 减少逐行查询。

---

## 五、分阶段行动清单

### P0（立即修复：直接影响数据/计算正确性）
- [x] 修复性格表「慢吞吞 / 马虎」（`backend/internal/store/store.go` + `frontend/shared-types/src/constants.ts`）
- [x] 修复 `helpers.ts` 与 `PokemonConfigPanel.jsx` 异形态单属性误继承默认形态副属性
- [x] 修复伤害计算传参：`typeZhToEn` 补 `"星晶": "Stellar"`、`weatherKeyToEn["hail"]` 改为 `"Hail"`（并补 `weatherEnToZh["Hail"]`）、`Move.Overrides.Category` 中英映射
- [x] 修复 DB 异形态 `name_en`（及 `form_name_rules.json`）：`Indeedee-F`、`Oinkologne-F`、`Minior-Meteor`
- [x] 补齐 92 个缺失 `pokemon_form_stats` 的异形态（同步修复 `parser_pokemon.go` 种族值标签匹配：原始回归、洛托姆 `/` 合并标签、伽勒尔达摩狒狒区域/模式互斥、小智版/牵绊变身、解冻头/解冻形态；实库缺失数降至 0）
- [x] 修复 `ShinyImage` 优先取 `imgs["shinyOfficial"]`（fallback `shinySprite` / `shiny`）
- [x] 修复 `GetPokemonLearnset` 分页跳过形态回退
- [x] 修复 `pushModifierFactor` 防守方增减伤方向反转 & 脱壳忍者 HP=1 特例

### P1（核心体验与功能修复）
- [ ] **`BUG-01`** `GetPokemonByAbility` 支持非默认形态（恢复 28 个异形态专属特性反查）
- [x] **`BUG-02`** 修复 `ListMoves` / `ListAbilities` 的 `generation` 筛选（使用 `introduced_generation`）
- [x] **`BUG-03`** 修复 `GetPokemonCardPosition` 与 `ListPokemonCards` 分支一致性；`ListPokemon` / `GetPokemonEvolution` 补 `currentOnly = true`；修复 `FindChampionsUsagePokemon` 无 `formId` 时按 `rank ASC, form_id ASC` 稳定排序（旧 `teammateMap` 去重冲突已在 `champions_usage.go` 顺序映射重构中消除）
- [ ] **`BUG-04`** 改进 `build-smogon-bundle.mjs` 中 `typeEffectiveness` 与 `buildBreakdown` 逻辑（尽量复用 `smogon-calc` 结果而非硬编码/另算）；同步更新 `@fakedplains/smogon-calc` 补齐 Gen 0（Champions）105 个新增形态
- [x] **`DATA-01`** 重构 `evolution_chains` 为每家族单一规范 `chain_id`，形态变化改为动态关联（代码与 `003_generation_version_and_comments.sql` 已落地，待实库执行迁移脚本）
- [ ] **`BUG-05`** 补齐 Champions 使用率 `诅咒之符 / 诅咒之躯 / 引爆` 别名（`service/usage_resolver.go`）并重跑 `usage` 同步

### P2（长期演进与架构治理）
- [ ] **`DATA-03`** 形态级 `height_m` / `weight_kg` / `introduced_generation`；招式补 `priority` / `target` / `crit_rate`
- [ ] **`DATA-04`** 补齐 `pokemon_form_types` / `pokemon_form_abilities` 跨世代差异数据
- [x] **4.1 已完成**：统一 `backend/schema/schema.sql` 为唯一 DDL 来源（修复表达式唯一索引语法、新增 `make init-db`），彻底移除爬虫代码中的 `CREATE TABLE` / `DROP TABLE` / `ALTER TABLE` / `Clear*` / `--clean` 整表建删清空逻辑，改为纯 DML 增量 `INSERT / UPDATE` + 只读表结构校验；后续待做 **`DATA-05`**：`NULL` 唯一约束与索引优化（`champions_usage_pokemon`、`pokemon_moves`）
- [ ] **`ARCH-01` / `ARCH-02`** 抽取性格/世代/版本共享 JSON 单源；`battle` VM 池安全与超时中断保护（其余检索与写库性能优化见 **`ARCH-03`**）
