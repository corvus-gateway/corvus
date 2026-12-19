import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";
import { CH_DIFFICULTY, CH_TTLS, ttlLabel } from "../src/lib/challenge.ts";

// Stub translator that records its arguments and returns the key.
function stubT() {
  const calls = [];
  const t = (key, args) => {
    calls.push({ key, args });
    return key;
  };
  return { t, calls };
}

describe("challenge settings", () => {
  it("runs difficulty from 12 to 24 with a default of 16", () => {
    assert.equal(CH_DIFFICULTY.min, 12);
    assert.equal(CH_DIFFICULTY.max, 24);
    assert.equal(CH_DIFFICULTY.def, 16);
    const options = Array.from({ length: CH_DIFFICULTY.max - CH_DIFFICULTY.min + 1 }, (_, i) => CH_DIFFICULTY.min + i);
    assert.equal(options[0], 12);
    assert.equal(options.at(-1), 24);
    assert.equal(options.length, 13);
  });

  it("keeps every listed lifetime between 300 seconds and 7 days", () => {
    for (const s of CH_TTLS) {
      assert.ok(s >= 300 && s <= 604800, `${s} is outside 300..604800`);
    }
  });

  it("maps each listed lifetime to its chTtl key", () => {
    const expected = { 300: "chTtl5m", 1800: "chTtl30m", 3600: "chTtl1h", 21600: "chTtl6h", 86400: "chTtl24h", 259200: "chTtl3d", 604800: "chTtl7d" };
    assert.deepEqual(Object.keys(expected).map(Number), [...CH_TTLS]);
    for (const s of CH_TTLS) {
      const { t, calls } = stubT();
      ttlLabel(t, s);
      assert.deepEqual(calls, [{ key: expected[s], args: undefined }]);
    }
  });

  it("falls back to chTtlSeconds with the value for an unlisted lifetime", () => {
    const { t, calls } = stubT();
    ttlLabel(t, 7200);
    assert.deepEqual(calls, [{ key: "chTtlSeconds", args: { n: 7200 } }]);
  });
});

describe("challenge strings (proof of work is a filter, not a cost barrier)", () => {
  const files = ["challenge.i18n.ts", ...["de", "en", "es", "fr", "ja", "nl", "ru", "zh"].map((l) => `${l}/challenge.ts`)];
  const src = (f) => readFileSync(new URL(`../src/locales/${f}`, import.meta.url), "utf8");
  // the claims the strings made before: proof of work does not make requests expensive
  const overclaims = [/makes mass requests expensive/, /대량 요청의 비용을 높입니다/, /macht Massenanfragen teuer/, /encarece las solicitudes masivas/,
    /rend les requêtes en masse coûteuses/, /大量リクエストのコストを高めます/, /maakt massale verzoeken duur/, /делает массовые запросы дорогими/, /提高批量请求的成本/];
  for (const f of files) {
    it(`${f} does not promise expensive requests and says a solver is fast`, () => {
      const s = src(f);
      for (const re of overclaims) assert.doesNotMatch(s, re);
      const hint = s.match(/chDifficultyHint: "([^"]*)"/);
      assert.ok(hint, "chDifficultyHint present");
      assert.match(hint[1], /16/);
      assert.match(s, /chModeJsDesc: "[^"]*(cookie|Cookie|쿠키)/);
    });
  }
});
