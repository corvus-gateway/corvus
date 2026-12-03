import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { countOf, sortIpLists, updatedOf } from "../src/lib/ipListSort.ts";

const list = (id, name, fields) => ({ id, name, ...fields });

// A URL-fed list reports only item_count and fetched_at; a manual list has items and updated_at.
const feed = list(1, "feed", { source_url: "https://example.com/ips.txt", item_count: 5000, fetched_at: "2026-11-05T00:00:00Z", updated_at: "2026-01-01T00:00:00Z" });
const office = list(2, "Office", { items: ["10.0.0.1", "10.0.0.2"], updated_at: "2026-11-03T00:00:00Z" });
const stale = list(3, "blocked", { items: ["1.2.3.4"], updated_at: null });
const pending = list(4, "pending", { source_url: "https://example.com/new.txt", item_count: 0, fetched_at: null, updated_at: "2026-11-09T00:00:00Z" });

const all = [feed, office, stale, pending];
const sorted = (key, dir) => [...all].sort((a, b) => sortIpLists(a, b, { key, dir }));
const ids = (rows) => rows.map((x) => x.id);

describe("countOf", () => {
  it("prefers item_count over items", () => {
    assert.equal(countOf({ item_count: 7, items: ["a"] }), 7);
  });

  it("falls back to items.length, then to 0", () => {
    assert.equal(countOf({ items: ["a", "b", "c"] }), 3);
    assert.equal(countOf({}), 0);
    assert.equal(countOf({ item_count: 0, items: ["a"] }), 0);
  });
});

describe("updatedOf", () => {
  it("uses fetched_at only when source_url is set", () => {
    assert.equal(updatedOf(feed), "2026-11-05T00:00:00Z");
    assert.equal(updatedOf(office), "2026-11-03T00:00:00Z");
    assert.equal(updatedOf(pending), null);
  });
});

describe("sortIpLists", () => {
  it("sorts by name in both directions", () => {
    assert.deepEqual(ids(sorted("name", 1)), [3, 1, 2, 4]);
    assert.deepEqual(ids(sorted("name", -1)), [4, 2, 1, 3]);
  });

  it("sorts by entry count in both directions", () => {
    assert.deepEqual(ids(sorted("entries", 1)), [4, 3, 2, 1]);
    assert.deepEqual(ids(sorted("entries", -1)), [1, 2, 3, 4]);
  });

  it("sorts by update time and keeps lists without one last in both directions", () => {
    assert.deepEqual(ids(sorted("updated", 1)), [2, 1, 3, 4]);
    assert.deepEqual(ids(sorted("updated", -1)), [1, 2, 3, 4]);
  });

  it("keeps two lists without an update time in their original order", () => {
    assert.equal(sortIpLists(stale, pending, { key: "updated", dir: 1 }), 0);
    assert.equal(sortIpLists(pending, stale, { key: "updated", dir: -1 }), 0);
  });
});
