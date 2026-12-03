import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { nextRadioIndex } from "../src/lib/tabs.ts";

describe("nextRadioIndex", () => {
  it("moves to the next option with Right and Down, wrapping at the end", () => {
    assert.equal(nextRadioIndex("ArrowRight", 0, 3), 1);
    assert.equal(nextRadioIndex("ArrowDown", 1, 3), 2);
    assert.equal(nextRadioIndex("ArrowRight", 2, 3), 0);
  });

  it("moves to the previous option with Left and Up, wrapping at the start", () => {
    assert.equal(nextRadioIndex("ArrowLeft", 2, 3), 1);
    assert.equal(nextRadioIndex("ArrowUp", 1, 3), 0);
    assert.equal(nextRadioIndex("ArrowLeft", 0, 3), 2);
  });

  it("starts at the first or last option when none is checked", () => {
    assert.equal(nextRadioIndex("ArrowRight", -1, 3), 0);
    assert.equal(nextRadioIndex("ArrowLeft", -1, 3), 2);
  });

  it("ignores keys that do not move between options", () => {
    for (const key of ["Home", "End", "Enter", " ", "Tab", "a"]) assert.equal(nextRadioIndex(key, 0, 3), null);
  });

  it("returns null for an empty group or an index outside it", () => {
    assert.equal(nextRadioIndex("ArrowRight", 0, 0), null);
    assert.equal(nextRadioIndex("ArrowRight", 3, 3), null);
    assert.equal(nextRadioIndex("ArrowRight", -2, 3), null);
  });

  it("stays on the only option of a group of one", () => {
    assert.equal(nextRadioIndex("ArrowRight", 0, 1), 0);
    assert.equal(nextRadioIndex("ArrowLeft", 0, 1), 0);
  });
});
