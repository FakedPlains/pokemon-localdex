import test from "node:test";
import assert from "node:assert/strict";

import {
  convertStatsForModeSwitch,
  getPresetModeSwitchSkip,
} from "./statCalcModel.ts";

test("manual mode switch converts SP <-> EV and syncs nature in both directions", () => {
  const toClassic = convertStatsForModeSwitch({
    targetMode: "classic",
    evs: { hp: 0, atk: 0, def: 0, spa: 0, spd: 0, spe: 0 },
    nature: "认真",
    sps: { hp: 2, atk: 32, def: 0, spa: 0, spd: 0, spe: 32 },
    champNature: "爽朗",
    skip: null,
  });
  assert.equal(toClassic.nature, "爽朗");
  assert.equal(toClassic.level, 50);
  assert.equal(toClassic.ivs.hp, 31);
  assert.equal(toClassic.evs.atk, 252);
  assert.equal(toClassic.evs.spe, 252);
  assert.equal(toClassic.evs.hp, 4);

  const backToChampions = convertStatsForModeSwitch({
    targetMode: "champions",
    evs: { hp: 4, atk: 252, def: 0, spa: 0, spd: 0, spe: 252 },
    nature: "固执",
    sps: { hp: 0, atk: 0, def: 0, spa: 0, spd: 0, spe: 0 },
    champNature: "认真",
    skip: null,
  });
  assert.equal(backToChampions.champNature, "固执");
  assert.deepEqual(backToChampions.sps, { hp: 1, atk: 32, def: 0, spa: 0, spd: 0, spe: 32 });
});

test("preset applied in classic mode only skips preset-owned fields on the auto-switch to champions", () => {
  // Full mainstream preset (nature + sps) skips both on classic -> champions auto-switch
  const fullSkip = getPresetModeSwitchSkip(
    { nature: "内敛", sps: { hp: 2, atk: 0, def: 0, spa: 32, spd: 0, spe: 32 } },
    "classic",
  );
  assert.deepEqual(fullSkip, { skipSps: true, skipNature: true });
  const fullResult = convertStatsForModeSwitch({
    targetMode: "champions",
    evs: { hp: 252, atk: 0, def: 252, spa: 0, spd: 4, spe: 0 },
    nature: "大胆",
    sps: { hp: 2, atk: 0, def: 0, spa: 32, spd: 0, spe: 32 },
    champNature: "内敛",
    skip: fullSkip,
  });
  assert.deepEqual(fullResult, {});

  // Spread-only preset skips SP conversion but still syncs classic nature into champNature
  const spreadSkip = getPresetModeSwitchSkip(
    { sps: { hp: 2, atk: 32, def: 0, spa: 0, spd: 0, spe: 32 } },
    "classic",
  );
  assert.deepEqual(spreadSkip, { skipSps: true, skipNature: false });
  const spreadResult = convertStatsForModeSwitch({
    targetMode: "champions",
    evs: { hp: 252, atk: 0, def: 252, spa: 0, spd: 4, spe: 0 },
    nature: "固执",
    sps: { hp: 2, atk: 32, def: 0, spa: 0, spd: 0, spe: 32 },
    champNature: "认真",
    skip: spreadSkip,
  });
  assert.equal(spreadResult.sps, undefined);
  assert.equal(spreadResult.champNature, "固执");

  // Nature-only preset skips champNature overwrite but converts classic EVs -> SPs
  const natureSkip = getPresetModeSwitchSkip({ nature: "胆小" }, "classic");
  assert.deepEqual(natureSkip, { skipSps: false, skipNature: true });
  const natureResult = convertStatsForModeSwitch({
    targetMode: "champions",
    evs: { hp: 4, atk: 0, def: 0, spa: 252, spd: 0, spe: 252 },
    nature: "大胆",
    sps: { hp: 0, atk: 0, def: 0, spa: 0, spd: 0, spe: 0 },
    champNature: "胆小",
    skip: natureSkip,
  });
  assert.equal(natureResult.champNature, undefined);
  assert.deepEqual(natureResult.sps, { hp: 1, atk: 0, def: 0, spa: 32, spd: 0, spe: 32 });
});

test("presets applied in champions mode or with preserveMode=true do not suppress later mode switches", () => {
  assert.equal(
    getPresetModeSwitchSkip(
      { nature: "爽朗", sps: { hp: 2, atk: 32, def: 0, spa: 0, spd: 0, spe: 32 } },
      "champions",
    ),
    null,
  );
  assert.equal(
    getPresetModeSwitchSkip(
      { nature: "爽朗", spsPatch: { spe: 20 }, preserveMode: true },
      "classic",
    ),
    null,
  );
});
