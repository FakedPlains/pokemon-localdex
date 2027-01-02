import test from "node:test";
import assert from "node:assert/strict";

import {
  BoundedUsageCache,
  buildUsageKey,
  readCachedPokemonUsage,
  resolveCachedPokemonUsage,
  storePokemonUsageInCache,
} from "./usageCacheModel.ts";

function makeUsage(formId, rank, abilityName = "浮游") {
  return {
    formId,
    rank,
    seasonId: 7,
    seasonCode: "M-7",
    regulationCode: "M",
    format: "double",
    abilities: [{ id: 1, nameZh: abilityName, rank: 1, usage: 100 }],
    items: [],
    natures: [],
    moves: [],
    spreads: [],
    teammates: [],
  };
}

test("switching from cached base form to cold alternate form returns provisional fallback without marking final hit", () => {
  const cache = new Map();
  const baseUsage = makeUsage(4790, 80, "浮游");
  storePokemonUsageInCache(cache, 479, 4790, "7", "double", baseUsage);

  // Before Wash Rotom (4792) is fetched: optimistic fallback must be marked provisional
  // so DrawerContent renders without skeleton flash yet does NOT lock autoFilledKeyRef.
  const whileCold = resolveCachedPokemonUsage(cache, 479, 4792, "7", "double", 4790);
  assert.equal(whileCold.kind, "provisional");
  assert.equal(whileCold.isFallback, true);
  assert.equal(whileCold.isProvisional, true);
  assert.equal(whileCold.warmFallback, baseUsage);

  // Once Wash Rotom's real usage resolves: returns final non-fallback hit.
  const washUsage = makeUsage(4792, 12, "浮游");
  storePokemonUsageInCache(cache, 479, 4792, "7", "double", washUsage);
  const afterFetch = resolveCachedPokemonUsage(cache, 479, 4792, "7", "double", 4790);
  assert.equal(afterFetch.kind, "hit");
  assert.equal(afterFetch.isFallback, false);
  assert.equal(afterFetch.isProvisional, false);
  assert.equal(afterFetch.usage, washUsage);
});

test("mega/item-bound form cached as null resolves synchronously to confirmed non-provisional fallback", () => {
  const cache = new Map();
  const baseCharizard = makeUsage(600, 15, "猛火");
  storePokemonUsageInCache(cache, 6, 600, "7", "double", baseCharizard);
  storePokemonUsageInCache(cache, 6, 602, "7", "double", null);

  const resolved = resolveCachedPokemonUsage(cache, 6, 602, "7", "double", 600);
  assert.equal(resolved.kind, "hit");
  assert.equal(resolved.isFallback, true);
  assert.equal(resolved.isProvisional, false);
  assert.equal(resolved.usage, baseCharizard);
});

test("unscoped prefetch mirrors concrete formId so non-f default card hits cache without duplicate fetch", () => {
  const cache = new Map();
  const incineroarUsage = makeUsage(7270, 1, "威吓");
  // Non-`-f` card prefetches with formId=null -> writes both :d: and :7270:
  storePokemonUsageInCache(cache, 727, null, "7", "double", incineroarUsage);

  assert.equal(cache.has(buildUsageKey(727, null, "7", "double")), true);
  assert.equal(cache.has(buildUsageKey(727, 7270, "7", "double")), true);

  // Subsequent usePokemonUsage with formId === fallbackFormId === defaultFormId hits immediately.
  const resolved = resolveCachedPokemonUsage(cache, 727, 7270, "7", "double", 7270);
  assert.equal(resolved.kind, "hit");
  assert.equal(resolved.isFallback, false);
  assert.equal(resolved.isProvisional, false);
  assert.equal(resolved.usage, incineroarUsage);
});

test("unscoped prefetch returning null caches species-wide empty so default form skips duplicate request", () => {
  const cache = new Map();
  storePokemonUsageInCache(cache, 10, null, "7", "double", null);

  assert.equal(readCachedPokemonUsage(cache, 10, 100, "7", "double"), null);
  const resolved = resolveCachedPokemonUsage(cache, 10, 100, "7", "double", 100);
  assert.equal(resolved.kind, "hit");
  assert.equal(resolved.usage, null);
  assert.equal(resolved.isFallback, false);
  assert.equal(resolved.isProvisional, false);
});

test("multi-form unscoped prefetch returning top alt form does NOT leak onto default form", () => {
  const cache = new Map();
  const landorusTherian = makeUsage(6451, 3, "威吓");
  storePokemonUsageInCache(cache, 645, null, "7", "double", landorusTherian);

  // Default Incarnate form (6450) must NOT mistakenly inherit Therian (6451) data.
  assert.equal(readCachedPokemonUsage(cache, 645, 6450, "7", "double"), undefined);
  const defaultResolved = resolveCachedPokemonUsage(cache, 645, 6450, "7", "double", 6450);
  assert.equal(defaultResolved.kind, "miss");

  // Switching to Therian (6451) hits the mirrored cache immediately.
  const therianResolved = resolveCachedPokemonUsage(cache, 645, 6451, "7", "double", 6450);
  assert.equal(therianResolved.kind, "hit");
  assert.equal(therianResolved.usage, landorusTherian);
  assert.equal(therianResolved.isFallback, false);
});

test("BoundedUsageCache enforces LRU eviction and TTL expiration", () => {
  let now = 1_000;
  const cache = new BoundedUsageCache(2, 5_000, () => now);
  const u1 = makeUsage(1, 1);
  const u2 = makeUsage(2, 2);
  const u3 = makeUsage(3, 3);

  storePokemonUsageInCache(cache, 1, 1, "7", "double", u1);
  storePokemonUsageInCache(cache, 2, 2, "7", "double", u2);
  // Touch key 1 so key 2 becomes least recently used.
  assert.equal(readCachedPokemonUsage(cache, 1, 1, "7", "double"), u1);
  storePokemonUsageInCache(cache, 3, 3, "7", "double", u3);

  assert.equal(readCachedPokemonUsage(cache, 2, 2, "7", "double"), undefined);
  assert.equal(readCachedPokemonUsage(cache, 1, 1, "7", "double"), u1);
  assert.equal(readCachedPokemonUsage(cache, 3, 3, "7", "double"), u3);

  // Advance clock past TTL -> cached entries expire cleanly.
  now += 5_001;
  assert.equal(readCachedPokemonUsage(cache, 1, 1, "7", "double"), undefined);
  assert.equal(cache.size, 0);
});

test("single-step cache get avoids TTL boundary TOCTOU misclassifying expiry as confirmed null", () => {
  // Clock advances 1ms on every now() call: with ttlMs=2, set() at t=1000 sets expiresAt=1002.
  // Old has()+get() would see has()=true at t=1001, then get()=undefined at t=1002, and ?? null
  // would misreport a confirmed empty usage instead of a cache miss.
  let now = 1_000;
  const tickingClock = () => now++;
  const cache = new BoundedUsageCache(10, 2, tickingClock);
  const usage = makeUsage(250, 5, "静电");

  storePokemonUsageInCache(cache, 25, 250, "7", "double", usage); // consumes t=1000 -> expiresAt=1002

  // First read at t=1001 (< 1002): single get() returns cached usage cleanly.
  assert.equal(readCachedPokemonUsage(cache, 25, 250, "7", "double"), usage);
  // Second read at t=1002 (=== expiresAt): single get() evicts and reports miss (undefined), NOT null.
  assert.equal(readCachedPokemonUsage(cache, 25, 250, "7", "double"), undefined);

  // Repeat for resolveCachedPokemonUsage (direct key & fallback key): expiry must yield kind="miss", not hit(null).
  now = 2_000;
  storePokemonUsageInCache(cache, 25, 250, "7", "double", usage); // expiresAt=2002
  const hit = resolveCachedPokemonUsage(cache, 25, 250, "7", "double", 250); // t=2001 -> hit
  assert.equal(hit.kind, "hit");
  assert.equal(hit.usage, usage);

  const expired = resolveCachedPokemonUsage(cache, 25, 250, "7", "double", 250); // t=2002 -> expired miss
  assert.equal(expired.kind, "miss");
});
