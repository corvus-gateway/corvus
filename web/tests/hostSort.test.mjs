import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { sortHosts, toggleHostSort } from "../src/lib/hostSort.ts";

const host = (id, domains, updated) => ({ id, domains, updated_at: updated });

const shop = host(1, ["shop.example.com", "www.example.com"], "2026-11-02T10:00:00Z");
const api = host(2, ["api.example.com"], "2026-11-03T10:00:00Z");
const none = host(3, [], "2026-11-01T10:00:00Z");
const blog = host(4, ["blog.example.com"], "2026-11-04T10:00:00Z");

const all = [shop, api, none, blog];
const sorted = (key, dir) => [...all].sort((a, b) => sortHosts(a, b, { key, dir }));
const ids = (rows) => rows.map((x) => x.id);

describe("sortHosts", () => {
  it("sorts by the first domain in both directions, with no domains sorting as an empty string", () => {
    assert.deepEqual(ids(sorted("domain", 1)), [3, 2, 4, 1]);
    assert.deepEqual(ids(sorted("domain", -1)), [1, 4, 2, 3]);
  });

  it("sorts by updated_at in both directions", () => {
    assert.deepEqual(ids(sorted("updated", 1)), [3, 1, 2, 4]);
    assert.deepEqual(ids(sorted("updated", -1)), [4, 2, 1, 3]);
  });

  it("keeps equal keys equal", () => {
    assert.equal(sortHosts(shop, { ...shop, id: 9 }, { key: "updated", dir: 1 }), 0);
    // -0 when the direction is -1, which sorts the same as 0.
    assert.ok(sortHosts(shop, { ...shop, id: 9 }, { key: "domain", dir: -1 }) === 0);
  });
});

describe("toggleHostSort", () => {
  const cycle = (key) => {
    const out = [];
    let cur = null;
    for (let i = 0; i < 3; i++) {
      cur = toggleHostSort(cur, key);
      out.push(cur && cur.dir);
    }
    return out;
  };

  it("starts Last updated newest-first: null → -1 → 1 → null", () => {
    assert.deepEqual(cycle("updated"), [-1, 1, null]);
  });

  it("starts Domains ascending: null → 1 → -1 → null", () => {
    assert.deepEqual(cycle("domain"), [1, -1, null]);
  });

  it("restarts at the other column's first direction when switching columns", () => {
    assert.deepEqual(toggleHostSort({ key: "domain", dir: 1 }, "updated"), { key: "updated", dir: -1 });
    assert.deepEqual(toggleHostSort({ key: "domain", dir: -1 }, "updated"), { key: "updated", dir: -1 });
    assert.deepEqual(toggleHostSort({ key: "updated", dir: -1 }, "domain"), { key: "domain", dir: 1 });
    assert.deepEqual(toggleHostSort({ key: "updated", dir: 1 }, "domain"), { key: "domain", dir: 1 });
  });
});
