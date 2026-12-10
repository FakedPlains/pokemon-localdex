import { createRequire } from "node:module";
import { existsSync, readFileSync, writeFileSync, unlinkSync } from "node:fs";
import { resolve, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = dirname(fileURLToPath(import.meta.url));
const ROOT = resolve(__dirname, "..");
const require = createRequire(resolve(ROOT, "frontend/package.json"));
const { build } = require("esbuild");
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
    const entry = candidates.find((p) => existsSync(p) && !p.endsWith("/calc") && !p.endsWith("/damage-calc"));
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
import { calculate, Pokemon, Move, Field } from ${JSON.stringify(calcSource.spec)};

function runCalc(payloadJson) {
  var req = JSON.parse(payloadJson);
  var gen = req.generation;

  var attacker = new Pokemon(gen, req.atkNameEn, req.attackerOpts || {});
  var defender = new Pokemon(gen, req.defNameEn, req.defenderOpts || {});
  var move = new Move(gen, req.moveNameEn, req.moveOpts || {});

  if (!attacker.rawStats) {
    throw new Error('攻击方宝可梦 "' + (req.atkDisplayName || '') + '" 无法识别（英文名解析为 "' + req.atkNameEn + '"）');
  }
  if (!defender.rawStats) {
    throw new Error('防守方宝可梦 "' + (req.defDisplayName || '') + '" 无法识别（英文名解析为 "' + req.defNameEn + '"）');
  }

  var field = new Field(req.fieldOpts || {});
  var result = calculate(gen, attacker, defender, move, field);

  var range = result.range();
  var min = range[0];
  var max = range[1];
  var defenderHp = defender.originalCurHP || (defender.rawStats && defender.rawStats.hp) || 0;

  var damageRolls = [];
  if (Array.isArray(result.damage)) {
    if (Array.isArray(result.damage[0])) {
      damageRolls = result.damage[0];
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
  try {
    var ko = result.kochance();
    if (ko && ko.text) koText = ko.text;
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
    var typeChart = result.gen.types;
    var moveTypeEntry = typeChart.get(String(moveType).toLowerCase().replace(/\\s/g, ""));
    if (moveTypeEntry && moveTypeEntry.effectiveness) {
      for (var j = 0; j < defenderTypes.length; j++) {
        var defType = defenderTypes[j];
        if (!defType || defType === "???") continue;
        var eff = moveTypeEntry.effectiveness[defType];
        if (eff !== undefined) typeEffectiveness *= eff;
      }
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
    defenderTypes: result.defender.types || [],
    typeEffectiveness: typeEffectiveness,
    hasStab: hasStab,
    koText: koText
  });
}

globalThis.__localdexCalc = runCalc;
`;

const smogonTsShimPlugin = {
  name: "smogon-ts-shim",
  setup(buildApi) {
    buildApi.onLoad({ filter: /calc\/src\/index\.ts$/ }, (args) => {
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
