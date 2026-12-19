import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { evasionIn, fromSkip, parseSignatures, skipError, toSkip } from "../src/lib/ruleSkip.ts";

describe("rule skip lists", () => {
  it("round-trips the stored list", () => {
    const list = ["challenge", "exploits:sqli", "exploits:xss", "body:react2shell"];
    const s = fromSkip(list);
    assert.deepEqual(s, { challenge: true, exploits: "some", categories: ["sqli", "xss"], body: "some", signatures: ["react2shell"] });
    assert.deepEqual(toSkip(s), list);
  });
  it("a whole check wins over its parts", () => {
    const s = fromSkip(["exploits", "exploits:sqli", "body"]);
    assert.equal(s.exploits, "all");
    assert.deepEqual(s.categories, []);
    assert.equal(s.body, "all");
    assert.deepEqual(toSkip({ challenge: false, exploits: "all", categories: ["sqli"], body: "none", signatures: ["x"] }), ["exploits"]);
  });
  it("parses typed signature ids", () => {
    assert.deepEqual(parseSignatures(" React2Shell, log4shell\nlog4shell "), ["react2shell", "log4shell"]);
    assert.deepEqual(parseSignatures(""), []);
  });
  it("reports empty lists and bad ids", () => {
    assert.equal(skipError(fromSkip([])), "required");
    assert.equal(skipError(fromSkip(null)), "required");
    assert.equal(skipError({ challenge: false, exploits: "some", categories: [], body: "none", signatures: [] }), "required");
    assert.equal(skipError({ challenge: true, exploits: "none", categories: [], body: "some", signatures: ["bad id!"] }), "signature");
    assert.equal(skipError(fromSkip(["challenge"])), null);
  });
  it("refuses results of bodies that could not be inspected", () => {
    const s = fromSkip(["body:regex-error", "body:php-object", "body:multipart-anomaly"]);
    assert.equal(skipError(s), "evasion");
    assert.deepEqual(evasionIn(s), ["regex-error", "multipart-anomaly"]);
    assert.equal(skipError(fromSkip(["body:too_large"])), null);
    assert.deepEqual(evasionIn(fromSkip(["body"])), []);
  });
});
