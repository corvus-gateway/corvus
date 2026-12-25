import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { fmtBytes, fmtCompact, fmtFixed, fmtMs, fmtNum, fmtUptime, toMs } from "../src/lib/units.ts";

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
      [102369, "100 KB"], // 99.97 KB rounds to 100 KB, not 100.0 KB
      [1048575, "1.0 MB"], // 1024.0 KB rounds up into MB
      [1048166, "1.0 MB"], // 1023.6 KB displays as 1024 KB at 0 decimals, so it is MB
      [1073741000, "1.0 GB"], // 1024.0 MB rounds up into GB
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
      [999.6, "1.00 s"],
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

describe("fmtNum", () => {
  it("shows the empty values as a dash", () => {
    assert.equal(fmtNum(null), "–");
    assert.equal(fmtNum(undefined), "–");
    assert.equal(fmtNum(NaN), "–");
  });

  it("groups thousands and rounds to the digits given", () => {
    assert.equal(fmtNum(0), "0");
    assert.equal(fmtNum(9999), "9,999");
    assert.equal(fmtNum(1234.567, 2), "1,234.57");
    assert.equal(fmtNum(2.5, 1), "2.5");
    assert.equal(fmtNum(-25000), "-25,000");
  });

  it("groups thousands with the console language's separators", () => {
    assert.equal(fmtNum(100000, 0, "de-DE"), "100.000");
    assert.equal(fmtNum(100000, 0, "fr-FR"), "100 000");
  });

  it("uses the locale it is given", () => {
    assert.equal(fmtNum(12345, 0, "de-DE"), "12.345");
  });
});

describe("fmtCompact", () => {
  it("shows the empty values as a dash", () => {
    assert.equal(fmtCompact(null), "–");
    assert.equal(fmtCompact(undefined), "–");
    assert.equal(fmtCompact(NaN), "–");
  });

  it("keeps small numbers in full, with one decimal below 10", () => {
    assert.equal(fmtCompact(0), "0");
    assert.equal(fmtCompact(9.5), "9.5");
    assert.equal(fmtCompact(9999), "9,999");
  });

  it("switches to K, M and B at each threshold", () => {
    assert.equal(fmtCompact(10000), "10K");
    assert.equal(fmtCompact(12345), "12.3K");
    assert.equal(fmtCompact(1500000), "1.5M");
    assert.equal(fmtCompact(3e9), "3B");
  });

  it("moves to the next unit when rounding reaches 1000 of the current one", () => {
    assert.equal(fmtCompact(999999), "1M");
    assert.equal(fmtCompact(999950), "1M");
    assert.equal(fmtCompact(999949), "999.9K");
    assert.equal(fmtCompact(999999999), "1B");
    assert.equal(fmtCompact(999950000), "1B");
    assert.equal(fmtCompact(-999999), "-1M");
    assert.equal(fmtCompact(-999999999), "-1B");
  });

  it("keeps the sign on negative numbers", () => {
    assert.equal(fmtCompact(-25000), "-25K");
  });

  it("uses the locale it is given for numbers below 10000", () => {
    assert.equal(fmtCompact(1234, "de-DE"), "1.234");
  });
});

describe("locale-aware decimal marks", () => {
  it("formats bytes with the locale's decimal mark", () => {
    assert.equal(fmtBytes(1536), "1.5 KB"); // English unchanged
    assert.equal(fmtBytes(1536, "de-DE"), "1,5 KB");
    assert.equal(fmtBytes(1536, "fr-FR"), "1,5 KB");
    assert.equal(fmtBytes(1024, "de-DE"), "1,0 KB"); // trailing zero kept, German mark
    assert.equal(fmtBytes(512), "512 B");
    assert.equal(fmtBytes(1023, "de-DE"), "1023 B"); // no thousands grouping
  });

  it("formats latencies with the locale's decimal mark", () => {
    assert.equal(fmtMs(1234), "1.23 s");
    assert.equal(fmtMs(1234, "de-DE"), "1,23 s");
    assert.equal(fmtMs(1234, "fr-FR"), "1,23 s");
    assert.equal(fmtMs(42, "de-DE"), "42 ms"); // no grouping, no decimals
    assert.equal(fmtMs(1000, "de-DE"), "1,00 s"); // trailing zeros kept
  });

  it("formats compact K/M/B with the locale's decimal mark", () => {
    assert.equal(fmtCompact(12345), "12.3K");
    assert.equal(fmtCompact(12345, "de-DE"), "12,3K");
    assert.equal(fmtCompact(1500000, "fr-FR"), "1,5M");
    assert.equal(fmtCompact(10000, "de-DE"), "10K"); // trailing .0 dropped
    assert.equal(fmtCompact(999950, "de-DE"), "1M"); // rounding crosses the unit
    assert.equal(fmtMs(1005), "1.00 s");
    assert.equal(fmtCompact(14850), "14.8K");
    assert.equal(fmtCompact(1e12), "1000B");
    assert.equal(fmtCompact(1e12, "de-DE"), "1000B");
  });

  it("formats fixed-decimal numbers for error rates and sizes", () => {
    assert.equal(fmtFixed(0.5, 2), "0.50"); // trailing zero kept
    assert.equal(fmtFixed(0.5, 2, "de-DE"), "0,50");
    assert.equal(fmtFixed(3.2, 1, "fr-FR"), "3,2");
    assert.equal(fmtFixed(null, 2), "–");
  });
});
