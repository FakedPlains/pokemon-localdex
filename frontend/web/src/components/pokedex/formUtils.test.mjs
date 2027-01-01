import test from "node:test";
import assert from "node:assert/strict";

import { findFormByTopItem, getShortFormName } from "./formUtils.ts";

test("getShortFormName extracts parenthesized form names and preserves plain names", () => {
  assert.equal(getShortFormName("洛托姆(清洗洛托姆)"), "清洗洛托姆");
  assert.equal(getShortFormName("超级喷火龙Y"), "超级喷火龙Y");
});

test("findFormByTopItem matches Mega stones, Primal orbs, and other item-bound forms", () => {
  const charizardForms = [
    { id: 600, isDefault: true, formType: "default", nameZh: "喷火龙" },
    { id: 601, isDefault: false, formType: "mega-x", nameZh: "超级喷火龙X", requiredItem: { id: "660", nameZh: "喷火龙进化石X" } },
    { id: 602, isDefault: false, formType: "mega-y", nameZh: "超级喷火龙Y", requiredItem: { id: "661", nameZh: "喷火龙进化石Y" } },
  ];

  // Exact ID match distinguishes Mega Y vs Mega X
  assert.equal(findFormByTopItem(charizardForms, { id: 661, nameZh: "喷火龙进化石Y" }, charizardForms[0])?.id, 602);
  // Name fallback works when item ID is absent
  assert.equal(findFormByTopItem(charizardForms, { id: null, nameZh: "喷火龙进化石X" }, charizardForms[0])?.id, 601);
  // Already on an item-bound form (Mega X) -> do NOT override to Mega Y
  assert.equal(findFormByTopItem(charizardForms, { id: 661, nameZh: "喷火龙进化石Y" }, charizardForms[1]), null);
  // Non-form-changing item returns null
  assert.equal(findFormByTopItem(charizardForms, { id: 270, nameZh: "生命宝珠" }, charizardForms[0]), null);

  // Primal Orb & Mask
  const groudonForms = [
    { id: 3830, isDefault: true, formType: "default", nameZh: "固拉多" },
    { id: 3831, isDefault: false, formType: "primal", nameZh: "原始固拉多", requiredItem: { id: "534", nameZh: "朱红宝珠" } },
  ];
  assert.equal(findFormByTopItem(groudonForms, { id: 534, nameZh: "朱红宝珠" }, groudonForms[0])?.id, 3831);
});

test("findFormByTopItem handles non-default base forms like Eternal Flower Floette and multi-posture Tatsugiri", () => {
  // Floette Eternal Flower (isDefault=false, no requiredItem) -> Mega Floette
  const floetteForms = [
    { id: 6700, isDefault: true, formType: "default", nameZh: "花叶蒂" },
    { id: 6701, isDefault: false, formType: "eternal", nameZh: "花叶蒂（永恒之花）" },
    { id: 6702, isDefault: false, formType: "mega", nameZh: "超级花叶蒂", requiredItem: { id: "2501", nameZh: "花叶蒂进化石" } },
  ];
  assert.equal(
    findFormByTopItem(floetteForms, { id: 2501, nameZh: "花叶蒂进化石" }, floetteForms[1])?.id,
    6702,
  );

  // Tatsugiri: 3 postures share the same Mega Stone, each must pair with its corresponding Mega posture
  const tatsugiriForms = [
    { id: 9780, isDefault: true, formType: "default", nameZh: "米立龙（上弓姿势）", sortOrder: 0 },
    { id: 9781, isDefault: false, formType: "droopy", nameZh: "米立龙（下垂姿势）", sortOrder: 1 },
    { id: 9782, isDefault: false, formType: "stretchy", nameZh: "米立龙（平挺姿势）", sortOrder: 2 },
    { id: 9783, isDefault: false, formType: "curly-mega", nameZh: "超级米立龙（上弓姿势）", sortOrder: 3, requiredItem: { id: "2510", nameZh: "米立龙进化石" } },
    { id: 9784, isDefault: false, formType: "droopy-mega", nameZh: "超级米立龙（下垂姿势）", sortOrder: 4, requiredItem: { id: "2510", nameZh: "米立龙进化石" } },
    { id: 9785, isDefault: false, formType: "stretchy-mega", nameZh: "超级米立龙（平挺姿势）", sortOrder: 5, requiredItem: { id: "2510", nameZh: "米立龙进化石" } },
  ];
  const stone = { id: 2510, nameZh: "米立龙进化石" };
  assert.equal(findFormByTopItem(tatsugiriForms, stone, tatsugiriForms[0])?.id, 9783);
  assert.equal(findFormByTopItem(tatsugiriForms, stone, tatsugiriForms[1])?.id, 9784);
  assert.equal(findFormByTopItem(tatsugiriForms, stone, tatsugiriForms[2])?.id, 9785);

  // Magearna: Default -> mega, Original Color -> original-mega
  const magearnaForms = [
    { id: 8010, isDefault: true, formType: "default", nameZh: "玛机雅娜" },
    { id: 8011, isDefault: false, formType: "original", nameZh: "玛机雅娜（500年前的颜色）" },
    { id: 8012, isDefault: false, formType: "mega", nameZh: "超级玛机雅娜", requiredItem: { id: "2520", nameZh: "玛机雅娜进化石" } },
    { id: 8013, isDefault: false, formType: "original-mega", nameZh: "超级玛机雅娜（500年前的颜色）", requiredItem: { id: "2520", nameZh: "玛机雅娜进化石" } },
  ];
  const magStone = { id: 2520, nameZh: "玛机雅娜进化石" };
  assert.equal(findFormByTopItem(magearnaForms, magStone, magearnaForms[0])?.id, 8012);
  assert.equal(findFormByTopItem(magearnaForms, magStone, magearnaForms[1])?.id, 8013);
});
