import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { isScanExclude, normalizeScanExclude } from "../src/lib/scanExclude.ts";

describe("normalizeScanExclude", () => {
  it("accepts a domain or a domain with a path prefix", () => {
    const cases = [
      ["app.example.com", "app.example.com"],
      [" App.Example.COM/api/auth/ ", "app.example.com/api/auth/"],
      ["https://shop.example.com/Login", "shop.example.com/Login"],
      ["http://shop.example.com", "shop.example.com"],
      ["*.example.org/", "*.example.org"],
      ["localhost/v1/token", "localhost/v1/token"],
    ];
    for (const [input, want] of cases) assert.equal(normalizeScanExclude(input), want, input);
  });
  it("rejects what the server rejects", () => {
    for (const bad of ["", "  ", "/api/auth", "not a domain", "exa_mple.com", "app.example.com/a b", "app.example.com/a?x=1",
      "app.example.com/a#top", "app.example.com/api%2Fauth", "app.example.com/caf%C3%A9", "app.example.com/50%", "app.example.com/" + "a".repeat(200), "-bad.example.com"]) {
      assert.equal(normalizeScanExclude(bad), null, bad);
      assert.equal(isScanExclude(bad), false, bad);
    }
    assert.equal(isScanExclude("app.example.com/" + "a".repeat(199)), true);
  });
});
