import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { logQueryFor } from "../src/lib/ip.ts";

describe("logQueryFor", () => {
  it("keeps addresses as they are", () => {
    assert.equal(logQueryFor("203.0.113.7"), "203.0.113.7");
    assert.equal(logQueryFor("2001:db8::5"), "2001:db8::5");
  });
  it("searches an IPv6 /64 by the groups its addresses start with", () => {
    assert.equal(logQueryFor("2001:db8:1:2::/64"), "2001:db8:1:2:");
    for (const ip of ["2001:db8:1:2::1", "2001:db8:1:2:aaaa::1"]) assert.ok(ip.includes(logQueryFor("2001:db8:1:2::/64")));
    assert.equal(logQueryFor("2001:db8::/64"), "2001:db8");
  });
});
