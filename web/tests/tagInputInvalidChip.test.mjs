import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

// An invalid TagInput chip must not rely on red alone (WCAG 1.4.1): it also
// shows an icon and carries a "not valid" text for screen readers.

const src = (path) => readFileSync(new URL(`../src/${path}`, import.meta.url), "utf8");
const form = src("components/ui/form.tsx");

// The body of TagInput, from its signature to the next top-level export.
const start = form.indexOf("export function TagInput(");
assert.notEqual(start, -1, "form.tsx has no export function TagInput");
const next = form.indexOf("\nexport ", start + 1);
const body = form.slice(start, next === -1 ? undefined : next);

// The chip loop, from value.map to the draft <input>.
const chips = body.slice(body.indexOf("value.map("), body.indexOf("<input"));

describe("TagInput invalid chip", () => {
  it("works out validity once per chip", () => {
    assert.match(chips, /const bad = !!validate && !validate\(v\);/, "chip must compute validity once as `bad`");
    assert.equal(chips.match(/validate\(v\)/g)?.length, 1, "validate(v) must be called once per chip");
  });

  it("keeps the red border and text on an invalid chip", () => {
    assert.match(chips, /bad && "border-danger\/50 text-danger"/);
  });

  it("shows an aria-hidden AlertTriangle icon only when invalid", () => {
    assert.match(chips, /\{bad && <AlertTriangle className="[^"]*" aria-hidden \/>\}/);
  });

  it("reads 'not valid' through an sr-only text only when invalid", () => {
    assert.match(chips, /\{bad && <span id=\{badId\} className="sr-only">\{`, \$\{t\("notValid"\)\}`\}<\/span>\}/,
      "the sr-only text must be one string: a text node holding only \", \" makes Narrator pause on silence");
  });

  it("describes the remove button with that text, so Tab-only users hear it", () => {
    assert.match(chips, /const badId = bad \? `[^`]*` : undefined;/, "badId must be set only for an invalid chip");
    assert.match(chips, /<button\b[^>]*aria-describedby=\{badId\}/, "remove button must point aria-describedby at the sr-only text");
  });
});

describe("notValid a11y text", () => {
  const copies = {
    "locales/a11y.i18n.ts": "ko",
    "locales/en/a11y.ts": "en",
    "locales/de/a11y.ts": "de",
    "locales/es/a11y.ts": "es",
    "locales/fr/a11y.ts": "fr",
    "locales/nl/a11y.ts": "nl",
    "locales/zh/a11y.ts": "zh",
    "locales/ru/a11y.ts": "ru",
    "locales/ja/a11y.ts": "ja",
    // No a11y.ts yet (#583), so the key sits in the main dictionary.
  };
  for (const [path, lang] of Object.entries(copies)) {
    it(`is translated for ${lang}`, () => {
      assert.match(src(path), /\n\s*notValid: "[^"]+",/, `${path} has no notValid text`);
    });
  }
});
