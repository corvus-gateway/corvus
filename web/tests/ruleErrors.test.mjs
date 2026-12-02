import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { mapServerErrors } from "../src/lib/ruleErrors.ts";

// group 0 = rows 0-1, group 1 = row 2
const rows = [{ or: false }, { or: false }, { or: true }];

const one = (field, message = "X") => mapServerErrors([{ field, message }], rows);

describe("mapServerErrors", () => {
  it("maps expression.groups.G.C onto the flat editor row", async (t) => {
    const cases = [
      ["first group, first condition", "expression.groups.0.0", { "row:0": "X" }],
      ["first group, second condition", "expression.groups.0.1", { "row:1": "X" }],
      ["second group, first condition", "expression.groups.1.0", { "row:2": "X" }],
    ];

    for (const [label, field, expected] of cases) {
      await t.test(label, () => {
        assert.deepEqual(one(field), expected);
      });
    }
  });

  it("falls back to the expression key when the path names no editor row", async (t) => {
    const cases = [
      ["unknown group", "expression.groups.5.0"],
      ["unknown condition in the last group", "expression.groups.1.1"],
      ["no indexes at all", "expression.groups"],
      ["plain expression key", "expression"],
    ];

    for (const [label, field] of cases) {
      await t.test(label, () => {
        assert.deepEqual(one(field), { expression: "X" });
      });
    }
  });

  it("maps the host_ids and top-level fallbacks", async (t) => {
    const cases = [
      ["scope", "scope", { host_ids: "X" }],
      ["host_ids", "host_ids", { host_ids: "X" }],
      ["name", "name", { name: "X" }],
      ["status_code", "status_code", { status_code: "X" }],
      ["nested path", "description.text", { description: "X" }],
    ];

    for (const [label, field, expected] of cases) {
      await t.test(label, () => {
        assert.deepEqual(one(field), expected);
      });
    }
  });

  it("skips empty fields", () => {
    assert.deepEqual(mapServerErrors([{ field: "", message: "X" }], rows), {});
    assert.deepEqual(mapServerErrors([], rows), {});
  });

  it("joins two errors on the same key", () => {
    assert.deepEqual(
      mapServerErrors([{ field: "name", message: "a" }, { field: "name", message: "b" }], rows),
      { name: "a / b" },
    );
  });

  it("works without any rows for top-level fields", () => {
    assert.deepEqual(mapServerErrors([{ field: "name", message: "X" }], []), { name: "X" });
    assert.deepEqual(mapServerErrors([{ field: "expression.groups.0.0", message: "X" }], []), { expression: "X" });
  });
});
