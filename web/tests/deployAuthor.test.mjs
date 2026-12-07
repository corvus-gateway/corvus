import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

// The locale sources are TypeScript, which node --test cannot import directly,
// so read the key's value out of each source file.
const valueOf = (file) => {
  const src = readFileSync(new URL(`../src/locales/${file}`, import.meta.url), "utf8");
  return src.match(/deploySystemAuthor:\s*"([^"]*)"/)?.[1];
};

const page = readFileSync(new URL("../src/pages/Deployments.tsx", import.meta.url), "utf8");

describe("deployment author fallback label", () => {
  it("is translated in the source dictionaries instead of the English word", () => {
    const en = valueOf("en.ts");
    const ko = valueOf("ko.ts");
    assert.equal(en, "System", `'System' !== ${en}`);
    assert.equal(ko, "시스템", `'시스템' !== ${ko}`);
  });

  it("is rendered through t() in Deployments.tsx", () => {
    assert.match(page, /\{v\.email \|\| t\("deploySystemAuthor"\)\}/, "Deployments.tsx does not render t(\"deploySystemAuthor\")");
  });
});

describe("deployment window and View files wiring", () => {
  it("submits the deploy message field with Enter through a form", () => {
    assert.match(page, /<form onSubmit=\{\(e\) => \{ e\.preventDefault\(\); void deploy\(\); \}\}>/, "deploy message field is not in a form");
  });

  it("guards deploy with a synchronous ref so a second Enter cannot start another deploy", () => {
    assert.match(page, /if \(deployingRef\.current\) return;/, "deploy has no ref-based double-submit guard");
  });

  it("shows the spinner only on the version whose files are loading", () => {
    assert.match(page, /loading=\{viewingId === v\.id\}/, "View files spinner is not tied to the loading version id");
    assert.match(page, /setViewingId\(\(cur\) => \(cur === v\.id \? null : cur\)\)/, "a finished request can clear another version's spinner");
  });
});
