import test from "node:test";
import assert from "node:assert/strict";

import {
  createBidirectionalCoordinator,
  createLatestRequestGuard,
  isAbortError,
} from "./latestRequest.ts";

test("createLatestRequestGuard aborts previous request and enforces latest-win", () => {
  const guard = createLatestRequestGuard();

  const req1 = guard.next();
  assert.equal(req1.isCurrent(), true);
  assert.equal(req1.signal.aborted, false);

  const req2 = guard.next();
  assert.equal(req1.signal.aborted, true);
  assert.equal(req1.isCurrent(), false);
  assert.equal(guard.isCurrent(req1.seq), false);
  assert.equal(req2.isCurrent(), true);
  assert.equal(req2.signal.aborted, false);

  guard.invalidate();
  assert.equal(req2.signal.aborted, true);
  assert.equal(req2.isCurrent(), false);
});

test("isAbortError recognizes AbortError objects and ignores other errors", () => {
  const domErr = new DOMException("Aborted", "AbortError");
  const err = new Error("Aborted");
  err.name = "AbortError";

  assert.equal(isAbortError(domErr), true);
  assert.equal(isAbortError(err), true);
  assert.equal(isAbortError(new Error("Network error")), false);
  assert.equal(isAbortError(null), false);
  assert.equal(isAbortError("AbortError"), false);
});

test("createBidirectionalCoordinator allows concurrent down and up fetches without deadlocking", () => {
  const coord = createBidirectionalCoordinator();
  const epoch = coord.beginSession();

  const first = coord.startFirst(epoch);
  assert.ok(first);
  // While first load is active, neither down nor up should start
  assert.equal(coord.startDown(), null);
  assert.equal(coord.startUp(), null);
  first.finish();

  // Start down and up concurrently — both succeed and stay current
  const down = coord.startDown();
  const up = coord.startUp();
  assert.ok(down);
  assert.ok(up);
  assert.equal(down.isCurrent(), true);
  assert.equal(up.isCurrent(), true);
  assert.equal(down.signal.aborted, false);
  assert.equal(up.signal.aborted, false);

  // Duplicate trigger in same direction is blocked synchronously
  assert.equal(coord.startDown(), null);
  assert.equal(coord.startUp(), null);

  // Down finishes while up is still running -> down lock releases, up remains active
  down.finish();
  assert.deepEqual(coord.getLocks(), { first: false, down: false, up: true });
  assert.equal(up.isCurrent(), true);

  // Down can immediately trigger again while up is still running
  const down2 = coord.startDown();
  assert.ok(down2);

  up.finish();
  down2.finish();
  assert.deepEqual(coord.getLocks(), { first: false, down: false, up: false });
});

test("createBidirectionalCoordinator session reset aborts in-flight down/up and unlocks cleanly", () => {
  const coord = createBidirectionalCoordinator();
  coord.beginSession();

  const down = coord.startDown();
  const up = coord.startUp();
  assert.ok(down);
  assert.ok(up);

  // Filter change / reset starts new session
  const nextEpoch = coord.beginSession();
  assert.equal(down.signal.aborted, true);
  assert.equal(up.signal.aborted, true);
  assert.equal(down.isCurrent(), false);
  assert.equal(up.isCurrent(), false);
  assert.deepEqual(coord.getLocks(), { first: false, down: false, up: false });

  // New session starts first load; finishing stale requests must NOT unlock new session
  const first = coord.startFirst(nextEpoch);
  assert.ok(first);
  down.finish();
  up.finish();
  assert.deepEqual(coord.getLocks(), { first: true, down: false, up: false });

  first.finish();
  assert.deepEqual(coord.getLocks(), { first: false, down: false, up: false });
});
