import assert from "node:assert/strict";
import { afterEach, describe, it } from "node:test";
import { scrollBehavior } from "../src/lib/motion.ts";

const origWindow = globalThis.window;

afterEach(() => {
  if (origWindow === undefined) delete globalThis.window;
  else globalThis.window = origWindow;
});

describe("scrollBehavior", () => {
  it('returns "auto" when prefers-reduced-motion is reduce', () => {
    let seenQuery = "";
    globalThis.window = {
      matchMedia: (q) => {
        seenQuery = q;
        return { matches: true };
      },
    };
    assert.equal(scrollBehavior(), "auto");
    assert.equal(seenQuery, "(prefers-reduced-motion: reduce)");
  });

  it('returns "smooth" when prefers-reduced-motion is no-preference', () => {
    globalThis.window = { matchMedia: () => ({ matches: false }) };
    assert.equal(scrollBehavior(), "smooth");
  });

  it('returns "smooth" without throwing when window or matchMedia is missing', () => {
    delete globalThis.window;
    assert.equal(scrollBehavior(), "smooth");
    globalThis.window = {};
    assert.equal(scrollBehavior(), "smooth");
  });
});
