import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const src = readFileSync(new URL("../src/pages/RateLimits.tsx", import.meta.url), "utf8");

describe("Rate limit unit state", () => {
  it("stores the chosen unit explicitly, not derived from the rate value", () => {
    assert.match(src, /perMinute: boolean/, "editing state must carry perMinute");
    assert.match(src, /perMinute: !!r\?\.requests_per_minute/, "open must initialise the unit from the policy");
    assert.doesNotMatch(src, /const perMinute = !!f\?\.requests_per_minute/,
      "unit must not be derived from the (possibly NaN) rate field");
  });

  it("updates the unit together with the rate on both input and dropdown changes", () => {
    assert.match(src, /const setRate = \(v: number, minute = perMinute\) => setEditing/,
      "setRate must update editing.perMinute alongside the rate fields");
    assert.match(src, /perMinute: minute,/, "setRate must persist the chosen unit");
    assert.match(src, /onChange=\{\(v\) => setRate\(v\)\}/, "NumberInput changes the rate without resetting the unit");
    assert.match(src, /onChange=\{\(e\) => setRate\(rate, e\.target\.value === "m"\)\}/,
      "dropdown changes the unit even when the rate field is empty");
  });
});
