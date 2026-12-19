import { test } from "node:test";
import assert from "node:assert/strict";
import {
  CAPTURE_POLL_INTERVAL,
  createCapturePolling,
  hasPendingCaptures,
} from "../src/features/library/capture-polling.js";
import { createLifecycle } from "../src/lib/lifecycle.js";

function setup({ hidden = false } = {}) {
  const timers = new Map();
  let sequence = 0;
  const lifecycle = createLifecycle({
    setTimeout(handler, delay) {
      timers.set(++sequence, { handler, delay });
      return sequence;
    },
    clearTimeout(id) {
      timers.delete(id);
    },
  });
  const env = { timers, refreshes: 0, hidden };
  env.polling = createCapturePolling({
    lifecycle,
    refresh: () => env.refreshes++,
    isHidden: () => env.hidden,
  });
  env.fire = () => {
    const [[id, timer]] = timers;
    timers.delete(id);
    timer.handler();
  };
  return env;
}

test("pending captures are any queued or processing link counted by stats", () => {
  assert.equal(hasPendingCaptures({ pending: 2 }), true);
  assert.equal(hasPendingCaptures({ pending: 0, failed: 3 }), false);
  assert.equal(hasPendingCaptures({}), false);
  assert.equal(hasPendingCaptures(null), false);
});

test("polls every interval while captures are pending", () => {
  const env = setup();
  assert.equal(env.polling.update({ pending: 1 }), true);
  assert.equal(env.timers.size, 1);
  assert.equal([...env.timers.values()][0].delay, CAPTURE_POLL_INTERVAL);
  env.fire();
  assert.equal(env.refreshes, 1);
  assert.equal(env.polling.active, false);
  env.polling.update({ pending: 1 });
  assert.equal(env.timers.size, 1);
});

test("waits for the next delayed retry instead of polling an unchanged library", () => {
  const env = setup();
  env.polling.update({ pending: 3, captureWait: 1800 });
  assert.equal([...env.timers.values()][0].delay, 1800000);
  // A capture that runs or is due, or a server without the hint, polls as usual.
  env.polling.update({ pending: 3, captureWait: 0 });
  assert.equal([...env.timers.values()][0].delay, CAPTURE_POLL_INTERVAL);
  env.polling.update({ pending: 3, captureWait: 2 });
  assert.equal([...env.timers.values()][0].delay, CAPTURE_POLL_INTERVAL);
});

test("stops polling once every capture is terminal", () => {
  const env = setup();
  env.polling.update({ pending: 1 });
  env.fire();
  assert.equal(env.polling.update({ pending: 0, failed: 1 }), false);
  assert.equal(env.timers.size, 0);
  assert.equal(env.polling.active, false);
});

test("never polls an idle library and resumes when a capture is enqueued", () => {
  const env = setup();
  env.polling.update({ pending: 0 });
  env.polling.update({ pending: 0 });
  assert.equal(env.timers.size, 0);
  assert.equal(env.refreshes, 0);
  // A save or re-capture refreshes the library, whose stats report new work.
  assert.equal(env.polling.update({ pending: 1 }), true);
  assert.equal(env.timers.size, 1);
});

test("a refresh replaces the scheduled poll instead of stacking timers", () => {
  const env = setup();
  env.polling.update({ pending: 2 });
  env.polling.update({ pending: 1 });
  assert.equal(env.timers.size, 1);
});

test("hidden pages and explicit stops do not poll", () => {
  const env = setup({ hidden: true });
  assert.equal(env.polling.update({ pending: 1 }), false);
  assert.equal(env.timers.size, 0);
  env.hidden = false;
  env.polling.update({ pending: 1 });
  env.polling.stop();
  env.polling.stop();
  assert.equal(env.timers.size, 0);
  assert.equal(env.polling.active, false);
});
