import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { ratePerSecond, rateLabel, sortRateLimits } from "../src/lib/rateLimitSort.ts";

const policy = (id, name, rps, hosts) => ({ id, name, requests_per_second: rps, hosts });

const api = policy(1, "api", 50, 3);
const login = policy(2, "Login", 5, 1);
const fresh = policy(3, "burst", 20, undefined);
const spare = policy(4, "spare", 10, undefined);

const all = [api, login, fresh, spare];
const sorted = (key, dir) => [...all].sort((a, b) => sortRateLimits(a, b, { key, dir }));
const ids = (rows) => rows.map((x) => x.id);

describe("sortRateLimits", () => {
  it("sorts by name in both directions", () => {
    assert.deepEqual(ids(sorted("name", 1)), [1, 3, 2, 4]);
    assert.deepEqual(ids(sorted("name", -1)), [4, 2, 3, 1]);
  });

  it("sorts by requests per second in both directions", () => {
    assert.deepEqual(ids(sorted("rps", 1)), [2, 4, 3, 1]);
    assert.deepEqual(ids(sorted("rps", -1)), [1, 3, 4, 2]);
  });

  it("sorts by host count and keeps policies without one last in both directions", () => {
    assert.deepEqual(ids(sorted("hosts", 1)), [2, 1, 3, 4]);
    assert.deepEqual(ids(sorted("hosts", -1)), [1, 2, 3, 4]);
  });

  it("counts zero hosts as a value, not as missing", () => {
    const none = policy(5, "none", 1, 0);
    assert.deepEqual(ids([fresh, none].sort((a, b) => sortRateLimits(a, b, { key: "hosts", dir: -1 }))), [5, 3]);
  });

  it("keeps two policies without a host count in their original order", () => {
    assert.equal(sortRateLimits(fresh, spare, { key: "hosts", dir: 1 }), 0);
    assert.equal(sortRateLimits(spare, fresh, { key: "hosts", dir: -1 }), 0);
  });
});

describe("per-minute rates", () => {
  const perMinute = { id: 5, name: "login", requests_per_second: 0, requests_per_minute: 30, hosts: 1 };
  const slow = { id: 6, name: "slow", requests_per_second: 1, hosts: 1 };
  it("sort by their rate per second", () => {
    const rows = [slow, perMinute, login].sort((a, b) => sortRateLimits(a, b, { key: "rps", dir: 1 }));
    assert.deepEqual(rows.map((x) => x.id), [5, 6, 2]);
  });
  it("show their unit", () => {
    assert.equal(rateLabel(perMinute), "30 r/m");
    assert.equal(rateLabel(slow), "1 r/s");
    assert.equal(ratePerSecond(perMinute), 0.5);
  });
});
