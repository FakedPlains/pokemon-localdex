import {
  buildDamagePokemonInput,
  type BattleStatsTable,
  type DamageCalcRequest,
  type DamageCalcResult,
  type DamagePokemonInput,
  type DamageSideInput,
} from "@pokemon-localdex/store-types";
import {
  SWITCHING_STATE,
  gameTypeToId,
  natureNameToId,
  terrainToId,
  weatherToId,
} from "@pokemon-localdex/store-types/constants";
import { evToSp } from "../../utils/statCalcModel.ts";
import { resolveMoveGenerationRecord } from "../../utils/helpers.ts";

type AnyRecord = Record<string, any>;

function resolveEvs(member: AnyRecord, isChampions: boolean): BattleStatsTable {
  if (!isChampions) return member.evs || {};
  if (member.sps && Object.keys(member.sps).length > 0) return member.sps;
  const evs = member.evs || {};
  const converted: BattleStatsTable = {};
  for (const key of Object.keys(evs)) converted[key as keyof BattleStatsTable] = evToSp(evs[key]);
  return converted;
}

function buildSideState(values: AnyRecord, switchingDirection: number): DamageSideInput {
  return {
    isSR: values.stealthRock,
    spikes: values.spikes,
    steelsurge: values.steelsurge,
    isReflect: values.reflect,
    isLightScreen: values.lightScreen,
    isAuroraVeil: values.auroraVeil,
    isProtected: values.protect,
    isHelpingHand: values.helpingHand,
    isTailwind: values.tailwind,
    isFriendGuard: values.friendGuard,
    isSwitching: values.switchingOut ? switchingDirection : undefined,
    isSeeded: values.seeded,
    isNightmared: values.nightmared,
    isSaltCured: values.saltCured,
    isForesight: values.foresight,
    isCharge: values.charge,
    isFireBoost: values.fireBoost,
    isFlowerGift: values.flowerGift,
    isPowerTrick: values.powerTrick,
    isSteelySpirit: values.steelySpirit,
    isBattery: values.battery,
    isPowerSpot: values.powerSpot,
  };
}

function buildPokemonPayload({
  member,
  level,
  abilityOn,
  boosts,
  curHP,
  status,
  toxicCounter,
  teraType,
  isDynamaxed,
  alliesFainted,
  isChampions,
}: AnyRecord): DamagePokemonInput {
  // Match SimpleStatEditor / statCalcModel: Champions mode reads champNature first.
  const effectiveNature = isChampions
    ? (member.champNature || member.nature || "认真")
    : (member.nature || "认真");
  const effectiveNatureId = isChampions
    ? (member.champNatureId || (member.champNature ? natureNameToId(member.champNature) : undefined) || member.natureId)
    : member.natureId;

  return buildDamagePokemonInput({
    pokemonId: member.pokemonId,
    formId: member.formId,
    level: Number(level || 50),
    natureId: effectiveNatureId,
    nature: effectiveNature,
    abilityId: member.abilityId,
    abilityOn: Boolean(abilityOn),
    itemId: member.itemId,
    evs: resolveEvs(member, isChampions),
    ivs: member.ivs || {},
    boosts,
    curHP,
    status,
    toxicCounter,
    teraType,
    isDynamaxed,
    alliesFainted,
  });
}

export function buildDamageRequest(state: AnyRecord): { payload: DamageCalcRequest; meta: AnyRecord } {
  const isReverse = state.calcDirection === "def";
  const realAttacker = isReverse ? state.defender : state.attacker;
  const realDefender = isReverse ? state.attacker : state.defender;
  const realAtkSideValues = isReverse ? state.defSide : state.atkSide;
  const realDefSideValues = isReverse ? state.atkSide : state.defSide;
  const realCritical = isReverse ? state.defCritical : state.critical;
  const realMoveHits = isReverse ? state.defMoveHits : state.moveHits;
  const realUseZ = isReverse ? state.defUseZ : state.useZ;
  const realUseMax = isReverse ? state.defUseMax : state.useMax;
  const realTimesUsed = isReverse ? state.defTimesUsed : state.timesUsed;
  const realTimesUsedWithMetronome = isReverse ? state.defTimesUsedWithMetronome : state.timesUsedWithMetronome;
  const realIsStellarFirstUse = isReverse ? state.defIsStellarFirstUse : state.isStellarFirstUse;
  const realAtkTeraType = isReverse ? state.defTeraType : state.atkTeraType;
  const realDefTeraType = isReverse ? state.atkTeraType : state.defTeraType;

  return {
    payload: {
      generation: Number(state.generation),
      attacker: buildPokemonPayload({
        member: realAttacker,
        level: state.level,
        abilityOn: realAtkSideValues.abilityOn,
        boosts: realAtkSideValues.boost,
        curHP: realAtkSideValues.curHP,
        status: realAtkSideValues.status,
        toxicCounter: realAtkSideValues.toxicCounter,
        teraType: realAtkTeraType,
        isDynamaxed: realAtkSideValues.isDynamaxed,
        alliesFainted: realAtkSideValues.alliesFainted,
        isChampions: state.isChampions,
      }),
      defender: buildPokemonPayload({
        member: realDefender,
        level: state.level,
        abilityOn: realDefSideValues.abilityOn,
        boosts: realDefSideValues.boost,
        curHP: realDefSideValues.curHP,
        status: realDefSideValues.status,
        toxicCounter: realDefSideValues.toxicCounter,
        teraType: realDefTeraType,
        isDynamaxed: realDefSideValues.isDynamaxed,
        alliesFainted: realDefSideValues.alliesFainted,
        isChampions: state.isChampions,
      }),
      move: {
        id: state.selectedMove.id,
        isCrit: realCritical,
        hits: realMoveHits > 0 ? realMoveHits : undefined,
        useZ: realUseZ || undefined,
        useMax: realUseMax || undefined,
        timesUsed: realTimesUsed > 0 ? realTimesUsed : undefined,
        timesUsedWithMetronome: realTimesUsedWithMetronome > 0 ? realTimesUsedWithMetronome : undefined,
        isStellarFirstUse: realIsStellarFirstUse || undefined,
      },
      field: {
        gameType: gameTypeToId(state.battleMode) || undefined,
        weather: weatherToId(state.weather) || undefined,
        terrain: terrainToId(state.terrain) || undefined,
        isGravity: state.gravity,
        isMagicRoom: state.magicRoom,
        isWonderRoom: state.wonderRoom,
        isBeadsOfRuin: state.beadsOfRuin,
        isTabletsOfRuin: state.tabletsOfRuin,
        isSwordOfRuin: state.swordOfRuin,
        isVesselOfRuin: state.vesselOfRuin,
        attackerSide: buildSideState(realAtkSideValues, SWITCHING_STATE.OUT),
        defenderSide: buildSideState(realDefSideValues, SWITCHING_STATE.IN),
      },
    },
    meta: {
      selectedMove: state.selectedMove,
      generation: state.generation,
      calcDirection: state.calcDirection,
      isReverse,
      realAttacker,
      realDefender,
      realDefCurHP: realDefSideValues.curHP || 0,
    },
  };
}

export function buildDamageResult(data: Partial<DamageCalcResult>, meta: AnyRecord) {
  const record = resolveMoveGenerationRecord(meta.selectedMove, meta.generation);
  // Prefer backend runtime moveType/moveCategory (reflects Pixilate, Weather Ball, Tera Blast, etc.).
  const moveType = data.moveType || record?.type || meta.selectedMove.type || "";
  const category = data.moveCategory || record?.category || meta.selectedMove.category || "physical";

  return {
    min: data.min,
    max: data.max,
    average: data.average,
    description: data.descriptionZh || data.description || "",
    damageRolls: data.damageRolls || [],
    moveName: meta.selectedMove.nameZh || "",
    moveType,
    category,
    movePower: data.movePower || 0,
    moveHits: data.moveHits || 1,
    attackerName: meta.realAttacker.nameZh || (meta.isReverse ? "防守方" : "攻击方"),
    defenderName: meta.realDefender.nameZh || (meta.isReverse ? "攻击方" : "防守方"),
    atkHp: data.attackerHp || 0,
    defHp: data.defenderHp || 0,
    defCurHp: data.defenderCurHp || meta.realDefCurHP || 0,
    minPercent: data.minPercent || 0,
    maxPercent: data.maxPercent || 0,
    survivesAtOneHp: Boolean(data.survivesAtOneHp),
    koText: data.koText || "",
    koTextZh: data.koTextZh || "",
    koN: data.koN || 0,
    koChance: data.koChance ?? null,
    koGuaranteed: Boolean(data.koGuaranteed),
    recovery: data.recovery || null,
    recoil: data.recoil || null,
    hazardDamage: data.hazardDamage || 0,
    eotDamage: data.eotDamage || 0,
    direction: meta.calcDirection,
    breakdown: data.breakdown || null,
  };
}
