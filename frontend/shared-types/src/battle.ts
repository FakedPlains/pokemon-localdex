/**
 * Shared damage calculation request/response contracts aligned 1:1 with
 * backend/internal/battle/types.go (`POST /api/battle/damage` and `/battle/damage/batch`).
 */

export type BattleFlexId = string | number;

export type BattleStatsTable = Partial<Record<"hp" | "atk" | "def" | "spa" | "spd" | "spe", number>>;

export interface DamagePokemonOverrides {
  baseStats?: BattleStatsTable;
  types?: string[];
}

export interface DamagePokemonInput {
  pokemonId?: BattleFlexId;
  formId?: BattleFlexId;
  name?: string;
  level?: number;
  nature?: string;
  abilityId?: BattleFlexId;
  ability?: string;
  abilityOn?: boolean;
  itemId?: BattleFlexId;
  item?: string;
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
  id?: BattleFlexId;
  name?: string;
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

export interface DamageBatchRequest {
  items: DamageCalcRequest[];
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
  description: string;
  descriptionZh: string;
  damageRolls: number[];
  breakdown: DamageBreakdown;
}

export interface DamageBatchItemResult {
  data?: DamageCalcResult;
  error?: string;
}

export interface BuildDamagePokemonInputOptions {
  pokemonId?: BattleFlexId | null;
  formId?: BattleFlexId | null;
  name?: string;
  level?: number;
  nature?: string;
  abilityId?: BattleFlexId | null;
  ability?: string;
  itemId?: BattleFlexId | null;
  item?: string;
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

/**
 * Normalizes a frontend member/config object into the shared `DamagePokemonInput`
 * wire format used by both `/battle/damage` and `/battle/damage/batch`.
 */
export function buildDamagePokemonInput(opts: BuildDamagePokemonInputOptions): DamagePokemonInput {
  const hasNonZeroBoost = Boolean(
    opts.boosts && Object.values(opts.boosts).some((v) => typeof v === "number" && v !== 0),
  );
  const status = opts.status && opts.status !== "none" ? opts.status : "";
  return {
    pokemonId: opts.pokemonId != null && opts.pokemonId !== "" ? String(opts.pokemonId) : "",
    formId: opts.formId != null && opts.formId !== "" ? String(opts.formId) : "",
    name: opts.name || "",
    level: Number(opts.level || 50),
    nature: opts.nature || "认真",
    abilityId: opts.abilityId != null && opts.abilityId !== "" ? String(opts.abilityId) : "",
    ability: opts.ability || "",
    itemId: opts.itemId != null && opts.itemId !== "" ? String(opts.itemId) : "",
    item: opts.item || "",
    evs: opts.evs || {},
    ivs: opts.ivs || {},
    boosts: hasNonZeroBoost ? opts.boosts : undefined,
    curHP: opts.curHP && opts.curHP > 0 ? opts.curHP : undefined,
    status,
    toxicCounter: status === "tox" ? opts.toxicCounter : undefined,
    teraType: opts.teraType && opts.teraType !== "none" ? opts.teraType : undefined,
    isDynamaxed: opts.isDynamaxed || undefined,
    alliesFainted: opts.alliesFainted && opts.alliesFainted > 0 ? opts.alliesFainted : undefined,
  };
}
