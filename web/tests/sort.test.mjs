import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { toggleSort } from "../src/lib/sort.ts";

describe("toggleSort", () => {
  it("goes ascending -> descending -> original order", () => {
    const asc = toggleSort(null, "name");
    assert.deepEqual(asc, { key: "name", dir: 1 });
    assert.deepEqual(toggleSort(asc, "name"), { key: "name", dir: -1 });
    assert.equal(toggleSort({ key: "name", dir: -1 }, "name"), null);
  });

  it("starts ascending when another column is active", () => {
    assert.deepEqual(toggleSort({ key: "name", dir: -1 }, "expires"), { key: "expires", dir: 1 });
  });
});
