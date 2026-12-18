import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { argName, isArgField, isArgName, isNamedField } from "../src/lib/ruleArgs.ts";

describe("rule argument names", () => {
  it("normalises names the way the gateway compares them (PHP-style, lower case)", () => {
    assert.equal(argName("rest.route"), "rest_route");
    assert.equal(argName("REST_ROUTE[]"), "rest_route");
    assert.equal(argName("rest[route"), "rest_route");
    assert.equal(argName("a.b[c.d"), "a_b_c.d");
  });

  it("accepts the names the server accepts", () => {
    for (const n of ["rest_route", "rest.route", "ids[]", "a-b"]) assert.ok(isArgName(n), n);
    for (const n of ["", "a=b", "a b", "[x]", "x".repeat(129)]) assert.ok(!isArgName(n), n);
  });

  it("knows which fields carry a name", () => {
    assert.ok(isArgField("http.query_arg") && isArgField("http.body_arg"));
    assert.ok(!isArgField("http.header") && isNamedField("http.header"));
    assert.ok(!isNamedField("http.query_decoded") && !isNamedField("http.path_normalized"));
  });
});
