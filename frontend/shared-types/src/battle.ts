/**
 * Shared damage calculation request/response contracts aligned 1:1 with
 * backend/internal/service/battle.go (`POST /api/battle/damage` and `/battle/damage/quick`).
 */

import { natureNameToId } from "./constants.ts";

export type BattleFlexId = string | number;

export type BattleStatsTable = Partial<Record<"hp" | "atk" | "def" | "spa" | "spd" | "spe", number>>;

export interface DamagePokemonOverrides {
  baseStats?: BattleStatsTable;
  types?: string[];
}

export interface DamagePokemonInput {
  pokemonId: BattleFlexId;
  formId?: BattleFlexId;
  level?: number;
  natureId?: number;
  abilityId?: BattleFlexId;
  abilityOn?: boolean;
  itemId?: BattleFlexId;
  gender?: string;
  evs?: BattleStatsTable;
  ivs?: BattleStatsTable;
  boosts?: BattleStatsTable;
  curHP?: number;
  status?: string;
  toxicCounter?: number;
  teraType?: string;
  isDynamaxed?: boolean;
  alliesFainted?: number;
  boostedStat?: string;
  overrides?: DamagePokemonOverrides;
}

export interface DamageMoveOverrides {
  basePower?: number;
  type?: string;
  category?: string;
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
  isSwitching?: "in" | "out";
}

export interface DamageFieldInput {
  gameType?: "singles" | "doubles" | "Singles" | "Doubles" | string;
  weather?: string;
  terrain?: string;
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

export interface DamageCalcResult {
  min: number;
  max: number;
  average: number;
  minPercent: number;
  maxPercent: number;
  defenderHp: number;
  moveType?: string;
  moveCategory?: string;
  koText?: string;
  koTextZh?: string;
  koN?: number;
  koChance?: number | null;
  koGuaranteed?: boolean;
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
  evs?: BattleStatsTable;
  ivs?: BattleStatsTable;
  boosts?: BattleStatsTable;
  curHP?: number;
  status?: string;
  toxicCounter?: number;
  teraType?: string;
  isDynamaxed?: boolean;
  alliesFainted?: number;
}

function normalizePositiveId(val: BattleFlexId | null | undefined): string | undefined {
  if (val == null || val === "") return undefined;
  const s = String(val).trim();
  if (!/^[1-9]\d*$/.test(s)) return undefined;
  return s;
}

/**
 * Normalizes a frontend member/config object into the pure-ID `DamagePokemonInput`
 * wire format accepted by `POST /battle/damage`.
 */
export function buildDamagePokemonInput(opts: BuildDamagePokemonInputOptions): DamagePokemonInput {
  const hasNonZeroBoost = Boolean(
    opts.boosts && Object.values(opts.boosts).some((v) => typeof v === "number" && v !== 0),
  );
  const status = opts.status && opts.status !== "none" ? opts.status : "";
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
    evs: opts.evs || {},
    ivs: opts.ivs || {},
    boosts: hasNonZeroBoost ? opts.boosts : undefined,
    curHP: opts.curHP && opts.curHP > 0 ? opts.curHP : undefined,
    status: status || undefined,
    toxicCounter: status === "tox" ? opts.toxicCounter : undefined,
    teraType: opts.teraType && opts.teraType !== "none" ? opts.teraType : undefined,
    isDynamaxed: opts.isDynamaxed || undefined,
    alliesFainted: opts.alliesFainted && opts.alliesFainted > 0 ? opts.alliesFainted : undefined,
  };
}
