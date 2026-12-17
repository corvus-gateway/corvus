import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { pageTitle } from "../src/components/layout/nav.ts";

const t = (key) => ({ navHosts: "Proxy hosts", navDashboard: "Dashboard" })[key] ?? key;

describe("pageTitle", () => {
  it("uses the translated page name for a known route", () => {
    assert.equal(pageTitle("/proxy-hosts", t), "Proxy hosts · Corvus AWPG");
    assert.equal(pageTitle("/", t), "Dashboard · Corvus AWPG");
  });

  it("matches nested routes to their parent nav item", () => {
    assert.equal(pageTitle("/proxy-hosts/42", t), "Proxy hosts · Corvus AWPG");
  });

  it("keeps the bare product name for an unknown route", () => {
    assert.equal(pageTitle("/does-not-exist", t), "Corvus AWPG");
  });

  it("uses whatever the console locale returns", () => {
    assert.equal(pageTitle("/proxy-hosts", () => "프록시 호스트"), "프록시 호스트 · Corvus AWPG");
  });
});
