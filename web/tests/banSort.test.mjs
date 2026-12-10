import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { sortBans } from "../src/lib/banSort.ts";

const ban = (offenses, created_at, expires_at) => ({ offenses, created_at, expires_at });

describe("sortBans", () => {
  it("sorts by offenses as a number", () => {
    const a = ban(2, "", null), b = ban(10, "", null);
    assert.equal(sortBans(a, b, { key: "offenses", dir: 1 }), -8);
    assert.equal(sortBans(a, b, { key: "offenses", dir: -1 }), 8);
  });

  it("sorts by creation time", () => {
    const a = ban(1, "2026-01-02", null), b = ban(1, "2026-01-01", null);
    assert.ok(sortBans(a, b, { key: "since", dir: 1 }) > 0);
    assert.ok(sortBans(a, b, { key: "since", dir: -1 }) < 0);
  });

  it("puts permanent bans last ascending and first descending by expiry", () => {
    const never = ban(1, "", null), timed = ban(1, "", "2026-06-01");
    assert.ok(sortBans(never, timed, { key: "expires", dir: 1 }) > 0);
    assert.ok(sortBans(never, timed, { key: "expires", dir: -1 }) < 0);
    assert.ok(sortBans(timed, never, { key: "expires", dir: 1 }) < 0);
    assert.equal(sortBans(never, never, { key: "expires", dir: 1 }), 0);
  });

  it("sorts soonest expiry first ascending", () => {
    const early = ban(1, "", "2026-01-01"), late = ban(1, "", "2026-12-01");
    assert.ok(sortBans(early, late, { key: "expires", dir: 1 }) < 0);
    assert.ok(sortBans(early, late, { key: "expires", dir: -1 }) > 0);
  });
});
