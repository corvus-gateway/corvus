import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { uaConfig, UA_DEFAULTS } from "../src/lib/underAttack.ts";

describe("uaConfig", () => {
  it("gives the defaults for undefined, null and an empty object, as a new object", () => {
    for (const c of [undefined, null, {}]) {
      const got = uaConfig(c);
      assert.deepEqual(got, UA_DEFAULTS);
      assert.notEqual(got, UA_DEFAULTS);
    }
  });

  it("does not change UA_DEFAULTS when the result is modified", () => {
    const got = uaConfig();
    got.mode = "cookie";
    got.blocked_pct = 0;
    assert.equal(UA_DEFAULTS.mode, "js");
    assert.equal(UA_DEFAULTS.blocked_pct, 50);
  });

  it("keeps the parent-domain cookie setting", () => {
    assert.deepEqual(uaConfig({ cookie_domain: "example.com" }), { ...UA_DEFAULTS, cookie_domain: "example.com" });
    assert.equal("cookie_domain" in uaConfig({ cookie_domain: "" }), false);
  });

  it("returns a complete config unchanged", () => {
    const cfg = { mode: "cookie", difficulty: 24, ttl_s: 300, bind: "ip_ua", rps: 10, blocked_pct: 80, window_s: 60, duration_s: 120, verified_bots: false };
    assert.deepEqual(uaConfig(cfg), cfg);
  });

  it("keeps mode cookie and bind ip_ua, and maps any other value to js and ip", () => {
    assert.deepEqual(uaConfig({ mode: "cookie", bind: "ip_ua" }), { ...UA_DEFAULTS, mode: "cookie", bind: "ip_ua" });
    assert.deepEqual(uaConfig({ mode: "captcha", bind: "none" }), UA_DEFAULTS);
  });

  it("falls back to the default when difficulty, ttl_s, rps, window_s or duration_s is 0", () => {
    assert.deepEqual(uaConfig({ difficulty: 0, ttl_s: 0, rps: 0, window_s: 0, duration_s: 0 }), UA_DEFAULTS);
  });

  it("keeps a stored blocked_pct of 0", () => {
    assert.equal(uaConfig({ blocked_pct: 0 }).blocked_pct, 0);
  });
});

describe("uaConfig verified bots", () => {
  it("lets verified bots through when the host has no setting (stored before 1.11)", () => {
    assert.equal(uaConfig({ mode: "js" }).verified_bots, true);
    assert.equal(UA_DEFAULTS.verified_bots, true);
  });
  it("keeps it off when turned off", () => {
    assert.equal(uaConfig({ verified_bots: false }).verified_bots, false);
  });
});
