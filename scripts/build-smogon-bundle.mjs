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

// Thin Goja JSON bridge: all battle mechanics and Result derivations live in @fakedplains/smogon-calc.
const entryCode = `
import { calculate, Pokemon, Move, Field, Generations, toID } from ${JSON.stringify(calcSource.spec)};

// Adapt DB *-Gmax form names (removed as standalone species in upstream #805) to base species + gmax flag.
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
  var attackerHp = result.attacker.maxHP();
  var defenderHp = result.defender.maxHP();
  var defenderCurHp = result.defender.curHP();
  var defenderAtFullHp = defenderHp > 0 && defenderCurHp === defenderHp;

  var moveHits = result.move.hits || 1;
  if (Array.isArray(result.damage)) {
    if (Array.isArray(result.damage[0]) || (result.damage.length < 16 && moveHits > 1)) {
      moveHits = result.damage.length;
    }
  }

  var damageRolls = result.combinedRolls(16);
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
  var hazards = result.hazards();
  var eot = result.endOfTurn();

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
    moveType: rawDesc.moveType || result.move.type,
    moveCategory: result.move.category || "",
    movePower: Number(rawDesc.moveBP || result.move.bp || 0),
    moveHits: moveHits,
    attackerTypes: (result.attacker.types || []).filter(Boolean),
    defenderTypes: result.defender.types || [],
    typeEffectiveness: result.typeEffectiveness(),
    hasStab: result.hasStab(),
    koText: koText,
    koN: koN,
    koChance: koChance,
    koGuaranteed: koGuaranteed,
    recovery: result.recoverySummary(),
    recoil: result.recoilSummary(),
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
