import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { fmtBytes, fmtMs, fmtUptime, toMs } from "../src/lib/units.ts";

describe("toMs", () => {
  it("treats numbers <= 1e12 as seconds and converts to milliseconds", () => {
    assert.equal(toMs(1700000000), 1700000000000);
    assert.equal(toMs("1700000000"), 1700000000000);
    assert.equal(toMs(0), 0);
  });

  it("keeps numbers > 1e12 in milliseconds", () => {
    assert.equal(toMs(1700000000000), 1700000000000);
    assert.equal(toMs("1700000000000"), 1700000000000);
  });

  it("parses ISO strings and handles empty string", () => {
    assert.equal(toMs("2024-01-01T00:00:00Z"), 1704067200000);
    assert.equal(toMs(""), 0);
  });
});

describe("fmtBytes", () => {
  it("formats byte and unit boundaries", async (t) => {
    const cases = [
      [0, "0 B"],
      [1023, "1023 B"],
      [1024, "1.0 KB"],
      [1536, "1.5 KB"],
      [102400, "100 KB"],
      [1048576, "1.0 MB"],
      [3 * 1024 ** 5, "3072 TB"],
    ];

    for (const [input, expected] of cases) {
      await t.test(`${input} -> ${expected}`, () => {
        assert.equal(fmtBytes(input), expected);
      });
    }
  });

  it("returns en-dash for null, undefined, and NaN", () => {
    assert.equal(fmtBytes(null), "–");
    assert.equal(fmtBytes(undefined), "–");
    assert.equal(fmtBytes(Number.NaN), "–");
  });
});

describe("fmtMs", () => {
  it("formats sub-second and second values", async (t) => {
    const cases = [
      [0, "0 ms"],
      [12.4, "12 ms"],
      [999.6, "1000 ms"],
      [1000, "1.00 s"],
      [1234, "1.23 s"],
    ];

    for (const [input, expected] of cases) {
      await t.test(`${input} -> ${expected}`, () => {
        assert.equal(fmtMs(input), expected);
      });
    }
  });

  it("returns en-dash for null, undefined, and NaN", () => {
    assert.equal(fmtMs(null), "–");
    assert.equal(fmtMs(undefined), "–");
    assert.equal(fmtMs(Number.NaN), "–");
  });
});

describe("fmtUptime", () => {
  it("formats seconds into minutes, hours, and days", async (t) => {
    const cases = [
      [0, "0m 0s"],
      [59, "0m 59s"],
      [3600, "1h 0m"],
      [86399, "23h 59m"],
      [86400, "1d 0h"],
      [90061, "1d 1h"],
    ];

    for (const [input, expected] of cases) {
      await t.test(`${input} -> ${expected}`, () => {
        assert.equal(fmtUptime(input), expected);
      });
    }
  });
});
