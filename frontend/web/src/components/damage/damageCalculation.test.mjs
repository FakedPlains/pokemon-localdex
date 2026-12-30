import assert from "node:assert/strict";
import test from "node:test";
import { buildDamagePokemonInput } from "@pokemon-localdex/store-types";
import { buildDamageRequest, buildDamageResult } from "./damageCalculation.ts";

function emptySide(overrides = {}) {
  return {
    boost: { hp: 0, atk: 0, def: 0, spa: 0, spd: 0, spe: 0 },
    curHP: 0,
    abilityOn: false,
    status: 0,
    toxicCounter: 1,
    isDynamaxed: false,
    alliesFainted: 0,
    stealthRock: false,
    spikes: 0,
    steelsurge: false,
    reflect: false,
    lightScreen: false,
    auroraVeil: false,
    protect: false,
    helpingHand: false,
    tailwind: false,
    friendGuard: false,
    switchingOut: false,
    seeded: false,
    nightmared: false,
    saltCured: false,
    foresight: false,
    charge: false,
    fireBoost: false,
    flowerGift: false,
    powerTrick: false,
    steelySpirit: false,
    battery: false,
    powerSpot: false,
    ...overrides,
  };
}

test("buildDamagePokemonInput emits pure IDs and numeric enums without name/text fields", () => {
  const out = buildDamagePokemonInput({
    pokemonId: 25,
    formId: null,
    level: 50,
    nature: "胆小",
    abilityId: 9,
    itemId: "",
    evs: { spa: 252, spe: 252 },
    ivs: { hp: 31, atk: 0, def: 31, spa: 31, spd: 31, spe: 31 },
    boosts: { hp: 0, atk: 0, def: 0, spa: 0, spd: 0, spe: 0 },
    status: 0,
    teraType: 0,
  });

  assert.equal(out.pokemonId, "25");
  assert.equal(out.formId, undefined);
  assert.equal(out.natureId, 11);
  assert.equal(out.abilityId, "9");
  assert.equal(out.itemId, undefined);
  assert.equal(out.boosts, undefined);
  assert.equal(out.status, undefined);
  assert.equal(out.teraType, undefined);
  assert.equal(out.curHP, undefined);
  assert.equal("name" in out, false);
  assert.equal("ability" in out, false);
  assert.equal("item" in out, false);
  assert.equal("nature" in out, false);

  const enumOut = buildDamagePokemonInput({
    pokemonId: 25,
    status: 4,
    toxicCounter: 3,
    teraType: 99,
    gender: "F",
    boostedStat: "spa",
  });
  assert.equal(enumOut.status, 4);
  assert.equal(enumOut.toxicCounter, 3);
  assert.equal(enumOut.teraType, 99);
  assert.equal(enumOut.gender, 2);
  assert.equal(enumOut.boostedStat, 4);
});

test("buildDamageRequest handles Champions SP mode, pure IDs, and reverse def direction", () => {
  const state = {
    calcDirection: "def",
    generation: "0",
    level: 50,
    isChampions: true,
    battleMode: "doubles",
    weather: 1,
    terrain: 2,
    attacker: { pokemonId: 6, formId: 601, nameZh: "喷火龙", nature: "胆小", sps: { spa: 32, spe: 32 } },
    defender: { pokemonId: 25, formId: 2501, nameZh: "皮卡丘", nature: "内敛", evs: { spa: 252, spe: 252 } },
    attackerDetail: { nameZh: "喷火龙" },
    defenderDetail: { nameZh: "皮卡丘" },
    atkSide: emptySide({ reflect: true, nightmared: true, switchingOut: true }),
    defSide: emptySide({ helpingHand: true, abilityOn: true, charge: true, fireBoost: true, status: 1 }),
    critical: false,
    defCritical: true,
    moveHits: 0,
    defMoveHits: 0,
    useZ: false,
    defUseZ: false,
    useMax: false,
    defUseMax: false,
    timesUsed: 0,
    defTimesUsed: 0,
    timesUsedWithMetronome: 0,
    defTimesUsedWithMetronome: 0,
    isStellarFirstUse: false,
    defIsStellarFirstUse: false,
    atkTeraType: 0,
    defTeraType: 4,
    selectedMove: { id: 85, nameZh: "十万伏特", type: "电", category: "special" },
  };

  const { payload, meta } = buildDamageRequest(state);
  assert.equal(payload.generation, 0);
  // Reverse direction swaps defender into realAttacker and converts classic EVs to Champions SPs
  assert.equal(payload.attacker.pokemonId, "25");
  assert.equal(payload.attacker.natureId, 16);
  assert.equal(payload.attacker.abilityOn, true);
  assert.equal(payload.attacker.status, 1);
  assert.equal(payload.attacker.evs?.spa, 32);
  assert.equal(payload.attacker.teraType, 4);
  assert.equal(payload.defender.pokemonId, "6");
  assert.equal(payload.defender.natureId, 11);
  assert.equal(payload.defender.abilityOn, undefined);
  assert.equal(payload.defender.evs?.spa, 32);
  assert.equal(payload.move.id, 85);
  assert.equal("name" in payload.move, false);
  assert.equal(payload.move.isCrit, true);
  assert.equal(payload.field?.gameType, 2);
  assert.equal(payload.field?.weather, 1);
  assert.equal(payload.field?.terrain, 2);
  assert.equal(payload.field?.attackerSide?.isHelpingHand, true);
  assert.equal(payload.field?.attackerSide?.isCharge, true);
  assert.equal(payload.field?.attackerSide?.isFireBoost, true);
  assert.equal(payload.field?.defenderSide?.isReflect, true);
  assert.equal(payload.field?.defenderSide?.isNightmared, true);
  assert.equal(payload.field?.defenderSide?.isSwitching, 1);
  assert.equal(meta.isReverse, true);

  const result = buildDamageResult(
    {
      min: 120,
      max: 144,
      average: 132,
      descriptionZh: "测试描述",
      defenderHp: 153,
      minPercent: 78.4,
      maxPercent: 94.1,
      moveType: "妖精",
      moveCategory: "special",
      koText: "guaranteed OHKO after Stealth Rock",
      koTextZh: "确定一击必杀（计入隐形岩后）",
      koN: 1,
      koChance: 1,
      koGuaranteed: true,
    },
    meta,
  );
  assert.equal(result.attackerName, "皮卡丘");
  assert.equal(result.defenderName, "喷火龙");
  assert.equal(result.moveType, "妖精");
  assert.equal(result.category, "special");
  assert.equal(result.koN, 1);
  assert.equal(result.koGuaranteed, true);
  assert.equal(result.koTextZh, "确定一击必杀（计入隐形岩后）");
  assert.equal(result.defHp, 153);
});

test("buildDamageRequest prefers champNature in Champions mode and forwards extended result fields", () => {
  // Legacy preset where champNature was set without champNatureId while classic nature/natureId stayed stale
  const state = {
    calcDirection: "atk",
    generation: "0",
    level: 50,
    isChampions: true,
    battleMode: "doubles",
    weather: 0,
    terrain: 0,
    attacker: { pokemonId: 6, nameZh: "喷火龙", nature: "认真", natureId: 13, champNature: "内敛", sps: { spa: 32 } },
    defender: { pokemonId: 130, nameZh: "暴鲤龙", nature: "认真", natureId: 13, champNature: "爽朗", champNatureId: 14, sps: { hp: 32 } },
    atkSide: emptySide(),
    defSide: emptySide(),
    critical: false,
    defCritical: false,
    moveHits: 0,
    defMoveHits: 0,
    useZ: false,
    defUseZ: false,
    useMax: false,
    defUseMax: false,
    timesUsed: 0,
    defTimesUsed: 0,
    timesUsedWithMetronome: 0,
    defTimesUsedWithMetronome: 0,
    isStellarFirstUse: false,
    defIsStellarFirstUse: false,
    atkTeraType: 0,
    defTeraType: 0,
    selectedMove: { id: 85, nameZh: "十万伏特", type: "电", category: "special" },
  };

  const { payload, meta } = buildDamageRequest(state);
  assert.equal(payload.attacker.natureId, 16); // 内敛 -> 16 (not stale 13)
  assert.equal(payload.defender.natureId, 14); // 爽朗 -> 14

  // Classic mode still reads classic nature / natureId
  const classicReq = buildDamageRequest({ ...state, generation: "9", isChampions: false }).payload;
  assert.equal(classicReq.attacker.natureId, 13);
  assert.equal(classicReq.defender.natureId, 13);

  const extended = buildDamageResult(
    {
      min: 200,
      max: 240,
      average: 220,
      descriptionZh: "测试气势披带",
      attackerHp: 153,
      defenderHp: 170,
      defenderCurHp: 170,
      minPercent: 117.6,
      maxPercent: 141.2,
      movePower: 90,
      moveHits: 1,
      survivesAtOneHp: true,
      koN: 2,
      koGuaranteed: true,
      koTextZh: "确定两次击杀（气势披带保留 1 HP）",
      recovery: { min: 40, max: 48, minPercent: 26.1, maxPercent: 31.4, text: "26.1 - 31.4% recovered", textZh: "回复 40–48 HP (26.1%–31.4%)" },
      recoil: { kind: "recoil", min: 57, max: 57, minPercent: 37.3, maxPercent: 37.3, text: "37.3 - 37.3% recoil damage", textZh: "反伤 57 HP (37.3%)" },
      hazardDamage: 0,
      eotDamage: 0,
    },
    meta,
  );
  assert.equal(extended.survivesAtOneHp, true);
  assert.equal(extended.movePower, 90);
  assert.equal(extended.moveHits, 1);
  assert.equal(extended.atkHp, 153);
  assert.equal(extended.defCurHp, 170);
  assert.equal(extended.recovery?.textZh, "回复 40–48 HP (26.1%–31.4%)");
  assert.equal(extended.recoil?.textZh, "反伤 57 HP (37.3%)");
});
