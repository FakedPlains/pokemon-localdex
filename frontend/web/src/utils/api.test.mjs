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

test("unifiedApi maps gateway HTML error pages and invalid JSON payloads to concise ApiError", async () => {
  clearApiCache();
  const originalFetch = globalThis.fetch;

  try {
    // 1. Cloudflare 530 HTML error page must never leak raw HTML into ApiError.message.
    globalThis.fetch = async () => ({
      ok: false,
      status: 530,
      headers: new Headers({ "content-type": "text/html; charset=utf-8" }),
      text: async () => "<!DOCTYPE html><html><body>Cloudflare 530 Origin DNS Error</body></html>",
      json: async () => {
        throw new SyntaxError("Unexpected token <");
      },
    });
    await assert.rejects(
      unifiedApi("/pokemon?limit=10", { bypassCache: true }),
      (err) =>
        err instanceof ApiError &&
        err.status === 530 &&
        err.code === 50300 &&
        !err.message.includes("<html") &&
        err.message.includes("服务暂时不可用"),
    );

    // 2. HTTP 429 non-JSON rate limit response maps to TOO_MANY_REQUESTS (42900).
    globalThis.fetch = async () => ({
      ok: false,
      status: 429,
      headers: new Headers({ "content-type": "text/plain" }),
      text: async () => "Too Many Requests",
      json: async () => {
        throw new SyntaxError("not json");
      },
    });
    await assert.rejects(
      unifiedApi("/pokemon?limit=10", { bypassCache: true }),
      (err) =>
        err instanceof ApiError &&
        err.status === 429 &&
        err.code === 42900 &&
        err.message.includes("过于频繁"),
    );

    // 3. HTTP 200 with text/html body throws ApiError instead of SyntaxError.
    globalThis.fetch = async () => ({
      ok: true,
      status: 200,
      headers: new Headers({ "content-type": "text/html" }),
      text: async () => "<html>maintenance</html>",
      json: async () => {
        throw new SyntaxError("Unexpected token <");
      },
    });
    await assert.rejects(
      unifiedApi("/pokemon?limit=10", { bypassCache: true }),
      (err) => err instanceof ApiError && err.code === 50000 && err.message.includes("格式异常"),
    );

    // 4. HTTP 200 with application/json Content-Type but malformed JSON throws ApiError.
    globalThis.fetch = async () => ({
      ok: true,
      status: 200,
      headers: new Headers({ "content-type": "application/json" }),
      json: async () => {
        throw new SyntaxError("Unexpected end of JSON input");
      },
    });
    await assert.rejects(
      unifiedApi("/pokemon?limit=10", { bypassCache: true }),
      (err) => err instanceof ApiError && err.code === 50000 && err.message.includes("格式异常"),
    );
  } finally {
    globalThis.fetch = originalFetch;
    clearApiCache();
  }
});
