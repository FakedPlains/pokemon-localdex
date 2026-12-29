import test from "node:test";
import assert from "node:assert/strict";

import {
  ApiError,
  clearApiCache,
  getCachedApiData,
  unifiedApi,
} from "./api.ts";

function makeJsonResponse(payload, status = 200) {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: async () => payload,
    text: async () => JSON.stringify(payload),
  };
}

test("unifiedApi caches GET responses and exposes synchronous getCachedApiData", async () => {
  clearApiCache();
  const originalFetch = globalThis.fetch;
  let calls = 0;

  globalThis.fetch = async () => {
    calls += 1;
    return makeJsonResponse({ code: 0, msg: "success", data: { list: [{ id: 1 }] } });
  };

  try {
    assert.equal(getCachedApiData("/moves?limit=50&offset=0"), undefined);

    const first = await unifiedApi("/moves?limit=50&offset=0");
    assert.deepEqual(first.data, { list: [{ id: 1 }] });
    assert.equal(calls, 1);

    // Synchronous read hits immediately without touching fetch.
    assert.deepEqual(getCachedApiData("/moves?limit=50&offset=0"), { list: [{ id: 1 }] });

    const second = await unifiedApi("/moves?limit=50&offset=0");
    assert.deepEqual(second.data, { list: [{ id: 1 }] });
    assert.equal(calls, 1);

    // bypassCache skips cache and performs a fresh request.
    await unifiedApi("/moves?limit=50&offset=0", { bypassCache: true });
    assert.equal(calls, 2);

    // Selective prefix clearing only evicts matching paths.
    clearApiCache("/abilities");
    assert.deepEqual(getCachedApiData("/moves?limit=50&offset=0"), { list: [{ id: 1 }] });
    clearApiCache("/moves");
    assert.equal(getCachedApiData("/moves?limit=50&offset=0"), undefined);
  } finally {
    globalThis.fetch = originalFetch;
    clearApiCache();
  }
});

test("unifiedApi deduplicates concurrent GETs and isolates per-caller AbortSignal", async () => {
  clearApiCache();
  const originalFetch = globalThis.fetch;
  let calls = 0;
  let resolveFetch;
  let sharedSignal;

  globalThis.fetch = async (_url, init) => {
    calls += 1;
    sharedSignal = init?.signal;
    return new Promise((resolve, reject) => {
      resolveFetch = resolve;
      init?.signal?.addEventListener("abort", () => {
        reject(new DOMException("Aborted", "AbortError"));
      });
    });
  };

  try {
    const c1 = new AbortController();
    const c2 = new AbortController();

    const p1 = unifiedApi("/pokemon/25/summary", { signal: c1.signal });
    const p2 = unifiedApi("/pokemon/25/summary", { signal: c2.signal });

    assert.equal(calls, 1);

    // Caller 1 aborts, but Caller 2 is still subscribed -> underlying fetch MUST stay alive.
    c1.abort();
    await assert.rejects(p1, (err) => err?.name === "AbortError");
    assert.equal(sharedSignal.aborted, false);

    resolveFetch(makeJsonResponse({ code: 0, msg: "success", data: { id: 25, nameZh: "皮卡丘" } }));
    const res2 = await p2;
    assert.deepEqual(res2.data, { id: 25, nameZh: "皮卡丘" });
    assert.deepEqual(getCachedApiData("/pokemon/25/summary"), { id: 25, nameZh: "皮卡丘" });
  } finally {
    globalThis.fetch = originalFetch;
    clearApiCache();
  }
});

test("unifiedApi aborts shared fetch when all concurrent callers abort", async () => {
  clearApiCache();
  const originalFetch = globalThis.fetch;
  let sharedSignal;

  globalThis.fetch = async (_url, init) => {
    sharedSignal = init?.signal;
    return new Promise((_resolve, reject) => {
      init?.signal?.addEventListener("abort", () => {
        reject(new DOMException("Aborted", "AbortError"));
      });
    });
  };

  try {
    const c1 = new AbortController();
    const c2 = new AbortController();
    const p1 = unifiedApi("/field-effects", { signal: c1.signal });
    const p2 = unifiedApi("/field-effects", { signal: c2.signal });

    c1.abort();
    assert.equal(sharedSignal.aborted, false);
    c2.abort();
    assert.equal(sharedSignal.aborted, true);

    await assert.rejects(p1, (err) => err?.name === "AbortError");
    await assert.rejects(p2, (err) => err?.name === "AbortError");
    assert.equal(getCachedApiData("/field-effects"), undefined);
  } finally {
    globalThis.fetch = originalFetch;
    clearApiCache();
  }
});

test("unifiedApi never caches POST mutations or non-zero business errors", async () => {
  clearApiCache();
  const originalFetch = globalThis.fetch;
  let calls = 0;

  globalThis.fetch = async (url, init) => {
    calls += 1;
    if (String(url).includes("/error-case")) {
      return makeJsonResponse({ code: 50000, msg: "服务繁忙", data: null });
    }
    assert.equal(init?.method, "POST");
    return makeJsonResponse({ code: 0, msg: "success", data: { ok: calls } });
  };

  try {
    await assert.rejects(
      unifiedApi("/error-case"),
      (err) => err instanceof ApiError && err.code === 50000,
    );
    assert.equal(getCachedApiData("/error-case"), undefined);

    const post1 = await unifiedApi("/battle/damage", { method: "POST", body: JSON.stringify({}) });
    const post2 = await unifiedApi("/battle/damage", { method: "POST", body: JSON.stringify({}) });
    assert.deepEqual(post1.data, { ok: 2 });
    assert.deepEqual(post2.data, { ok: 3 });
  } finally {
    globalThis.fetch = originalFetch;
    clearApiCache();
  }
});
