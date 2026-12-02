import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { daysUntil, relTime } from "../src/lib/time.ts";

const now = Date.parse("2026-01-01T00:00:00Z");
const at = (ms) => new Date(now + ms).toISOString();
const SEC = 1000;
const MIN = 60 * SEC;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

describe("relTime", () => {
  it("returns a dash for missing input", () => {
    assert.equal(relTime(undefined, "en-US", now), "–");
    assert.equal(relTime("", "en-US", now), "–");
  });

  it("shows now for ten seconds in either direction", () => {
    assert.equal(relTime(at(-10 * SEC), "en-US", now), "now");
    assert.equal(relTime(at(10 * SEC), "en-US", now), "now");
  });

  it("switches units exactly at each boundary", () => {
    assert.equal(relTime(at(-44 * SEC), "en-US", now), "now");
    assert.equal(relTime(at(-45 * SEC), "en-US", now), "1 minute ago");
    assert.equal(relTime(at(-59 * MIN), "en-US", now), "59 minutes ago");
    assert.equal(relTime(at(-60 * MIN), "en-US", now), "1 hour ago");
    assert.equal(relTime(at(-23 * HOUR), "en-US", now), "23 hours ago");
    assert.equal(relTime(at(-24 * HOUR), "en-US", now), "yesterday");
    assert.equal(relTime(at(-29 * DAY), "en-US", now), "29 days ago");
    const plain = at(-30 * DAY);
    assert.equal(relTime(plain, "en-US", now), new Date(plain).toLocaleDateString("en-US"));
  });

  it("applies the same boundaries to future times", () => {
    assert.equal(relTime(at(44 * SEC), "en-US", now), "now");
    assert.equal(relTime(at(45 * SEC), "en-US", now), "in 1 minute");
    assert.equal(relTime(at(59 * MIN), "en-US", now), "in 59 minutes");
    assert.equal(relTime(at(60 * MIN), "en-US", now), "in 1 hour");
    assert.equal(relTime(at(23 * HOUR), "en-US", now), "in 23 hours");
    assert.equal(relTime(at(24 * HOUR), "en-US", now), "tomorrow");
  });

  it("follows the locale", () => {
    assert.equal(relTime(at(-5 * MIN), "ko-KR", now), "5분 전");
  });
});

describe("daysUntil", () => {
  it("returns null for missing or invalid input", () => {
    assert.equal(daysUntil(undefined, now), null);
    assert.equal(daysUntil("", now), null);
    assert.equal(daysUntil("not a date", now), null);
  });

  it("counts whole days, rounding down", () => {
    assert.equal(daysUntil(at(1 * DAY), now), 1);
    assert.equal(daysUntil(at(1.5 * DAY), now), 1);
    assert.equal(daysUntil(at(-1 * HOUR), now), -1);
  });
});
