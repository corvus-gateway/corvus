import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { mapServerErrors } from "../src/lib/ruleErrors.ts";

// group 0 = rows 0-1, group 1 = row 2
const rows = [{ or: false }, { or: false }, { or: true }];

const one = (field, message = "X") => mapServerErrors([{ field, message }], rows);

describe("mapServerErrors", () => {
  it("maps both API path formats onto the flat editor row", async (t) => {
    const cases = [
      ["bracket format", "expression.groups[1][0].value", { "row:2": "X" }],
      ["dotted format", "expression.groups.1.0.value", { "row:2": "X" }],
      ["bracket name", "expression.groups[1][0].name", { "rowName:2": "X" }],
      ["dotted name", "expression.groups.1.0.name", { "rowName:2": "X" }],
      ["no trailing part", "expression.groups[1][0]", { "row:2": "X" }],
    ];

    for (const [label, field, expected] of cases) {
      await t.test(label, () => {
        assert.deepEqual(one(field), expected);
      });
    }
  });

  it("adds the group offset to the condition index", async (t) => {
    const cases = [
      ["first group, first row", "expression.groups[0][0].value", { "row:0": "X" }],
      ["first group, second row", "expression.groups[0][1].value", { "row:1": "X" }],
      ["second group, first row", "expression.groups[1][0].value", { "row:2": "X" }],
      ["second group, dotted", "expression.groups.1.1.value", { expression: "X" }],
    ];

    for (const [label, field, expected] of cases) {
      await t.test(label, () => {
        assert.deepEqual(one(field), expected);
      });
    }
  });

  it("falls back to the expression key for out-of-range indexes", async (t) => {
    const cases = [
      ["unknown group", "expression.groups[5][0].value"],
      ["unknown row in the last group", "expression.groups[1][9].value"],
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
      ["host_ids with index", "host_ids[0]", { host_ids: "X" }],
      ["host_ids with dotted index", "host_ids.2", { host_ids: "X" }],
      ["name", "name", { name: "X" }],
      ["description path", "description.text", { description: "X" }],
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
    assert.deepEqual(mapServerErrors([{ field: "expression.groups[0][0].value", message: "X" }], []), { expression: "X" });
  });
});
