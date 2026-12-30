import { createRequire } from "node:module";
import { existsSync, readFileSync, statSync, writeFileSync, unlinkSync } from "node:fs";
import { resolve, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = dirname(fileURLToPath(import.meta.url));
const ROOT = resolve(__dirname, "..");
const require = createRequire(resolve(ROOT, "frontend/package.json"));
function loadEsbuild() {
  const candidates = [
    "esbuild",
    resolve(ROOT, "frontend/node_modules/esbuild-loader/node_modules/esbuild"),
    resolve(ROOT, "node_modules/esbuild-loader/node_modules/esbuild"),
  ];
  for (const spec of candidates) {
    try {
      return require(spec);
    } catch {}
  }
  throw new Error("Cannot resolve esbuild; install esbuild or run npm install in frontend/");
}
const { build } = loadEsbuild();
const ENTRY = resolve(ROOT, "scripts/.smogon-entry.tmp.mjs");
const OUT = resolve(ROOT, "backend/internal/battle/smogon_bundle.js");

function resolveCalcImportSpec() {
  const arg = process.argv.find((a) => a.startsWith("--local-calc="));
  const localPath = arg ? arg.slice("--local-calc=".length) : process.env.SMOGON_CALC_SRC;
  if (localPath) {
    const absBase = resolve(process.cwd(), localPath);
    const candidates = [
      resolve(absBase, "src/index.ts"),
      resolve(absBase, "calc/src/index.ts"),
      resolve(absBase, "dist/index.js"),
      absBase,
    ];
    const entry = candidates.find((p) => {
      try {
        return existsSync(p) && statSync(p).isFile();
      } catch {
        return false;
      }
    });
    if (!entry) {
      throw new Error(`Cannot find smogon-calc entry under local path: ${absBase}`);
    }
    const pkgCandidates = [
      resolve(dirname(entry), "../package.json"),
      resolve(absBase, "calc/package.json"),
      resolve(absBase, "package.json"),
    ];
    let version = `local: ${entry}`;
    for (const pkgPath of pkgCandidates) {
      if (existsSync(pkgPath)) {
        try {
          const pkg = JSON.parse(readFileSync(pkgPath, "utf8"));
          if (pkg.version) {
            version = `${pkg.version} (local: ${entry})`;
            break;
          }
        } catch {}
      }
    }
    return { spec: entry, label: version };
  }

  let version = "installed";
  try {
    const pkg = require("@fakedplains/smogon-calc/package.json");
    if (pkg?.version) version = `${pkg.version} (node_modules)`;
  } catch {}
  return { spec: "@fakedplains/smogon-calc", label: version };
}

const calcSource = resolveCalcImportSpec();

const entryCode = `
import { calculate, Pokemon, Move, Field, Generations, toID } from ${JSON.stringify(calcSource.spec)};

function combineMultiHitRolls(hitArrays) {
  var dist = [0];
  for (var h = 0; h < hitArrays.length; h++) {
    var arr = hitArrays[h];
    if (!Array.isArray(arr) || arr.length === 0) continue;
    var next = [];
    for (var i = 0; i < dist.length; i++) {
      for (var j = 0; j < arr.length; j++) {
        next.push(dist[i] + arr[j]);
      }
    }
    next.sort(function(a, b) { return a - b; });
    if (next.length > 256) {
      var sampled = new Array(256);
      sampled[0] = next[0];
      sampled[255] = next[next.length - 1];
      var step = (next.length - 1) / 255;
      for (var k = 1; k < 255; k++) {
        sampled[k] = next[Math.round(k * step)];
      }
      dist = sampled;
    } else {
      dist = next;
    }
  }
  if (dist.length <= 16) return dist;
  var out = new Array(16);
  out[0] = dist[0];
  out[15] = dist[dist.length - 1];
  var stride = (dist.length - 1) / 15;
  for (var m = 1; m < 15; m++) {
    out[m] = dist[Math.round(m * stride)];
  }
  return out;
}

var TYPE_IMMUNITY_ABILITIES = {
  "Levitate": true,
  "Eelevate": true,
  "Earth Eater": true,
  "Flash Fire": true,
  "Well-Baked Body": true,
  "Water Absorb": true,
  "Dry Skin": true,
  "Storm Drain": true,
  "Volt Absorb": true,
  "Lightning Rod": true,
  "Motor Drive": true,
  "Sap Sipper": true,
  "Wonder Guard": true
};

var TRAPPING_MOVES = {
  "Bind": true, "Clamp": true, "Fire Spin": true, "Infestation": true, "Magma Storm": true,
  "Sand Tomb": true, "Thunder Cage": true, "Whirlpool": true, "Wrap": true,
  "G-Max Sandblast": true, "G-Max Centiferno": true
};

function isDefenderGrounded(defender, field, itemsActive) {
  if (field.isGravity || (itemsActive && defender.hasItem("Iron Ball"))) return true;
  return !defender.hasType("Flying") &&
    !defender.hasAbility("Levitate", "Eelevate") &&
    !(itemsActive && defender.hasItem("Air Balloon"));
}

// Mirrors smogon-calc desc.ts getHazards (not exported by index.ts) so backend can verify
// whether entry hazards break full HP for Focus Sash / Sturdy and expose exact hazard damage.
function computeHazards(genObj, defender, field, itemsActive) {
  var damage = 0;
  var texts = [];
  var defenderSide = field.defenderSide || {};
  var maxHP = defender.maxHP();

  if (itemsActive && defender.hasItem("Heavy-Duty Boots")) {
    return { damage: 0, texts: texts };
  }
  if (defenderSide.isSR && !defender.hasAbility("Magic Guard", "Mountaineer")) {
    var rockType = genObj.types.get("rock");
    if (rockType && rockType.effectiveness) {
      var rockEff = (defender.teraType && defender.teraType !== "Stellar")
        ? rockType.effectiveness[defender.teraType]
        : rockType.effectiveness[defender.types[0]] * (defender.types[1] ? rockType.effectiveness[defender.types[1]] : 1);
      if (typeof rockEff === "number" && !isNaN(rockEff)) {
        damage += Math.max(Math.floor((rockEff * maxHP) / 8), 1);
        texts.push("Stealth Rock");
      }
    }
  }
  if (defenderSide.steelsurge && !defender.hasAbility("Magic Guard", "Mountaineer")) {
    var steelType = genObj.types.get("steel");
    if (steelType && steelType.effectiveness) {
      var steelEff = (defender.teraType && defender.teraType !== "Stellar")
        ? steelType.effectiveness[defender.teraType]
        : steelType.effectiveness[defender.types[0]] * (defender.types[1] ? steelType.effectiveness[defender.types[1]] : 1);
      if (typeof steelEff === "number" && !isNaN(steelEff)) {
        damage += Math.max(Math.floor((steelEff * maxHP) / 8), 1);
        texts.push("Steelsurge");
      }
    }
  }
  if (isDefenderGrounded(defender, field, itemsActive) && !defender.hasAbility("Magic Guard")) {
    if (defenderSide.spikes === 1) {
      damage += Math.floor(maxHP / 8);
      texts.push(genObj.num === 2 ? "Spikes" : "1 layer of Spikes");
    } else if (defenderSide.spikes === 2) {
      damage += Math.floor(maxHP / 6);
      texts.push("2 layers of Spikes");
    } else if (defenderSide.spikes === 3) {
      damage += Math.floor(maxHP / 4);
      texts.push("3 layers of Spikes");
    }
  }
  if (isNaN(damage)) damage = 0;
  return { damage: damage, texts: texts };
}

// Mirrors smogon-calc desc.ts getEndOfTurn (positive = recovery, negative = damage).
function computeEndOfTurn(genObj, attacker, defender, move, field, itemsActive) {
  var damage = 0;
  var texts = [];
  var maxHP = defender.maxHP();
  var genNum = genObj.num;
  var defenderSide = field.defenderSide || {};
  var attackerSide = field.attackerSide || {};

  var loseItem = move.named("Knock Off") && !defender.hasAbility("Sticky Hold");
  var healBlock = move.named("Psychic Noise") && !(
    attacker.hasAbility("Sheer Force") ||
    (itemsActive && defender.hasItem("Covert Cloak")) ||
    defender.hasAbility("Shield Dust", "Aroma Veil")
  );

  if (field.hasWeather("Sun", "Harsh Sunshine")) {
    if (defender.hasAbility("Dry Skin", "Solar Power")) {
      damage -= Math.floor(maxHP / 8);
      texts.push(defender.ability + " damage");
    }
  } else if (field.hasWeather("Rain", "Heavy Rain") && !healBlock) {
    if (defender.hasAbility("Dry Skin")) {
      damage += Math.floor(maxHP / 8);
      texts.push("Dry Skin recovery");
    } else if (defender.hasAbility("Rain Dish")) {
      damage += Math.floor(maxHP / 16);
      texts.push("Rain Dish recovery");
    }
  } else if (field.hasWeather("Sand")) {
    if (
      !defender.hasType("Rock", "Ground", "Steel") &&
      !defender.hasAbility("Magic Guard", "Overcoat", "Sand Force", "Sand Rush", "Sand Veil") &&
      !(itemsActive && defender.hasItem("Safety Goggles"))
    ) {
      damage -= Math.floor(maxHP / (genNum === 2 ? 8 : 16));
      texts.push("sandstorm damage");
    }
  } else if (field.hasWeather("Hail", "Snow")) {
    if (defender.hasAbility("Ice Body") && !healBlock) {
      damage += Math.floor(maxHP / 16);
      texts.push("Ice Body recovery");
    } else if (
      !defender.hasType("Ice") &&
      !defender.hasAbility("Magic Guard", "Overcoat", "Snow Cloak") &&
      !(itemsActive && defender.hasItem("Safety Goggles")) &&
      field.hasWeather("Hail")
    ) {
      damage -= Math.floor(maxHP / 16);
      texts.push("hail damage");
    }
  }

  if (itemsActive && !loseItem) {
    if (defender.hasItem("Leftovers") && !healBlock) {
      damage += Math.floor(maxHP / 16);
      texts.push("Leftovers recovery");
    } else if (defender.hasItem("Black Sludge")) {
      if (defender.hasType("Poison")) {
        if (!healBlock) {
          damage += Math.floor(maxHP / 16);
          texts.push("Black Sludge recovery");
        }
      } else if (!defender.hasAbility("Magic Guard", "Klutz")) {
        damage -= Math.floor(maxHP / 8);
        texts.push("Black Sludge damage");
      }
    } else if (defender.hasItem("Sticky Barb") && !defender.hasAbility("Magic Guard", "Klutz")) {
      damage -= Math.floor(maxHP / 8);
      texts.push("Sticky Barb damage");
    }
  }

  if (defenderSide.isSeeded && !defender.hasAbility("Magic Guard")) {
    damage -= Math.floor(maxHP / (genNum === 0 || genNum >= 2 ? 8 : 16));
    texts.push("Leech Seed damage");
  }
  if (defenderSide.isNightmared && !defender.hasAbility("Magic Guard")) {
    damage -= Math.floor(maxHP / 4);
    texts.push("Nightmare damage");
  }
  if (attackerSide.isSeeded && !attacker.hasAbility("Magic Guard")) {
    var seedRec = Math.floor(attacker.maxHP() / (genNum === 0 || genNum >= 2 ? 8 : 16));
    if (itemsActive && defender.hasItem("Big Root")) seedRec = Math.trunc((seedRec * 5324) / 4096);
    if (attacker.hasAbility("Liquid Ooze")) {
      damage -= seedRec;
      texts.push("Liquid Ooze damage");
    } else if (!healBlock) {
      damage += seedRec;
      texts.push("Leech Seed recovery");
    }
  }
  if (field.hasTerrain("Grassy") && isDefenderGrounded(defender, field, itemsActive) && !healBlock) {
    damage += Math.floor(maxHP / 16);
    texts.push("Grassy Terrain recovery");
  }

  var toxicCounter = 0;
  if (defender.hasStatus("psn")) {
    if (defender.hasAbility("Poison Heal")) {
      if (!healBlock) {
        damage += Math.floor(maxHP / 8);
        texts.push("Poison Heal");
      }
    } else if (!defender.hasAbility("Magic Guard")) {
      damage -= Math.floor(maxHP / (genNum === 1 ? 16 : 8));
      texts.push("poison damage");
    }
  } else if (defender.hasStatus("tox")) {
    if (defender.hasAbility("Poison Heal")) {
      if (!healBlock) {
        damage += Math.floor(maxHP / 8);
        texts.push("Poison Heal");
      }
    } else if (!defender.hasAbility("Magic Guard")) {
      toxicCounter = defender.toxicCounter > 0 ? defender.toxicCounter : 1;
      texts.push("toxic damage");
    }
  } else if (defender.hasStatus("brn")) {
    if (defender.hasAbility("Heatproof")) {
      damage -= Math.floor(maxHP / (genNum === 0 || genNum > 6 ? 32 : 16));
      texts.push("reduced burn damage");
    } else if (!defender.hasAbility("Magic Guard")) {
      damage -= Math.floor(maxHP / (genNum < 2 || genNum > 6 ? 16 : 8));
      texts.push("burn damage");
    }
  } else if (
    (defender.hasStatus("slp") || defender.hasAbility("Comatose")) &&
    attacker.hasAbility("Bad Dreams") &&
    !defender.hasAbility("Magic Guard")
  ) {
    damage -= Math.floor(maxHP / 8);
    texts.push("Bad Dreams");
  }

  if (!defender.hasAbility("Magic Guard") && TRAPPING_MOVES[move.name] && (genNum === 0 || genNum > 1)) {
    if (attacker.hasItem("Binding Band")) {
      damage -= Math.floor(maxHP / (genNum === 0 || genNum > 5 ? 6 : 8));
    } else {
      damage -= Math.floor(maxHP / (genNum === 0 || genNum > 5 ? 8 : 16));
    }
    texts.push("trapping damage");
  }
  if (defenderSide.isSaltCured && !defender.hasAbility("Magic Guard")) {
    var isWaterOrSteel = defender.hasType("Water", "Steel");
    var scDiv = genNum === 0 ? (isWaterOrSteel ? 8 : 16) : (isWaterOrSteel ? 4 : 8);
    damage -= Math.floor(maxHP / scDiv);
    texts.push("Salt Cure");
  }
  if (
    !defender.hasType("Fire") && !defender.hasAbility("Magic Guard") &&
    move.named("Fire Pledge (Grass Pledge Boosted)", "Grass Pledge (Fire Pledge Boosted)")
  ) {
    damage -= Math.floor(maxHP / 8);
    texts.push("Sea of Fire damage");
  }
  if (!defender.hasAbility("Magic Guard") && !defender.hasType("Grass") && (defenderSide.vinelash || move.named("G-Max Vine Lash"))) {
    damage -= Math.floor(maxHP / 6);
    texts.push("Vine Lash damage");
  }
  if (!defender.hasAbility("Magic Guard") && !defender.hasType("Fire") && (defenderSide.wildfire || move.named("G-Max Wildfire"))) {
    damage -= Math.floor(maxHP / 6);
    texts.push("Wildfire damage");
  }
  if (!defender.hasAbility("Magic Guard") && !defender.hasType("Water") && (defenderSide.cannonade || move.named("G-Max Cannonade"))) {
    damage -= Math.floor(maxHP / 6);
    texts.push("Cannonade damage");
  }
  if (!defender.hasAbility("Magic Guard") && !defender.hasType("Rock") && (defenderSide.volcalith || move.named("G-Max Volcalith"))) {
    damage -= Math.floor(maxHP / 6);
    texts.push("Volcalith damage");
  }

  return { damage: damage, texts: texts, toxicCounter: toxicCounter };
}

function extractRecovery(result, attackerHp) {
  try {
    var rec = result.recovery("%");
    if (!rec || !rec.text || !Array.isArray(rec.recovery)) return null;
    var minHp = Number(rec.recovery[0]) || 0;
    var maxHp = Number(rec.recovery[1]) || 0;
    if (minHp === 0 && maxHp === 0) return null;
    return {
      min: minHp,
      max: maxHp,
      minPercent: attackerHp > 0 ? Number(((minHp / attackerHp) * 100).toFixed(1)) : 0,
      maxPercent: attackerHp > 0 ? Number(((maxHp / attackerHp) * 100).toFixed(1)) : 0,
      text: rec.text
    };
  } catch (e) {
    return null;
  }
}

function extractRecoil(result, minDmg, maxDmg, attackerHp, defenderCurHp) {
  try {
    var rec = result.recoil("%");
    if (!rec || !rec.text) return null;
    var move = result.move;
    var genNum = result.gen.num;
    var kind = move.hasCrashDamage ? "crash" : (move.struggleRecoil ? "struggle" : "recoil");
    var minHp = 0;
    var maxHp = 0;
    var minPct = 0;
    var maxPct = 0;

    if (move.recoil) {
      var ratio = move.recoil[0] / move.recoil[1];
      var capMin = Math.min(minDmg, defenderCurHp);
      var capMax = Math.min(maxDmg, defenderCurHp);
      minHp = capMin > 0 ? Math.max(Math.round(capMin * ratio), 1) : 0;
      maxHp = capMax > 0 ? Math.max(Math.round(capMax * ratio), 1) : 0;
      minPct = attackerHp > 0 ? Number(((minHp / attackerHp) * 100).toFixed(1)) : 0;
      maxPct = attackerHp > 0 ? Number(((maxHp / attackerHp) * 100).toFixed(1)) : 0;
    } else if (move.mindBlownRecoil) {
      // Upstream desc.ts swaps 24/50 for '%' notation; normalize to accurate 50% max HP.
      minHp = maxHp = Math.round(attackerHp / 2);
      minPct = maxPct = 50;
    } else if (move.struggleRecoil) {
      minHp = maxHp = genNum === 4 ? Math.floor(attackerHp / 4) : Math.round(attackerHp / 4);
      minPct = maxPct = 25;
    } else if (move.hasCrashDamage) {
      if (genNum === 1) {
        minHp = maxHp = 1;
        minPct = maxPct = attackerHp > 0 ? Number(((1 / attackerHp) * 100).toFixed(1)) : 0;
      } else if (rec.recoil === 0) {
        minHp = maxHp = 0;
        minPct = maxPct = 0;
      } else if (Array.isArray(rec.recoil)) {
        minPct = Number(rec.recoil[0]) || 0;
        maxPct = Number(rec.recoil[1]) || 0;
        minHp = Math.round((attackerHp * minPct) / 100);
        maxHp = Math.round((attackerHp * maxPct) / 100);
      } else if (genNum === 4 && result.defender.hasType("Ghost")) {
        minHp = maxHp = Math.floor(result.defender.maxHP() / 2);
        minPct = maxPct = Number(rec.recoil) || (attackerHp > 0 ? Number(((minHp / attackerHp) * 100).toFixed(1)) : 0);
      } else {
        minHp = maxHp = Math.floor(attackerHp / 2);
        minPct = maxPct = 50;
      }
    }
    return {
      kind: kind,
      min: minHp,
      max: maxHp,
      minPercent: minPct,
      maxPercent: maxPct,
      text: rec.text
    };
  } catch (e) {
    return null;
  }
}

// Upstream smogon/damage-calc (#805) removed standalone *-Gmax species entries in favor of
// isDynamaxed: "gmax" + overrideMove: species.canGigantamax on the base species.
function normalizeGmaxSide(genObj, nameEn, opts) {
  var nextOpts = opts ? Object.assign({}, opts) : {};
  if (nameEn && !genObj.species.get(toID(nameEn)) && /-Gmax$/i.test(nameEn)) {
    var baseName = nameEn.replace(/-Gmax$/i, "");
    if (genObj.species.get(toID(baseName))) {
      nextOpts.isDynamaxed = "gmax";
      return { nameEn: baseName, opts: nextOpts };
    }
  }
  return { nameEn: nameEn, opts: nextOpts };
}

function calcSingleTypeEffectiveness(genObj, move, moveType, defType, isGhostRevealed, isGravity, isRingTarget, weather) {
  if (!defType || defType === "???") return 1;
  if (isGhostRevealed && defType === "Ghost" && (moveType === "Normal" || moveType === "Fighting")) {
    return 1;
  }
  if ((isGravity || move.name === "Thousand Arrows") && defType === "Flying" && moveType === "Ground") {
    return 1;
  }
  if (move.name === "Freeze-Dry" && defType === "Water") {
    return 2;
  }
  if (move.name === "Nihil Light" && defType === "Fairy") {
    return 1;
  }
  var moveTypeEntry = genObj.types.get(toID(moveType));
  var eff = 1;
  if (moveTypeEntry && moveTypeEntry.effectiveness && moveTypeEntry.effectiveness[defType] !== undefined) {
    eff = moveTypeEntry.effectiveness[defType];
  }
  if (eff === 0 && isRingTarget) {
    eff = 1;
  }
  if (move.name === "Flying Press") {
    var flyingEntry = genObj.types.get("flying");
    if (flyingEntry && flyingEntry.effectiveness && flyingEntry.effectiveness[defType] !== undefined) {
      eff *= flyingEntry.effectiveness[defType];
    }
  }
  if (weather === "Strong Winds" && defType === "Flying" && eff > 1) {
    eff = 1;
  }
  return eff;
}

function runCalc(payloadJson) {
  var req = JSON.parse(payloadJson);
  var gen = req.generation;
  var genObj = Generations.get(gen);

  var hasMoveBP = req.moveOpts && req.moveOpts.overrides && req.moveOpts.overrides.basePower !== undefined;
  if (!req.moveNameEn || (!genObj.moves.get(toID(req.moveNameEn)) && !hasMoveBP)) {
    throw new Error('招式 "' + (req.moveNameEn || '') + '" 在当前世代不可用');
  }

  var atkSide = normalizeGmaxSide(genObj, req.atkNameEn, req.attackerOpts);
  var defSide = normalizeGmaxSide(genObj, req.defNameEn, req.defenderOpts);
  var attacker = new Pokemon(gen, atkSide.nameEn, atkSide.opts);
  var defender = new Pokemon(gen, defSide.nameEn, defSide.opts);

  if (!attacker.rawStats) {
    throw new Error('攻击方宝可梦 "' + (req.atkDisplayName || '') + '" 无法识别（英文名解析为 "' + req.atkNameEn + '"）');
  }
  if (!defender.rawStats) {
    throw new Error('防守方宝可梦 "' + (req.defDisplayName || '') + '" 无法识别（英文名解析为 "' + req.defNameEn + '"）');
  }

  var moveOpts = req.moveOpts ? Object.assign({}, req.moveOpts) : {};
  delete moveOpts.species;
  if (attacker.isDynamaxed === "gmax" || moveOpts.useMax === "gmax") {
    moveOpts.useMax = "gmax";
    if (!moveOpts.overrideMove && attacker.species && attacker.species.canGigantamax) {
      moveOpts.overrideMove = attacker.species.canGigantamax;
    }
  }
  var move = new Move(gen, req.moveNameEn, moveOpts);

  var field = new Field(req.fieldOpts || {});
  var result = calculate(gen, attacker, defender, move, field);

  var range = result.range();
  var min = range[0];
  var max = range[1];
  // Use result.attacker/defender.maxHP() & curHP() so Dynamax scaling and partial curHP stay exact.
  var attackerHp = (typeof result.attacker.maxHP === "function" ? result.attacker.maxHP() : 0) || (result.attacker.rawStats && result.attacker.rawStats.hp) || 0;
  var defenderHp = (typeof result.defender.maxHP === "function" ? result.defender.maxHP() : 0) || (result.defender.rawStats && result.defender.rawStats.hp) || 0;
  var defenderCurHp = (typeof result.defender.curHP === "function" ? result.defender.curHP() : 0) || defenderHp;
  var defenderAtFullHp = defenderHp > 0 && defenderCurHp === defenderHp;

  var moveHits = move.hits || 1;
  var damageRolls = [];
  if (Array.isArray(result.damage)) {
    if (Array.isArray(result.damage[0])) {
      moveHits = result.damage.length;
      damageRolls = combineMultiHitRolls(result.damage);
    } else if (result.damage.length < 16 && (move.hits || 1) > 1) {
      // Fixed multi-hit damage array (e.g., 2-5 hits dealing fixed 1 HP each)
      moveHits = result.damage.length;
      var fixedSum = 0;
      for (var fi = 0; fi < result.damage.length; fi++) fixedSum += result.damage[fi];
      damageRolls = [fixedSum];
    } else {
      damageRolls = result.damage;
    }
  } else {
    damageRolls = [result.damage];
  }

  var sum = 0;
  for (var i = 0; i < damageRolls.length; i++) sum += damageRolls[i];
  var average = damageRolls.length > 0
    ? Number((sum / damageRolls.length).toFixed(1))
    : Number(((min + max) / 2).toFixed(1));

  var minPercent = defenderHp > 0 ? Number(((min / defenderHp) * 100).toFixed(1)) : 0;
  var maxPercent = defenderHp > 0 ? Number(((max / defenderHp) * 100).toFixed(1)) : 0;

  var description = "";
  try {
    description = result.fullDesc();
  } catch (e) {
    description = min + " - " + max + " (" + minPercent + "% - " + maxPercent + "%)";
  }

  var koText = "";
  var koN = 0;
  var koChance = null;
  var koGuaranteed = false;
  try {
    var ko = result.kochance();
    if (ko) {
      if (ko.text) koText = ko.text;
      if (typeof ko.n === "number" && ko.n > 0) koN = ko.n;
      if (typeof ko.chance === "number") {
        koChance = ko.chance;
        koGuaranteed = ko.chance === 1;
      }
    }
  } catch (e) {
    koText = "";
  }

  var rawDesc = result.rawDesc || {};
  var moveType = rawDesc.moveType || move.type;
  var movePower = Number(rawDesc.moveBP || (result.move && result.move.bp) || move.bp || 0);
  var defenderTypes = (result.defender.teraType && result.defender.teraType !== "Stellar")
    ? [result.defender.teraType]
    : (result.defender.types || []).filter(Boolean);

  var itemsActive = !field.isMagicRoom && !(result.defender.hasAbility("Klutz") && !result.attacker.hasAbility("Neutralizing Gas"));
  var typeEffectiveness = 1;
  try {
    var isGhostRevealed = Boolean(
      attacker.hasAbility("Scrappy", "Mind's Eye") ||
      (field.defenderSide && field.defenderSide.isForesight)
    );
    var isGravity = Boolean(field.isGravity || (itemsActive && defender.hasItem("Iron Ball")));
    var isRingTarget = Boolean(itemsActive && defender.hasItem("Ring Target"));
    if (moveType === "Stellar") {
      typeEffectiveness = result.defender.teraType ? 2 : 1;
    } else {
      for (var j = 0; j < defenderTypes.length; j++) {
        typeEffectiveness *= calcSingleTypeEffectiveness(
          result.gen, move, moveType, defenderTypes[j], isGhostRevealed, isGravity, isRingTarget, field.weather
        );
      }
    }
    if (
      max === 0 &&
      move.category !== "Status" &&
      ((rawDesc.defenderAbility && TYPE_IMMUNITY_ABILITIES[rawDesc.defenderAbility]) ||
        rawDesc.defenderItem === "Air Balloon")
    ) {
      typeEffectiveness = 0;
    }
    if (rawDesc.defenderAbility === "Tera Shell" && typeEffectiveness >= 1 && max > 0) {
      typeEffectiveness = 0.5;
    }
  } catch (e) {
    typeEffectiveness = 1;
  }

  var hasStab = Boolean(
    attacker.hasOriginalType(moveType) ||
    (attacker.teraType === moveType && attacker.teraType !== "Stellar")
  );

  var recovery = extractRecovery(result, attackerHp);
  var recoil = extractRecoil(result, min, max, attackerHp, defenderCurHp);
  var hazards = { damage: 0, texts: [] };
  var eot = { damage: 0, texts: [], toxicCounter: 0 };
  try {
    hazards = computeHazards(result.gen, result.defender, result.field, itemsActive);
    eot = computeEndOfTurn(result.gen, result.attacker, result.defender, result.move, result.field, itemsActive);
  } catch (e) {
    hazards = { damage: 0, texts: [] };
    eot = { damage: 0, texts: [], toxicCounter: 0 };
  }

  return JSON.stringify({
    min: min,
    max: max,
    average: average,
    minPercent: minPercent,
    maxPercent: maxPercent,
    attackerHp: attackerHp,
    defenderHp: defenderHp,
    defenderCurHp: defenderCurHp,
    defenderAtFullHp: defenderAtFullHp,
    description: description,
    damageRolls: damageRolls,
    rawDesc: rawDesc,
    moveType: moveType,
    moveCategory: move.category || "",
    movePower: movePower,
    moveHits: moveHits,
    attackerTypes: (result.attacker.types || []).filter(Boolean),
    defenderTypes: result.defender.types || [],
    typeEffectiveness: typeEffectiveness,
    hasStab: hasStab,
    koText: koText,
    koN: koN,
    koChance: koChance,
    koGuaranteed: koGuaranteed,
    recovery: recovery,
    recoil: recoil,
    hazardDamage: hazards.damage,
    hazardTexts: hazards.texts,
    eotDamage: eot.damage,
    eotTexts: eot.texts,
    toxicCounter: eot.toxicCounter
  });
}

globalThis.__localdexCalc = runCalc;
`;

const smogonTsShimPlugin = {
  name: "smogon-ts-shim",
  setup(buildApi) {
    buildApi.onLoad({ filter: /calc[\\/]src[\\/]index\.ts$/ }, (args) => {
      const contents = readFileSync(args.path, "utf8").replace(
        "const Acalculate = exports.calculate;",
        "const Acalculate = undefined;"
      );
      return { contents, loader: "ts" };
    });
  },
};

writeFileSync(ENTRY, entryCode, "utf8");
try {
  await build({
    entryPoints: [ENTRY],
    outfile: OUT,
    nodePaths: [resolve(ROOT, "frontend/node_modules")],
    plugins: [smogonTsShimPlugin],
    bundle: true,
    minify: true,
    format: "iife",
    target: ["es2017"],
    platform: "neutral",
    mainFields: ["module", "main"],
    define: {
      "process.env.NODE_ENV": '"production"',
    },
  });
  console.log(`Built smogon bundle (${calcSource.label}):`, OUT);
} finally {
  try {
    unlinkSync(ENTRY);
  } catch {}
}
