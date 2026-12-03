import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { sortCerts } from "../src/lib/certSort.ts";

const cert = (id, name, notAfter) => ({ id, name, not_after: notAfter });

const shop = cert(1, "shop", "2027-03-01T00:00:00Z");
const api = cert(2, "API", "2026-12-20T00:00:00Z");
const pending = cert(3, "blog", null);
const draft = cert(4, "docs", undefined);

const all = [shop, api, pending, draft];
const sorted = (key, dir) => [...all].sort((a, b) => sortCerts(a, b, { key, dir }));
const ids = (rows) => rows.map((x) => x.id);

describe("sortCerts", () => {
  it("sorts by name in both directions", () => {
    assert.deepEqual(ids(sorted("name", 1)), [2, 3, 4, 1]);
    assert.deepEqual(ids(sorted("name", -1)), [1, 4, 3, 2]);
  });

  it("sorts by expiry and keeps certificates without one last in both directions", () => {
    assert.deepEqual(ids(sorted("expires", 1)), [2, 1, 3, 4]);
    assert.deepEqual(ids(sorted("expires", -1)), [1, 2, 3, 4]);
  });

  it("keeps two certificates without an expiry in their original order", () => {
    assert.equal(sortCerts(pending, draft, { key: "expires", dir: 1 }), 0);
    assert.equal(sortCerts(draft, pending, { key: "expires", dir: -1 }), 0);
  });
});
