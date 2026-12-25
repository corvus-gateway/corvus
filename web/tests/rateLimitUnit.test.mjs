import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { applyRate, shownRate, startingUnit } from "../src/lib/rateLimitUnit.ts";

const blank = { requests_per_second: 10, requests_per_minute: 0 };

describe("rate limit unit helper", () => {
  it("opens new, per-second and per-minute policies with the right unit", () => {
    assert.equal(startingUnit(undefined), false);
    assert.equal(startingUnit({ requests_per_second: 10, requests_per_minute: 0 }), false);
    assert.equal(startingUnit({ requests_per_second: 0, requests_per_minute: 600 }), true);
  });

  it("keeps per minute when the field is cleared (NaN) and retyped", () => {
    let fields = { requests_per_second: 0, requests_per_minute: 600 };
    let perMinute = true;
    // NumberInput reports an empty field as NaN.
    ({ fields, perMinute } = applyRate(fields, perMinute, Number.NaN));
    assert.equal(perMinute, true);
    assert.ok(Number.isNaN(shownRate(fields, perMinute)));
    ({ fields, perMinute } = applyRate(fields, perMinute, 300));
    assert.equal(perMinute, true);
    assert.equal(fields.requests_per_minute, 300);
    assert.equal(fields.requests_per_second, 0);
    assert.equal(shownRate(fields, perMinute), 300);
  });

  it("choosing per minute with an empty field sticks", () => {
    const r = applyRate({ ...blank, requests_per_minute: Number.NaN }, false, Number.NaN, true);
    assert.equal(r.perMinute, true);
    assert.ok(Number.isNaN(r.fields.requests_per_minute));
    assert.equal(r.fields.requests_per_second, 0);
  });

  it("typing in per-second mode stores requests_per_second", () => {
    const r = applyRate({ requests_per_second: 10, requests_per_minute: 600 }, true, 25, false);
    assert.equal(r.perMinute, false);
    assert.equal(r.fields.requests_per_second, 25);
    assert.equal(r.fields.requests_per_minute, 0);
  });
});
