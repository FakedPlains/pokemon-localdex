import { useCallback, useMemo, useState } from "react";
import { DEFAULT_BOOSTS } from "./damageConstants";

export type DamageSideValues = {
  curHP: number;
  abilityOn: boolean;
  status: string;
  toxicCounter: number;
  stealthRock: boolean;
  spikes: number;
  steelsurge: boolean;
  reflect: boolean;
  lightScreen: boolean;
  auroraVeil: boolean;
  protect: boolean;
  helpingHand: boolean;
  tailwind: boolean;
  friendGuard: boolean;
  boost: Record<string, number>;
  switchingOut: boolean;
  seeded: boolean;
  nightmared: boolean;
  saltCured: boolean;
  foresight: boolean;
  charge: boolean;
  fireBoost: boolean;
  flowerGift: boolean;
  powerTrick: boolean;
  steelySpirit: boolean;
  battery: boolean;
  powerSpot: boolean;
  isDynamaxed: boolean;
  alliesFainted: number;
};

export function countActiveSideModifiers(values: DamageSideValues): number {
  let count = 0;
  if (values.status && values.status !== "none") count++;
  if (values.stealthRock) count++;
  if (values.spikes > 0) count++;
  if (values.steelsurge) count++;
  if (values.reflect) count++;
  if (values.lightScreen) count++;
  if (values.auroraVeil) count++;
  if (values.protect) count++;
  if (values.helpingHand) count++;
  if (values.tailwind) count++;
  if (values.friendGuard) count++;
  if (values.switchingOut) count++;
  if (values.seeded) count++;
  if (values.nightmared) count++;
  if (values.saltCured) count++;
  if (values.foresight) count++;
  if (values.charge) count++;
  if (values.fireBoost) count++;
  if (values.flowerGift) count++;
  if (values.powerTrick) count++;
  if (values.steelySpirit) count++;
  if (values.battery) count++;
  if (values.powerSpot) count++;
  if (values.isDynamaxed) count++;
  if (values.alliesFainted > 0) count++;
  return count;
}

export default function useDamageSideState() {
  const [curHP, setCurHP] = useState(0);
  const [abilityOn, setAbilityOn] = useState(false);
  const [status, setStatus] = useState("none");
  const [toxicCounter, setToxicCounter] = useState(0);
  const [stealthRock, setStealthRock] = useState(false);
  const [spikes, setSpikes] = useState(0);
  const [steelsurge, setSteelsurge] = useState(false);
  const [reflect, setReflect] = useState(false);
  const [lightScreen, setLightScreen] = useState(false);
  const [auroraVeil, setAuroraVeil] = useState(false);
  const [protect, setProtect] = useState(false);
  const [helpingHand, setHelpingHand] = useState(false);
  const [tailwind, setTailwind] = useState(false);
  const [friendGuard, setFriendGuard] = useState(false);
  const [boost, setBoost] = useState<Record<string, number>>({ ...DEFAULT_BOOSTS });
  const [switchingOut, setSwitchingOut] = useState(false);
  const [seeded, setSeeded] = useState(false);
  const [nightmared, setNightmared] = useState(false);
  const [saltCured, setSaltCured] = useState(false);
  const [foresight, setForesight] = useState(false);
  const [charge, setCharge] = useState(false);
  const [fireBoost, setFireBoost] = useState(false);
  const [flowerGift, setFlowerGift] = useState(false);
  const [powerTrick, setPowerTrick] = useState(false);
  const [steelySpirit, setSteelySpirit] = useState(false);
  const [battery, setBattery] = useState(false);
  const [powerSpot, setPowerSpot] = useState(false);
  const [isDynamaxed, setIsDynamaxed] = useState(false);
  const [alliesFainted, setAlliesFainted] = useState(0);

  const onBoostChange = useCallback((key: string, val: number) => {
    setBoost((prev) => ({ ...prev, [key]: Math.max(-6, Math.min(6, val)) }));
  }, []);

  const clearBattleSpecials = useCallback(() => {
    setIsDynamaxed(false);
    setAlliesFainted(0);
  }, []);

  const resetAll = useCallback(() => {
    setCurHP(0);
    setAbilityOn(false);
    setStatus("none");
    setToxicCounter(0);
    setStealthRock(false);
    setSpikes(0);
    setSteelsurge(false);
    setReflect(false);
    setLightScreen(false);
    setAuroraVeil(false);
    setProtect(false);
    setHelpingHand(false);
    setTailwind(false);
    setFriendGuard(false);
    setBoost({ ...DEFAULT_BOOSTS });
    setSwitchingOut(false);
    setSeeded(false);
    setNightmared(false);
    setSaltCured(false);
    setForesight(false);
    setCharge(false);
    setFireBoost(false);
    setFlowerGift(false);
    setPowerTrick(false);
    setSteelySpirit(false);
    setBattery(false);
    setPowerSpot(false);
    setIsDynamaxed(false);
    setAlliesFainted(0);
  }, []);

  const replaceValues = useCallback((next: DamageSideValues) => {
    setCurHP(next.curHP);
    setAbilityOn(Boolean(next.abilityOn));
    setStatus(next.status);
    setToxicCounter(next.toxicCounter);
    setStealthRock(next.stealthRock);
    setSpikes(next.spikes);
    setSteelsurge(next.steelsurge);
    setReflect(next.reflect);
    setLightScreen(next.lightScreen);
    setAuroraVeil(next.auroraVeil);
    setProtect(next.protect);
    setHelpingHand(next.helpingHand);
    setTailwind(next.tailwind);
    setFriendGuard(next.friendGuard);
    setBoost({ ...DEFAULT_BOOSTS, ...next.boost });
    setSwitchingOut(next.switchingOut);
    setSeeded(next.seeded);
    setNightmared(Boolean(next.nightmared));
    setSaltCured(next.saltCured);
    setForesight(next.foresight);
    setCharge(Boolean(next.charge));
    setFireBoost(Boolean(next.fireBoost));
    setFlowerGift(next.flowerGift);
    setPowerTrick(next.powerTrick);
    setSteelySpirit(next.steelySpirit);
    setBattery(next.battery);
    setPowerSpot(next.powerSpot);
    setIsDynamaxed(next.isDynamaxed);
    setAlliesFainted(next.alliesFainted);
  }, []);

  const values = useMemo<DamageSideValues>(() => ({
    curHP,
    abilityOn,
    status,
    toxicCounter,
    stealthRock,
    spikes,
    steelsurge,
    reflect,
    lightScreen,
    auroraVeil,
    protect,
    helpingHand,
    tailwind,
    friendGuard,
    boost,
    switchingOut,
    seeded,
    nightmared,
    saltCured,
    foresight,
    charge,
    fireBoost,
    flowerGift,
    powerTrick,
    steelySpirit,
    battery,
    powerSpot,
    isDynamaxed,
    alliesFainted,
  }), [
    curHP,
    abilityOn,
    status,
    toxicCounter,
    stealthRock,
    spikes,
    steelsurge,
    reflect,
    lightScreen,
    auroraVeil,
    protect,
    helpingHand,
    tailwind,
    friendGuard,
    boost,
    switchingOut,
    seeded,
    nightmared,
    saltCured,
    foresight,
    charge,
    fireBoost,
    flowerGift,
    powerTrick,
    steelySpirit,
    battery,
    powerSpot,
    isDynamaxed,
    alliesFainted,
  ]);

  const panelProps = {
    status, setStatus,
    toxicCounter, setToxicCounter,
    stealthRock, setStealthRock,
    spikes, setSpikes,
    steelsurge, setSteelsurge,
    reflect, setReflect,
    lightScreen, setLightScreen,
    auroraVeil, setAuroraVeil,
    protect, setProtect,
    helpingHand, setHelpingHand,
    tailwind, setTailwind,
    friendGuard, setFriendGuard,
    switchingOut, setSwitchingOut,
    seeded, setSeeded,
    nightmared, setNightmared,
    saltCured, setSaltCured,
    foresight, setForesight,
    charge, setCharge,
    fireBoost, setFireBoost,
    flowerGift, setFlowerGift,
    powerTrick, setPowerTrick,
    steelySpirit, setSteelySpirit,
    battery, setBattery,
    powerSpot, setPowerSpot,
    isDynamaxed, setIsDynamaxed,
    alliesFainted, setAlliesFainted,
  };

  return {
    values,
    panelProps,
    recalcKey: JSON.stringify(values),
    setCurHP,
    setAbilityOn,
    onBoostChange,
    clearBattleSpecials,
    resetAll,
    replaceValues,
  };
}
