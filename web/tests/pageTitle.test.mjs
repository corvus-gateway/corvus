import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { findNav, flat, pageTitle } from "../src/components/layout/nav.ts";

const PRODUCT = "Corvus AWPG";

describe("browser tab title", () => {
  it("uses the product name alone when there is no page name", () => {
    assert.equal(pageTitle(undefined, PRODUCT), PRODUCT);
    assert.equal(pageTitle("", PRODUCT), PRODUCT);
  });

  it("puts the page name before the product name", () => {
    assert.equal(pageTitle("Proxy hosts", PRODUCT), `Proxy hosts · ${PRODUCT}`);
    assert.equal(pageTitle("프록시 호스트", PRODUCT), `프록시 호스트 · ${PRODUCT}`);
  });

  it("every nav target resolves to its own label", () => {
    // findNav is what the shell uses. A route that resolves to nothing keeps
    // the plain product name, which is the problem #718 fixes.
    for (const item of flat) {
      const found = findNav(item.to);
      assert.ok(found, `findNav(${item.to}) returned nothing`);
      assert.equal(found.label, item.label, `${item.to} matched the wrong nav item`);
    }
  });

  it("an unknown route falls back to the plain product name", () => {
    assert.equal(findNav("/not-a-real-page"), undefined);
    assert.equal(pageTitle(undefined, PRODUCT), PRODUCT);
  });
});
