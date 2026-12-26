import test from "node:test";
import assert from "node:assert/strict";

// 为纯 Node 环境提供最小 window / localStorage 桩
const storageMap = new Map();
const dispatchedEvents = [];

globalThis.localStorage = {
  getItem: (k) => (storageMap.has(k) ? storageMap.get(k) : null),
  setItem: (k, v) => { storageMap.set(k, String(v)); },
  removeItem: (k) => { storageMap.delete(k); },
  clear: () => { storageMap.clear(); },
};

globalThis.window = {
  location: { origin: "http://localhost:5173" },
  dispatchEvent: (ev) => { dispatchedEvents.push(ev?.type); },
  addEventListener: () => {},
  removeEventListener: () => {},
};

globalThis.CustomEvent = class CustomEvent {
  constructor(type, init = {}) {
    this.type = type;
    this.detail = init.detail;
  }
};

const {
  normalizeConfigForStorage,
  createTeamMemberSnapshot,
  saveBoxConfig,
  getBox,
  saveTeam,
  getTeams,
  syncMemberToBox,
} = await import("./teamStorage.js");

const {
  clearEntityHydrationCache,
  hydrateConfigs,
  hydrateConfigSync,
  primeEntityCache,
} = await import("./entityHydration.ts");

test("normalizeConfigForStorage strips derived display fields and persists pure IDs only", () => {
  const normalized = normalizeConfigForStorage({
    pokemonId: "25",
    formId: "25",
    nameZh: "皮卡丘",
    formName: "皮卡丘",
    primaryType: "电",
    imageUrl: "https://example.com/pika.png",
    shinyImageUrl: "https://example.com/pika-shiny.png",
    baseStats: { hp: 35, atk: 55, def: 40, spa: 50, spd: 50, spe: 90 },
    itemId: "236",
    itemName: "电气球",
    itemImageUrl: "https://example.com/lightball.png",
    abilityId: "9",
    abilityName: "静电",
    nature: "爽朗",
    moves: ["十万伏特", "电光一闪"],
    _movesInfo: {
      十万伏特: { moveId: 85, type: "电", category: "特殊", power: 90 },
      电光一闪: { moveId: 98, type: "一般", category: "物理", power: 40 },
    },
    level: 50,
    statMode: "classic",
    evs: { hp: 0, atk: 0, def: 0, spa: 252, spd: 4, spe: 252 },
  });

  assert.equal(normalized.pokemonId, 25);
  assert.equal(normalized.formId, 25);
  assert.equal(normalized.itemId, 236);
  assert.equal(normalized.abilityId, 9);
  assert.equal(normalized.natureId, 14); // 爽朗
  assert.deepEqual(normalized.moveIds, [85, 98]);

  // 确保服务端派生字段全部剥离
  assert.equal("nameZh" in normalized, false);
  assert.equal("formName" in normalized, false);
  assert.equal("imageUrl" in normalized, false);
  assert.equal("shinyImageUrl" in normalized, false);
  assert.equal("baseStats" in normalized, false);
  assert.equal("itemName" in normalized, false);
  assert.equal("abilityName" in normalized, false);
  assert.equal("moves" in normalized, false);
  assert.equal("_movesInfo" in normalized, false);
  assert.equal("nature" in normalized, false);
});

test("Strategy 1: team member snapshot is independent and supports sync-back to box", () => {
  storageMap.clear();
  dispatchedEvents.length = 0;

  const boxCfg = saveBoxConfig({
    pokemonId: 6,
    formId: 6,
    itemId: 234,
    abilityId: 66,
    moveIds: [53, 315],
    natureId: 11, // 胆小
    statMode: "classic",
    evs: { spa: 252, spe: 252, hp: 4 },
  });

  const snapshot = createTeamMemberSnapshot(boxCfg, 1);
  assert.equal(snapshot.sourceConfigId, boxCfg.configId);
  assert.ok(snapshot.memberId);

  // 修改队伍快照中的招式并保存队伍
  const team = saveTeam({
    name: "测试队",
    format: "doubles",
    members: [{ ...snapshot, moveIds: [53, 182] }],
  });

  // 验证队伍修改不会静默丢失，也不污染盒子原配置
  const reloadedTeam = getTeams().find((t) => t.teamId === team.teamId);
  assert.deepEqual(reloadedTeam.members[0].moveIds, [53, 182]);
  assert.deepEqual(getBox()[0].moveIds, [53, 315]);

  // 反向同步回盒子
  const syncRes = syncMemberToBox(reloadedTeam.members[0], { createNew: false });
  assert.equal(syncRes.mode, "updated");
  assert.deepEqual(getBox()[0].moveIds, [53, 182]);
});

test("hydrateConfigs coalesces all uncached entity IDs into a single POST /api/resolve-names call and caches results", async () => {
  clearEntityHydrationCache();

  let fetchCount = 0;
  let lastPayload = null;
  const origFetch = globalThis.fetch;

  globalThis.fetch = async (url, init) => {
    fetchCount++;
    lastPayload = JSON.parse(String(init?.body || "{}"));
    return {
      ok: true,
      status: 200,
      json: async () => ({
        code: 0,
        msg: "success",
        data: {
          pokemon: [
            {
              pokemonId: 25,
              formId: 25,
              formType: "default",
              formName: "皮卡丘",
              nameZh: "皮卡丘",
              nameEn: "Pikachu",
              primaryType: "电",
              imageUrl: "https://media.52poke.com/pika.png",
              shinyImageUrl: "https://media.52poke.com/pika-shiny.png",
              baseStats: { hp: 35, atk: 55, def: 40, spa: 50, spd: 50, spe: 90 },
            },
          ],
          items: [{ id: 236, nameZh: "电气球", nameEn: "Light Ball", imageUrl: "https://media.52poke.com/lb.png" }],
          abilities: [{ id: 9, nameZh: "静电", nameEn: "Static" }],
          moves: [
            { id: 85, nameZh: "十万伏特", nameEn: "Thunderbolt", type: "电", category: "特殊", power: 90 },
            { id: 98, nameZh: "电光一闪", nameEn: "Quick Attack", type: "一般", category: "物理", power: 40 },
          ],
        },
      }),
    };
  };

  try {
    const configs = [
      { pokemonId: 25, formId: 25, itemId: 236, abilityId: 9, moveIds: [85, 98], natureId: 14 },
      { pokemonId: 25, formId: 25, itemId: 236, abilityId: 9, moveIds: [85], natureId: 11 },
    ];

    const hydrated = await hydrateConfigs(configs);
    assert.equal(fetchCount, 1);
    // 去重后只查 1 个 formId、1 个 itemId、1 个 abilityId、2 个 moveId
    assert.equal(lastPayload.pokemon.length, 1);
    assert.equal(lastPayload.items.length, 1);
    assert.equal(lastPayload.abilities.length, 1);
    assert.equal(lastPayload.moves.length, 2);

    assert.equal(hydrated[0].nameZh, "皮卡丘");
    assert.equal(hydrated[0].shinyImageUrl, "https://media.52poke.com/pika-shiny.png");
    assert.equal(hydrated[0].itemName, "电气球");
    assert.equal(hydrated[0].abilityName, "静电");
    assert.equal(hydrated[0].nature, "爽朗");
    assert.deepEqual(hydrated[0].moves, ["十万伏特", "电光一闪"]);
    assert.equal(hydrated[0]._movesInfo["十万伏特"].type, "电");

    // 二次水合全部命中缓存，不再发请求
    await hydrateConfigs(configs);
    assert.equal(fetchCount, 1);

    // primeEntityCache 可预热新实体供同步读取
    primeEntityCache({
      abilities: [{ id: 22, nameZh: "威吓", nameEn: "Intimidate" }],
    });
    const syncRes = hydrateConfigSync({ pokemonId: 25, formId: 25, abilityId: 22, natureId: 3 });
    assert.equal(syncRes.abilityName, "威吓");
    assert.equal(syncRes.nature, "固执");
  } finally {
    globalThis.fetch = origFetch;
  }
});
