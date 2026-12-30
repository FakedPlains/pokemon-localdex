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
  // Use defender.maxHP() (not originalCurHP) so percentages match result.fullDesc() even with partial curHP or Dynamax.
  var defenderHp = (typeof defender.maxHP === "function" ? defender.maxHP() : 0) || (defender.rawStats && defender.rawStats.hp) || 0;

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
  var defenderTypes = (result.defender.teraType && result.defender.teraType !== "Stellar")
    ? [result.defender.teraType]
    : (result.defender.types || []).filter(Boolean);

  var typeEffectiveness = 1;
  try {
    var isGhostRevealed = Boolean(
      attacker.hasAbility("Scrappy", "Mind's Eye") ||
      (field.defenderSide && field.defenderSide.isForesight)
    );
    var itemsActive = !field.isMagicRoom && !defender.hasAbility("Klutz");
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

  return JSON.stringify({
    min: min,
    max: max,
    average: average,
    minPercent: minPercent,
    maxPercent: maxPercent,
    defenderHp: defenderHp,
    description: description,
    damageRolls: damageRolls,
    rawDesc: rawDesc,
    moveType: moveType,
    moveCategory: move.category || "",
    moveHits: moveHits,
    attackerTypes: (result.attacker.types || []).filter(Boolean),
    defenderTypes: result.defender.types || [],
    typeEffectiveness: typeEffectiveness,
    hasStab: hasStab,
    koText: koText,
    koN: koN,
    koChance: koChance,
    koGuaranteed: koGuaranteed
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
