import test from "node:test";
import assert from "node:assert/strict";
import { focusActionFeedback } from "../apps/web/lib/action-feedback.mjs";

function fixture({
  top = 1200,
  bottom = 1260,
  height = bottom - top,
  reduced = false,
  viewport,
} = {}) {
  const calls = [];
  let frame;
  const environment = {
    innerHeight: 800,
    visualViewport: viewport,
    requestAnimationFrame(callback) {
      frame = callback;
      return 1;
    },
    cancelAnimationFrame(id) {
      assert.equal(id, 1);
      frame = undefined;
    },
    matchMedia(query) {
      assert.equal(query, "(prefers-reduced-motion: reduce)");
      return { matches: reduced };
    },
  };
  const element = {
    isConnected: true,
    focus(options) {
      calls.push(["focus", options]);
    },
    getBoundingClientRect() {
      return { top, bottom, height };
    },
    scrollIntoView(options) {
      calls.push(["scroll", options]);
    },
  };
  return {
    element,
    environment,
    calls,
    paint() {
      const callback = frame;
      frame = undefined;
      callback?.();
    },
  };
}

for (const [position, top, bottom] of [
  ["below", 1200, 1260],
  ["above", -800, -740],
]) {
  test(`an action result ${position} the viewport receives focus and becomes visible`, () => {
    const f = fixture({ top, bottom });
    focusActionFeedback(f.element, f.environment);
    assert.deepEqual(f.calls, [], "wait for the committed result");
    f.paint();
    assert.deepEqual(f.calls, [
      ["focus", { preventScroll: true }],
      ["scroll", { block: "center", inline: "nearest", behavior: "smooth" }],
    ]);
  });
}

test("an already visible or sticky result is focused without moving the page", () => {
  const f = fixture({ top: 50, bottom: 110 });
  focusActionFeedback(f.element, f.environment);
  f.paint();
  assert.deepEqual(f.calls, [["focus", { preventScroll: true }]]);
});

test("reduced motion makes offscreen feedback visible without smooth animation", () => {
  const f = fixture({ reduced: true });
  focusActionFeedback(f.element, f.environment);
  f.paint();
  assert.equal(f.calls[1][1].behavior, "instant");
});

test("long results reveal the start of the message", () => {
  const f = fixture({ top: -100, bottom: 1000 });
  focusActionFeedback(f.element, f.environment);
  f.paint();
  assert.equal(f.calls[1][1].block, "start");
});

test("a soft keyboard uses the visible viewport rather than the layout height", () => {
  const f = fixture({
    top: 500,
    bottom: 560,
    viewport: { offsetTop: 80, height: 400 },
  });
  focusActionFeedback(f.element, f.environment);
  f.paint();
  assert.equal(f.calls[1][0], "scroll");
  const visible = fixture({
    top: 120,
    bottom: 180,
    viewport: { offsetTop: 80, height: 400 },
  });
  focusActionFeedback(visible.element, visible.environment);
  visible.paint();
  assert.equal(visible.calls.length, 1);
});

test("replaced feedback cancels stale focus before the next paint", () => {
  const f = fixture();
  const cleanup = focusActionFeedback(f.element, f.environment);
  cleanup();
  f.paint();
  assert.deepEqual(f.calls, []);
});

test("leaving the page before the result paints never focuses a detached notice", () => {
  const f = fixture();
  focusActionFeedback(f.element, f.environment);
  f.element.isConnected = false;
  f.paint();
  assert.deepEqual(f.calls, []);
});
