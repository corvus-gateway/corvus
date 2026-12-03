import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";
import { HINTS, hintLink } from "../src/lib/hints.ts";

const repo = new URL("../../", import.meta.url);
const read = (path) => readFileSync(new URL(path, repo), "utf8");

describe("hintLink", () => {
  it("returns null for a missing or unknown code", () => {
    assert.equal(hintLink(undefined, "en"), null);
    assert.equal(hintLink("", "en"), null);
    assert.equal(hintLink("nope", "en"), null);
  });

  it("links to the anchor of the troubleshooting page, with a ko/ prefix for Korean only", () => {
    assert.equal(hintLink("acme.caa", "en"), "https://corvusgateway.org/docs/reference/troubleshooting/#acme-caa");
    assert.equal(hintLink("acme.caa", "ko"), "https://corvusgateway.org/ko/docs/reference/troubleshooting/#acme-caa");
    assert.equal(hintLink("acme.caa", "de"), "https://corvusgateway.org/docs/reference/troubleshooting/#acme-caa");
    assert.equal(hintLink("net.tls", "en"), "https://corvusgateway.org/docs/reference/troubleshooting/#outbound-errors");
  });
});

describe("HINTS", () => {
  for (const lang of ["en", "ko"]) {
    it(`every anchor exists on the ${lang} troubleshooting page`, () => {
      const page = read(`website/${lang}/reference/troubleshooting.md`);
      const missing = Object.entries(HINTS)
        .filter(([, h]) => !page.includes(`{ #${h.anchor} }`))
        .map(([code, h]) => `${code} → #${h.anchor}`);
      assert.deepEqual(missing, []);
    });
  }

  it("every code is one the control plane emits (control/internal/hints/hints.go)", () => {
    const go = read("control/internal/hints/hints.go");
    const unknown = Object.keys(HINTS).filter((code) => !go.includes(`"${code}"`));
    assert.deepEqual(unknown, []);
  });
});
