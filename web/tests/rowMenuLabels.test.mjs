import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const src = (rel) => readFileSync(new URL(`../src/${rel}`, import.meta.url), "utf8");

describe("RowMenu labels", () => {
  it("requires a label on RowMenu", () => {
    const overlay = src("components/ui/overlay.tsx");
    assert.match(
      overlay,
      /export function RowMenu\(\{ items, label \}: \{ items: MenuItem\[\]; label: string \}\)/,
      "RowMenu must require a label",
    );
    assert.doesNotMatch(
      overlay,
      /label \?\? t\("actions"\)/,
      "RowMenu must not fall back to a generic Actions label",
    );
  });

  for (const page of ["Streams.tsx", "RedirectionHosts.tsx", "Waitrooms.tsx"]) {
    it(`names the row Actions menu on ${page}`, () => {
      assert.match(
        src(`pages/${page}`),
        /<RowMenu label=\{t\("actionsFor", /,
        `${page}: RowMenu has no record-specific label`,
      );
    });
  }
});
