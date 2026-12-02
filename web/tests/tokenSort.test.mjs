import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { sortTokens } from "../src/lib/tokenSort.ts";

const tok = (id, name, lastUsed, expires) => ({
  id, name, last_used_at: lastUsed, expires_at: expires,
});

const alpha = tok(1, "Alpha", "2026-10-01T00:00:00Z", "2027-01-01T00:00:00Z");
const gamma = tok(2, "gamma", "2026-11-01T00:00:00Z", "2026-12-15T00:00:00Z");
const beta = tok(3, "Beta", null, null);
const delta = tok(4, "Delta", null, null);

const all = [alpha, gamma, beta, delta];
const sorted = (key, dir = 1) => [...all].sort((a, b) => sortTokens(a, b, { key, dir }));
const ids = (rows) => rows.map((x) => x.id);

describe("sortTokens", () => {
  it("sorts by name in ascending and descending order", () => {
    assert.deepEqual(ids(sorted("name", 1)), [1, 3, 4, 2]);
    assert.deepEqual(ids(sorted("name", -1)), [2, 4, 3, 1]);
  });

  it("sorts by last_used_at and keeps never-used tokens last in both directions", () => {
    assert.deepEqual(ids(sorted("lastUsed", 1)), [1, 2, 3, 4]);
    assert.deepEqual(ids(sorted("lastUsed", -1)), [2, 1, 3, 4]);
  });

  it("sorts by expires_at and keeps non-expiring tokens last in both directions", () => {
    assert.deepEqual(ids(sorted("expires", 1)), [2, 1, 3, 4]);
    assert.deepEqual(ids(sorted("expires", -1)), [1, 2, 3, 4]);
  });

  it("preserves original order among tokens missing timestamps", () => {
    const rows = [tok(10, "A", null, null), tok(20, "B", null, null)];
    assert.deepEqual(ids([...rows].sort((a, b) => sortTokens(a, b, { key: "lastUsed", dir: -1 }))), [10, 20]);
    assert.deepEqual(ids([...rows].sort((a, b) => sortTokens(a, b, { key: "expires", dir: -1 }))), [10, 20]);
  });
});
