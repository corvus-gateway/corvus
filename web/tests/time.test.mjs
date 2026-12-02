import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { daysUntil, relTimeIn } from "../src/lib/time.ts";

const now = Date.parse("2026-01-01T00:00:00Z");
const at = (ms) => new Date(now + ms).toISOString();
const SEC = 1000;
const MIN = 60 * SEC;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

describe("relTimeIn", () => {
  it("returns a dash for missing input", () => {
    assert.equal(relTimeIn(undefined, "en-US", now), "–");
    assert.equal(relTimeIn("", "en-US", now), "–");
  });

  it("shows now for ten seconds in either direction", () => {
    assert.equal(relTimeIn(at(-10 * SEC), "en-US", now), "now");
    assert.equal(relTimeIn(at(10 * SEC), "en-US", now), "now");
  });

  it("switches units exactly at each boundary", () => {
    assert.equal(relTimeIn(at(-44 * SEC), "en-US", now), "now");
    assert.equal(relTimeIn(at(-45 * SEC), "en-US", now), "1 minute ago");
    assert.equal(relTimeIn(at(-59 * MIN), "en-US", now), "59 minutes ago");
    assert.equal(relTimeIn(at(-60 * MIN), "en-US", now), "1 hour ago");
    assert.equal(relTimeIn(at(-23 * HOUR), "en-US", now), "23 hours ago");
    assert.equal(relTimeIn(at(-24 * HOUR), "en-US", now), "yesterday");
    assert.equal(relTimeIn(at(-29 * DAY), "en-US", now), "29 days ago");
    const plain = at(-30 * DAY);
    assert.equal(relTimeIn(plain, "en-US", now), new Date(plain).toLocaleDateString("en-US"));
  });

  it("applies the same boundaries to future times", () => {
    assert.equal(relTimeIn(at(44 * SEC), "en-US", now), "now");
    assert.equal(relTimeIn(at(45 * SEC), "en-US", now), "in 1 minute");
    assert.equal(relTimeIn(at(59 * MIN), "en-US", now), "in 59 minutes");
    assert.equal(relTimeIn(at(60 * MIN), "en-US", now), "in 1 hour");
    assert.equal(relTimeIn(at(23 * HOUR), "en-US", now), "in 23 hours");
    assert.equal(relTimeIn(at(24 * HOUR), "en-US", now), "tomorrow");
  });

  it("uses minutes, hours and days for past and future times", () => {
    assert.equal(relTimeIn(at(-5 * MIN), "en-US", now), "5 minutes ago");
    assert.equal(relTimeIn(at(3 * HOUR), "en-US", now), "in 3 hours");
    assert.equal(relTimeIn(at(-2 * DAY), "en-US", now), "2 days ago");
  });

  it("shows a plain date after 30 days", () => {
    const iso = at(-40 * DAY);
    assert.equal(relTimeIn(iso, "en-US", now), new Date(iso).toLocaleDateString("en-US"));
  });

  it("follows the locale", () => {
    assert.equal(relTimeIn(at(-5 * MIN), "ko-KR", now), "5분 전");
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
