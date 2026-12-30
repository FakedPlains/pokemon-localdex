/**
 * Shared damage calculation request/response contracts aligned 1:1 with
 * backend/internal/service/battle.go (`POST /api/battle/damage` and `/battle/damage/quick`).
 */

import {
  STATUS_TOX_ID,
  boostedStatToId,
  genderToId,
  natureNameToId,
  statusToId,
  typeNameToId,
} from "./constants.ts";

export type BattleFlexId = string | number;

export type BattleStatsTable = Partial<Record<"hp" | "atk" | "def" | "spa" | "spd" | "spe", number>>;

export interface DamagePokemonOverrides {
  baseStats?: BattleStatsTable;
  types?: number[];
}

export interface DamagePokemonInput {
  pokemonId: BattleFlexId;
  formId?: BattleFlexId;
  level?: number;
  natureId?: number;
  abilityId?: BattleFlexId;
  abilityOn?: boolean;
  itemId?: BattleFlexId;
  gender?: number;
  evs?: BattleStatsTable;
  ivs?: BattleStatsTable;
  boosts?: BattleStatsTable;
  curHP?: number;
  status?: number;
  toxicCounter?: number;
  teraType?: number;
  isDynamaxed?: boolean;
  alliesFainted?: number;
  boostedStat?: number;
  overrides?: DamagePokemonOverrides;
}

export interface DamageMoveOverrides {
  basePower?: number;
  type?: number;
  category?: number;
}

export interface DamageMoveInput {
  id: BattleFlexId;
  isCrit?: boolean;
  hits?: number;
  timesUsed?: number;
  timesUsedWithMetronome?: number;
  useZ?: boolean;
  useMax?: boolean;
  isStellarFirstUse?: boolean;
  overrides?: DamageMoveOverrides;
}

export interface DamageSideInput {
  isSR?: boolean;
  spikes?: number;
  steelsurge?: boolean;
  isReflect?: boolean;
  isLightScreen?: boolean;
  isAuroraVeil?: boolean;
  isProtected?: boolean;
  isSeeded?: boolean;
  isNightmared?: boolean;
  isSaltCured?: boolean;
  isForesight?: boolean;
  isCharge?: boolean;
  isFireBoost?: boolean;
  isTailwind?: boolean;
  isHelpingHand?: boolean;
  isFlowerGift?: boolean;
  isPowerTrick?: boolean;
  isSteelySpirit?: boolean;
  isFriendGuard?: boolean;
  isBattery?: boolean;
  isPowerSpot?: boolean;
  isSwitching?: number;
}

export interface DamageFieldInput {
  gameType?: number;
  weather?: number;
  terrain?: number;
  isGravity?: boolean;
  isMagicRoom?: boolean;
  isWonderRoom?: boolean;
  isBeadsOfRuin?: boolean;
  isTabletsOfRuin?: boolean;
  isSwordOfRuin?: boolean;
  isVesselOfRuin?: boolean;
  attackerSide?: DamageSideInput;
  defenderSide?: DamageSideInput;
}

export interface DamageCalcRequest {
  generation: number;
  attacker: DamagePokemonInput;
  defender: DamagePokemonInput;
  move: DamageMoveInput;
  field?: DamageFieldInput;
}

export interface DamageFactor {
  name: string;
  effect: string;
  value?: string;
  category: string;
}

export interface DamageBreakdown {
  typeEffectiveness: number;
  stab: boolean;
  factors: DamageFactor[];
}

export interface DamageRecoveryInfo {
  min: number;
  max: number;
  minPercent: number;
  maxPercent: number;
  text: string;
  textZh: string;
}

export interface DamageRecoilInfo {
  kind: "recoil" | "crash" | "struggle";
  min: number;
  max: number;
  minPercent: number;
  maxPercent: number;
  text: string;
  textZh: string;
}

export interface DamageCalcResult {
  min: number;
  max: number;
  average: number;
  minPercent: number;
  maxPercent: number;
  attackerHp?: number;
  defenderHp: number;
  defenderCurHp?: number;
  moveType?: string;
  moveCategory?: string;
  movePower?: number;
  moveHits?: number;
  survivesAtOneHp?: boolean;
  koText?: string;
  koTextZh?: string;
  koN?: number;
  koChance?: number | null;
  koGuaranteed?: boolean;
  recovery?: DamageRecoveryInfo | null;
  recoil?: DamageRecoilInfo | null;
  hazardDamage?: number;
  eotDamage?: number;
  description: string;
  descriptionZh: string;
  damageRolls: number[];
  breakdown: DamageBreakdown;
}

// ── Quick Meta Damage Calc (`POST /api/battle/damage/quick`) ──

export interface QuickDamageSelfOverrides {
  natureId?: number;
  abilityId?: BattleFlexId;
  itemId?: BattleFlexId;
  sps?: BattleStatsTable;
  moveIds?: BattleFlexId[];
}

export interface QuickDamageRequest {
  mode: "atk" | "def";
  seasonId: number;
  format: "double" | "single";
  pokemonId: BattleFlexId;
  formId?: BattleFlexId;
  limit?: number;
  self?: QuickDamageSelfOverrides;
}

export interface QuickDamageKO {
  n: number;
  guaranteed: boolean;
  percent: number | null;
}

export interface QuickDamageMoveResult {
  moveId: number;
  moveName: string;
  moveType?: string;
  minPercent: number;
  maxPercent: number;
  koText: string;
  koResult: QuickDamageKO | null;
}

export interface QuickDamageOpponentSet {
  itemName?: string;
  abilityName?: string;
  nature?: string;
}

export interface QuickDamageRow {
  pokemonId: number;
  formId?: number;
  nameZh: string;
  rank?: number;
  imageUrl?: string;
  opponentSet?: QuickDamageOpponentSet;
  best: QuickDamageMoveResult | null;
  moves: QuickDamageMoveResult[];
  error?: string;
}

export interface QuickDamageSummaryCounts {
  ohko: number;
  probable: number;
  two: number;
  fatal: number;
  risk: number;
  safe: number;
}

export interface QuickDamageResult {
  mode: "atk" | "def";
  format: "double" | "single";
  rows: QuickDamageRow[];
  summary: string;
  counts: QuickDamageSummaryCounts;
}

export interface BuildDamagePokemonInputOptions {
  pokemonId?: BattleFlexId | null;
  formId?: BattleFlexId | null;
  level?: number;
  natureId?: number | null;
  /** Convenience fallback converted to numeric `natureId` via `natureNameToId`; never sent on the wire. */
  nature?: string;
  abilityId?: BattleFlexId | null;
  abilityOn?: boolean;
  itemId?: BattleFlexId | null;
  gender?: number | string | null;
  evs?: BattleStatsTable;
  ivs?: BattleStatsTable;
  boosts?: BattleStatsTable;
  curHP?: number;
  status?: number | string | null;
  toxicCounter?: number;
  teraType?: number | string | null;
  isDynamaxed?: boolean;
  alliesFainted?: number;
  boostedStat?: number | string | null;
}

function normalizePositiveId(val: BattleFlexId | null | undefined): string | undefined {
  if (val == null || val === "") return undefined;
  const s = String(val).trim();
  if (!/^[1-9]\d*$/.test(s)) return undefined;
  return s;
}

/**
 * Normalizes a frontend member/config object into the pure-ID / numeric-enum
 * `DamagePokemonInput` wire format accepted by `POST /battle/damage`.
 */
export function buildDamagePokemonInput(opts: BuildDamagePokemonInputOptions): DamagePokemonInput {
  const hasNonZeroBoost = Boolean(
    opts.boosts && Object.values(opts.boosts).some((v) => typeof v === "number" && v !== 0),
  );
  const resolvedStatus = statusToId(opts.status);
  const resolvedTeraType =
    typeof opts.teraType === "number"
      ? (opts.teraType > 0 ? opts.teraType : 0)
      : (opts.teraType && opts.teraType !== "none" ? (typeNameToId(opts.teraType) ?? 0) : 0);
  const resolvedGender = genderToId(opts.gender);
  const resolvedBoostedStat = boostedStatToId(opts.boostedStat);
  const resolvedNatureId =
    (opts.natureId && opts.natureId >= 1 && opts.natureId <= 25 ? opts.natureId : undefined) ??
    (opts.nature ? natureNameToId(opts.nature) : undefined) ??
    13;

  return {
    pokemonId: normalizePositiveId(opts.pokemonId) ?? "",
    formId: normalizePositiveId(opts.formId),
    level: Number(opts.level || 50),
    natureId: resolvedNatureId,
    abilityId: normalizePositiveId(opts.abilityId),
    abilityOn: opts.abilityOn ? true : undefined,
    itemId: normalizePositiveId(opts.itemId),
    gender: resolvedGender > 0 ? resolvedGender : undefined,
    evs: opts.evs || {},
    ivs: opts.ivs || {},
    boosts: hasNonZeroBoost ? opts.boosts : undefined,
    curHP: opts.curHP && opts.curHP > 0 ? opts.curHP : undefined,
    status: resolvedStatus > 0 ? resolvedStatus : undefined,
    toxicCounter: resolvedStatus === STATUS_TOX_ID ? opts.toxicCounter : undefined,
    teraType: resolvedTeraType > 0 ? resolvedTeraType : undefined,
    isDynamaxed: opts.isDynamaxed || undefined,
    alliesFainted: opts.alliesFainted && opts.alliesFainted > 0 ? opts.alliesFainted : undefined,
    boostedStat: resolvedBoostedStat > 0 ? resolvedBoostedStat : undefined,
  };
}
