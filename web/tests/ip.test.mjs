import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { isIpOrCidr, isListRef, isV6 } from "../src/lib/ip.ts";

describe("isIpOrCidr", () => {
  it("accepts IPv4 and IPv6 addresses and prefixes", async (t) => {
    const cases = [
      "10.0.0.0/8",
      " 203.0.113.7 ",
      "10.0.0.0/32",
      "0.0.0.0/0",
      "::",
      "::1",
      "2001:db8::/128",
      "::ffff:192.0.2.1",
      "1:2:3:4:5:6:7:8",
    ];

    for (const input of cases) {
      await t.test(JSON.stringify(input), () => {
        assert.equal(isIpOrCidr(input), true);
      });
    }
  });

  it("rejects malformed addresses, prefixes and host names", async (t) => {
    const cases = [
      "",
      "10.0.0.0/33",
      "256.1.1.1",
      "01.2.3.4",
      "1.2.3",
      "1.2.3.4/",
      "1.2.3.4/8/9",
      "1.2.3.4/0008",
      "/8",
      "2001:db8::/129",
      "::ffff:192.0.2.256",
      "1:2:3:4:5:6:7:8:9",
      "1::2::3",
      "1:2:3:4:5:6:7::8",
      "fe80::1%eth0",
      "12345::1",
      "example.com",
    ];

    for (const input of cases) {
      await t.test(JSON.stringify(input), () => {
        assert.equal(isIpOrCidr(input), false);
      });
    }
  });
});

describe("isV6", () => {
  it("needs a colon and at most one ::", () => {
    assert.equal(isV6("2001:db8::1"), true);
    assert.equal(isV6("192.0.2.1"), false);
    assert.equal(isV6("1::2::3"), false);
  });
});

describe("isListRef", () => {
  it("matches list:<id> only", async (t) => {
    const cases = [
      ["list:12", true],
      ["list:0", true],
      ["list:", false],
      ["list:abc", false],
      ["list:1 ", false],
      ["List:1", false],
    ];

    for (const [input, expected] of cases) {
      await t.test(JSON.stringify(input), () => {
        assert.equal(isListRef(input), expected);
      });
    }
  });
});
