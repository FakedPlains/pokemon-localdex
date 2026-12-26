import assert from "node:assert/strict";
import test from "node:test";

// Lightweight in-memory browser storage + event shim for Node unit tests
function installBrowserShims() {
  const store = new Map();
  const dispatched = [];
  globalThis.localStorage = {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => { store.set(k, String(v)); },
    removeItem: (k) => { store.delete(k); },
    clear: () => { store.clear(); },
  };
  globalThis.CustomEvent = class CustomEvent {
    constructor(type, init = {}) {
      this.type = type;
      this.detail = init.detail;
    }
  };
  globalThis.window = {
    dispatchEvent: (ev) => {
      dispatched.push(ev.type);
      return true;
    },
  };
  return { store, dispatched };
}

const shims = installBrowserShims();
const {
  BOX_KEY,
  TEAMS_KEY,
  normalizeConfigForStorage,
  createTeamMemberSnapshot,
  getBox,
  saveBoxConfig,
  deleteBoxConfig,
  getTeams,
  saveTeam,
} = await import("./teamStorage.js");

test("normalizeConfigForStorage strips server-derived display fields and keeps pure numeric IDs", () => {
  const normalized = normalizeConfigForStorage({
    pokemonId: "25",
    formId: "2501",
    nameZh: "皮卡丘",
    imageUrl: "https://example.com/pikachu.png",
    itemId: "502",
    itemName: "气势披带",
    abilityId: "9",
    abilityName: "静电",
    moves: ["十万伏特", "电光一闪"],
    _movesInfo: {
      十万伏特: { moveId: 85, type: "电" },
      电光一闪: { moveId: 98, type: "一般" },
    },
    nature: "胆小",
    teraType: "电",
    level: 50,
    statMode: "champions",
    sps: { hp: 0, atk: 0, def: 0, spa: 32, spd: 2, spe: 32 },
  }, { now: 1700000000000 });

  assert.equal(normalized.pokemonId, 25);
  assert.equal(normalized.formId, 2501);
  assert.equal(normalized.itemId, 502);
  assert.equal(normalized.abilityId, 9);
  assert.deepEqual(normalized.moveIds, [85, 98]);
  assert.equal(normalized.level, 50);
  assert.equal(normalized.statMode, "champions");
  assert.equal(normalized.nameZh, undefined);
  assert.equal(normalized.imageUrl, undefined);
  assert.equal(normalized.itemName, undefined);
  assert.equal(normalized.abilityName, undefined);
  assert.equal(normalized.createdAt, 1700000000000);
  assert.equal(normalized.updatedAt, 1700000000000);
  assert.ok(normalized.configId);
});

test("saveBoxConfig / deleteBoxConfig persist to localStorage and emit box change events", () => {
  shims.store.clear();
  shims.dispatched.length = 0;

  const saved = saveBoxConfig({ pokemonId: 6, formId: 601, level: 50, configName: "首发喷火龙" });
  assert.ok(saved?.configId);
  assert.equal(getBox().length, 1);
  assert.equal(getBox()[0].configName, "首发喷火龙");
  assert.ok(shims.dispatched.includes("localdex-box-changed"));

  // Updating existing config preserves createdAt
  const updated = saveBoxConfig({ ...saved, level: 100 });
  assert.equal(getBox().length, 1);
  assert.equal(updated.createdAt, saved.createdAt);
  assert.equal(getBox()[0].level, 100);

  deleteBoxConfig(saved.configId);
  assert.equal(getBox().length, 0);
  assert.ok(shims.store.has(BOX_KEY));
});

test("createTeamMemberSnapshot creates decoupled member snapshots and saveTeam persists teams", () => {
  shims.store.clear();
  shims.dispatched.length = 0;

  const boxEntry = saveBoxConfig({ pokemonId: 149, formId: 14901, level: 50 });
  const snap = createTeamMemberSnapshot(boxEntry, 1);
  assert.ok(snap.memberId);
  assert.equal(snap.slot, 1);
  assert.equal(snap.sourceConfigId, boxEntry.configId);
  assert.equal(snap.configId, undefined);

  const team = saveTeam({
    name: "双打测试队",
    format: "doubles",
    members: [snap],
  });
  assert.ok(team.teamId);
  assert.equal(getTeams().length, 1);
  assert.equal(getTeams()[0].members.length, 1);
  assert.ok(shims.store.has(TEAMS_KEY));
  assert.ok(shims.dispatched.includes("localdex-teams-changed"));
});
