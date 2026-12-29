import assert from "node:assert/strict";
import test from "node:test";
import { buildDamagePokemonInput } from "@pokemon-localdex/store-types";
import { buildDamageRequest, buildDamageResult } from "./damageCalculation.ts";

function emptySide(overrides = {}) {
  return {
    boost: { hp: 0, atk: 0, def: 0, spa: 0, spd: 0, spe: 0 },
    curHP: 0,
    status: "none",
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
    saltCured: false,
    foresight: false,
    flowerGift: false,
    powerTrick: false,
    steelySpirit: false,
    battery: false,
    powerSpot: false,
    ...overrides,
  };
}

test("buildDamagePokemonInput emits pure IDs and natureId without name fields", () => {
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
    status: "none",
    teraType: "none",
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
});

test("buildDamageRequest handles Champions SP mode, pure IDs, and reverse def direction", () => {
  const state = {
    calcDirection: "def",
    generation: "0",
    level: 50,
    isChampions: true,
    battleMode: "doubles",
    weather: "sun",
    terrain: "",
    attacker: { pokemonId: 6, formId: 601, nameZh: "喷火龙", nature: "胆小", sps: { spa: 32, spe: 32 } },
    defender: { pokemonId: 25, formId: 2501, nameZh: "皮卡丘", nature: "内敛", evs: { spa: 252, spe: 252 } },
    attackerDetail: { nameZh: "喷火龙" },
    defenderDetail: { nameZh: "皮卡丘" },
    atkSide: emptySide({ reflect: true }),
    defSide: emptySide({ helpingHand: true }),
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
    atkTeraType: "none",
    defTeraType: "电",
    selectedMove: { id: 85, nameZh: "十万伏特", type: "电", category: "special" },
  };

  const { payload, meta } = buildDamageRequest(state);
  assert.equal(payload.generation, 0);
  // Reverse direction swaps defender into realAttacker and converts classic EVs to Champions SPs
  assert.equal(payload.attacker.pokemonId, "25");
  assert.equal(payload.attacker.natureId, 16);
  assert.equal(payload.attacker.evs?.spa, 32);
  assert.equal(payload.attacker.teraType, "电");
  assert.equal(payload.defender.pokemonId, "6");
  assert.equal(payload.defender.natureId, 11);
  assert.equal(payload.defender.evs?.spa, 32);
  assert.equal(payload.move.id, 85);
  assert.equal("name" in payload.move, false);
  assert.equal(payload.move.isCrit, true);
  assert.equal(payload.field?.attackerSide?.isHelpingHand, true);
  assert.equal(payload.field?.defenderSide?.isReflect, true);
  assert.equal(meta.isReverse, true);

  const result = buildDamageResult(
    { min: 120, max: 144, average: 132, descriptionZh: "测试描述", defenderHp: 153, minPercent: 78.4, maxPercent: 94.1 },
    meta,
  );
  assert.equal(result.attackerName, "皮卡丘");
  assert.equal(result.defenderName, "喷火龙");
  assert.equal(result.moveType, "电");
  assert.equal(result.defHp, 153);
});
