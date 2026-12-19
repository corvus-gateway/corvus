import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { FAKE_BOTS, botVerdict, challengeSettingsShown, fakeBotsHint, fakeBotsOf, snapshotAgeDays, verifiedBotsOn } from "../src/lib/bots.ts";

const st = (over = {}) => ({
  generated: "2026-12-19T12:00:00Z", age_days: 0, max_age_days: 30, stale: false, bots: [],
  settings: { reverse_dns: false }, resolver: "127.0.0.11", resolver_usable: true, ...over,
});

describe("verified bots form defaults", () => {
  it("handles no fake bots unless set (hosts from before the setting included)", () => {
    for (const v of [undefined, null, "", "weird"]) assert.equal(fakeBotsOf(v), "off");
    for (const v of FAKE_BOTS) assert.equal(fakeBotsOf(v), v);
  });
  it("lets verified bots through unless turned off", () => {
    assert.equal(verifiedBotsOn(undefined), true);
    assert.equal(verifiedBotsOn(null), true);
    assert.equal(verifiedBotsOn(true), true);
    assert.equal(verifiedBotsOn(false), false);
  });
});

describe("challengeSettingsShown", () => {
  it("shows the challenge settings under attack mode and for the fake-bot challenge", () => {
    assert.equal(challengeSettingsShown("on", "off"), true);
    assert.equal(challengeSettingsShown("auto", undefined), true);
    assert.equal(challengeSettingsShown("off", "challenge"), true);
    for (const fb of ["off", "log", "block", undefined]) assert.equal(challengeSettingsShown("off", fb), false);
  });
});

describe("fakeBotsHint", () => {
  it("shows nothing when off or without the status", () => {
    assert.equal(fakeBotsHint("off", st()), null);
    assert.equal(fakeBotsHint("block", null), null);
  });
  it("warns that block without reverse DNS treats new networks as fake", () => {
    assert.equal(fakeBotsHint("block", st()), "fbHintBlockNoRdns");
    assert.equal(fakeBotsHint("block", st({ settings: { reverse_dns: true }, resolver_usable: false })), "fbHintBlockNoRdns");
    assert.equal(fakeBotsHint("block", st({ settings: { reverse_dns: true } })), null);
    assert.equal(fakeBotsHint("challenge", st()), null);
    assert.equal(fakeBotsHint("log", st()), null);
  });
  it("says a stale snapshot treats no claim as fake", () => {
    assert.equal(fakeBotsHint("log", st({ stale: true })), "fbHintStale");
    assert.equal(fakeBotsHint("block", st({ stale: true })), "fbHintStale");
  });
});

describe("botVerdict", () => {
  it("parses the log field", () => {
    assert.deepEqual(botVerdict("v:googlebot"), { verdict: "v", id: "googlebot" });
    assert.deepEqual(botVerdict("f:bingbot"), { verdict: "f", id: "bingbot" });
    assert.deepEqual(botVerdict("p:googlebot|s=10"), { verdict: "p", id: "googlebot" }, "M2 data after | is ignored");
  });
  it("ignores anything else", () => {
    for (const v of [undefined, "", "x:googlebot", "v:", "v:Google Bot", "googlebot"]) assert.equal(botVerdict(v), null);
  });
});

describe("snapshotAgeDays", () => {
  it("counts whole days", () => {
    const now = Date.parse("2026-12-29T13:00:00Z");
    assert.equal(snapshotAgeDays("2026-12-19T12:00:00Z", now), 10);
    assert.equal(snapshotAgeDays(undefined, now), 0);
    assert.equal(snapshotAgeDays("bogus", now), 0);
    assert.equal(snapshotAgeDays("2027-01-01T00:00:00Z", now), 0);
  });
});
