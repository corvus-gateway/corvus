import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { CH_DIFFICULTY, CH_TTLS, DIFFICULTY_OPTIONS, ttlLabel } from "../src/lib/challenge.ts";

describe("challenge settings", () => {
  it("keeps difficulty options from 12 to 24 with default 16", () => {
    assert.equal(CH_DIFFICULTY.min, 12);
    assert.equal(CH_DIFFICULTY.max, 24);
    assert.equal(CH_DIFFICULTY.def, 16);
    assert.deepEqual(
      DIFFICULTY_OPTIONS,
      [12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24],
    );
  });

  it("keeps every listed lifetime between 300 and 604800 seconds", () => {
    for (const ttl of CH_TTLS) {
      assert.ok(ttl >= 300 && ttl <= 604800, `ttl ${ttl} out of range`);
    }
  });

  it("maps each listed lifetime to its chTtl key", () => {
    const expected = {
      300: "chTtl5m",
      1800: "chTtl30m",
      3600: "chTtl1h",
      21600: "chTtl6h",
      86400: "chTtl24h",
      259200: "chTtl3d",
      604800: "chTtl7d",
    };
    for (const ttl of CH_TTLS) {
      const calls = [];
      const t = (key, vars) => {
        calls.push({ key, vars });
        return key;
      };
      const label = ttlLabel(t, ttl);
      assert.equal(label, expected[ttl]);
      assert.deepEqual(calls, [{ key: expected[ttl], vars: undefined }]);
    }
  });

  it("falls back to chTtlSeconds for unlisted values", () => {
    const calls = [];
    const t = (key, vars) => {
      calls.push({ key, vars });
      return `${key}:${vars?.n}`;
    };
    const label = ttlLabel(t, 7200);
    assert.equal(label, "chTtlSeconds:7200");
    assert.deepEqual(calls, [{ key: "chTtlSeconds", vars: { n: 7200 } }]);
  });
});
