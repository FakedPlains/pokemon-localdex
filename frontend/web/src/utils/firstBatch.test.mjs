import test from "node:test";
import assert from "node:assert/strict";

import {
  calcMemberDefenseMultiplier,
  analyzeTeamDefense,
  analyzeTeamOffense,
  analyzeTeamSpeed,
  validateTeamCompliance,
} from "./teamAnalysis.ts";
import {
  parseShowdownText,
  formatPokemonToShowdown,
  formatTeamToShowdown,
  createLocalBackupPayload,
  parseLocalBackupPayload,
} from "./showdownFormat.ts";
import { buildMemberPatchFromUsage } from "./usagePreset.ts";

// ── teamAnalysis ──

test("calcMemberDefenseMultiplier applies dual types and defensive abilities", () => {
  // 喷火龙：火/飞行，弱岩石 4x，免疫地面 0x
  const charizard = { primaryType: "火", secondaryType: "飞行", abilityName: "猛火" };
  assert.equal(calcMemberDefenseMultiplier(charizard, "岩石").multiplier, 4);
  assert.equal(calcMemberDefenseMultiplier(charizard, "地面").multiplier, 0);

  // 洛托姆（火/电）+ 浮游 → 原本 4x 弱地面变为 0x 免疫
  const rotomHeat = { primaryType: "电", secondaryType: "火", abilityName: "浮游" };
  const groundRes = calcMemberDefenseMultiplier(rotomHeat, "地面");
  assert.equal(groundRes.multiplier, 0);
  assert.equal(groundRes.abilityAdjusted, true);

  // 卡比兽 + 厚脂肪 → 火/冰 0.5x
  const snorlax = { primaryType: "一般", abilityName: "厚脂肪" };
  assert.equal(calcMemberDefenseMultiplier(snorlax, "火").multiplier, 0.5);
  assert.equal(calcMemberDefenseMultiplier(snorlax, "冰").multiplier, 0.5);
});

test("analyzeTeamDefense identifies shared weaknesses and resistances", () => {
  const members = [
    { pokemonId: "1", nameZh: "喷火龙", primaryType: "火", secondaryType: "飞行" },
    { pokemonId: "2", nameZh: "炽焰咆哮虎", primaryType: "火", secondaryType: "恶" },
    { pokemonId: "3", nameZh: "风速狗", primaryType: "火" },
  ];
  const summary = analyzeTeamDefense(members);
  const rockRow = summary.rows.find((r) => r.typeName === "岩石");
  assert.equal(rockRow.weakTotal, 3);
  assert.equal(rockRow.weak4x, 1);
  assert.ok(summary.majorWeaknesses.some((r) => r.typeName === "岩石"));
  assert.ok(summary.majorWeaknesses.some((r) => r.typeName === "水"));
});

test("analyzeTeamOffense computes attacking move coverage and ignores status moves", () => {
  const members = [
    {
      pokemonId: "1",
      nameZh: "土地云",
      moves: ["地震", "岩崩", "守住"],
      _movesInfo: {
        地震: { type: "地面", category: "物理", power: 100 },
        岩崩: { type: "岩石", category: "物理", power: 75 },
        守住: { type: "一般", category: "变化", power: 0 },
      },
    },
  ];
  const offense = analyzeTeamOffense(members);
  assert.equal(offense.totalAttackingMoves, 2);
  // 地面+岩石对火、电、毒、岩石、钢、冰、飞行、虫均为 2x
  const fireRow = offense.rows.find((r) => r.typeName === "火");
  assert.equal(fireRow.bestMultiplier, 2);
  assert.equal(fireRow.superEffectiveCount, 2);
});

test("analyzeTeamSpeed sorts members by effective speed including Choice Scarf", () => {
  const members = [
    {
      pokemonId: "1",
      nameZh: "振翼发",
      statMode: "classic",
      level: 50,
      nature: "胆小",
      evs: { spe: 252 },
      ivs: { spe: 31 },
      baseStats: { hp: 55, atk: 55, def: 55, spa: 135, spd: 135, spe: 135 },
    },
    {
      pokemonId: "2",
      nameZh: "武道熊师",
      statMode: "classic",
      level: 50,
      nature: "爽朗",
      itemName: "讲究围巾",
      evs: { spe: 252 },
      ivs: { spe: 31 },
      baseStats: { hp: 100, atk: 130, def: 100, spa: 63, spd: 60, spe: 97 },
    },
  ];
  const speedAxis = analyzeTeamSpeed(members);
  assert.equal(speedAxis.length, 2);
  // 极速 97 + 围巾 (163 * 1.5 = 244) > 极速 135 (205)
  assert.equal(speedAxis[0].nameZh, "武道熊师");
  assert.equal(speedAxis[0].hasChoiceScarf, true);
  assert.equal(speedAxis[0].effectiveSpeed, 244);
  assert.equal(speedAxis[1].nameZh, "振翼发");
  assert.equal(speedAxis[1].actualSpeed, 205);
});

test("validateTeamCompliance catches Species Clause, Item Clause, and Champions pool violations", () => {
  const members = [
    {
      pokemonId: "25",
      formId: "25",
      nameZh: "皮卡丘",
      itemId: "10",
      itemName: "气势披带",
      abilityName: "静电",
      moves: ["十万伏特"],
      evs: { spa: 252, spe: 252, hp: 4 },
    },
    {
      pokemonId: "999",
      formId: "999",
      nameZh: "禁用精灵",
      itemId: "10",
      itemName: "气势披带",
      abilityName: "威吓",
      moves: ["击掌奇袭"],
      evs: { hp: 252, atk: 252, spe: 12 }, // 超出 510
    },
  ];
  const rules = {
    seasonId: 1,
    seasonCode: "M-9",
    regulationId: 1,
    regulationCode: "Reg M-A",
    pokemonIds: [25],
    formIds: [25],
    itemIds: [10],
  };
  const result = validateTeamCompliance(members, rules);
  assert.equal(result.passed, false);
  assert.ok(result.issues.some((i) => i.category === "Item Clause"));
  assert.ok(result.issues.some((i) => i.category === "努力值"));
  assert.ok(result.issues.some((i) => i.category === "赛制可用池"));
});

// ── showdownFormat ──

test("parseShowdownText parses standard English and Chinese Pokepaste formats", () => {
  const sample = `
Kitty (Incineroar) (M) @ Sitrus Berry
Ability: Intimidate
Level: 50
Tera Type: Ghost
EVs: 244 HP / 4 Atk / 100 Def / 156 SpD / 4 Spe
Careful Nature
IVs: 0 SpA
- Fake Out
- Flare Blitz
- Knock Off
- Parting Shot

皮卡丘 @ 电气球
特性: 避雷针
等级: 50
努力值: 252 特攻 / 4 特防 / 252 速度
性格: 胆小
- 十万伏特
- 守住
`;

  const parsed = parseShowdownText(sample);
  assert.equal(parsed.length, 2);

  const incin = parsed[0];
  assert.equal(incin.nickname, "Kitty");
  assert.equal(incin.species, "Incineroar");
  assert.equal(incin.gender, "M");
  assert.equal(incin.item, "Sitrus Berry");
  assert.equal(incin.ability, "Intimidate");
  assert.equal(incin.teraType, "幽灵");
  assert.equal(incin.nature, "慎重");
  assert.equal(incin.evs.hp, 244);
  assert.equal(incin.evs.spd, 156);
  assert.equal(incin.ivs.spa, 0);
  assert.deepEqual(incin.moves, ["Fake Out", "Flare Blitz", "Knock Off", "Parting Shot"]);

  const pika = parsed[1];
  assert.equal(pika.species, "皮卡丘");
  assert.equal(pika.item, "电气球");
  assert.equal(pika.ability, "避雷针");
  assert.equal(pika.nature, "胆小");
  assert.equal(pika.evs.spa, 252);
  assert.equal(pika.evs.spe, 252);
  assert.deepEqual(pika.moves, ["十万伏特", "守住"]);
});

test("formatTeamToShowdown exports valid Pokepaste for EN and ZH", () => {
  const text = formatTeamToShowdown([
    {
      nameZh: "振翼发",
      nameEn: "Flutter Mane",
      itemName: "驱劲能量",
      itemNameEn: "Booster Energy",
      abilityName: "古代活性",
      abilityNameEn: "Protosynthesis",
      level: 50,
      nature: "胆小",
      evs: { hp: 4, spa: 252, spe: 252 },
      ivs: { hp: 31, atk: 0, def: 31, spa: 31, spd: 31, spe: 31 },
      moves: ["月亮之力", "暗影球"],
      movesEn: ["Moonblast", "Shadow Ball"],
    },
  ], "en");

  assert.match(text, /Flutter Mane @ Booster Energy/);
  assert.match(text, /Ability: Protosynthesis/);
  assert.match(text, /EVs: 4 HP \/ 252 SpA \/ 252 Spe/);
  assert.match(text, /Timid Nature/);
  assert.match(text, /IVs: 0 Atk/);
  assert.match(text, /- Moonblast/);
  assert.match(text, /- Shadow Ball/);

  // Round-trip parse
  const reParsed = parseShowdownText(text);
  assert.equal(reParsed.length, 1);
  assert.equal(reParsed[0].nature, "胆小");
  assert.equal(reParsed[0].evs.spa, 252);
  assert.equal(reParsed[0].ivs.atk, 0);
});

test("createLocalBackupPayload and parseLocalBackupPayload round-trip safely", () => {
  const json = createLocalBackupPayload([{ configId: "c1" }], [{ teamId: "t1" }]);
  const parsed = parseLocalBackupPayload(json);
  assert.equal(parsed.box.length, 1);
  assert.equal(parsed.teams.length, 1);
  assert.throws(() => parseLocalBackupPayload("not json"), /JSON/);
  assert.throws(() => parseLocalBackupPayload("{}"), /box/);
});

// ── usagePreset ──

test("buildMemberPatchFromUsage converts Champions usage data to preset patch", () => {
  const usage = {
    rank: 1,
    seasonId: 9,
    seasonCode: "M-9",
    regulationCode: "Reg M-A",
    format: "double",
    abilities: [{ id: 22, nameZh: "威吓", rank: 1, usage: 99.5 }],
    items: [{ id: 158, nameZh: "文柚果", rank: 1, usage: 42.1, imageUrl: "/sitrus.png" }],
    natures: [{ natureId: 23, nameZh: "慎重", rank: 1, usage: 55.0 }],
    moves: [
      { id: 252, nameZh: "击掌奇袭", type: "一般", category: "物理", rank: 1, usage: 98.0 },
      { id: 394, nameZh: "闪焰冲锋", type: "火", category: "物理", rank: 2, usage: 89.0 },
      { id: 282, nameZh: "拍落", type: "恶", category: "物理", rank: 3, usage: 82.0 },
      { id: 575, nameZh: "抛下狠话", type: "恶", category: "变化", rank: 4, usage: 79.0 },
    ],
    spreads: [
      { rank: 1, usage: 25.0, hp: 31, atk: 1, def: 13, spa: 0, spd: 20, spe: 1 },
    ],
    teammates: [],
  };

  const patchChamp = buildMemberPatchFromUsage(usage, { isChampions: true });
  assert.equal(patchChamp.abilityName, "威吓");
  assert.equal(patchChamp.itemName, "文柚果");
  assert.equal(patchChamp.nature, "慎重");
  assert.equal(patchChamp.natureId, 23);
  assert.equal(patchChamp.champNatureId, 23);
  assert.equal(patchChamp.sps.hp, 31);
  assert.equal(patchChamp.moves.length, 4);
  assert.equal(patchChamp.moves[0], "击掌奇袭");
  assert.deepEqual(patchChamp.moveIds, [252, 394, 282, 575]);

  const patchLocked = buildMemberPatchFromUsage(usage, { isChampions: false, lockItem: true });
  assert.equal(patchLocked.statMode, "classic");
  assert.equal(patchLocked.itemId, "");
  assert.equal(patchLocked.evs.hp, 244); // 4 + (31-1)*8 = 244
});
