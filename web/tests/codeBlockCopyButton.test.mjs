import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const display = readFileSync(new URL("../src/components/ui/display.tsx", import.meta.url), "utf8");

// The body of CodeBlock, from its signature to the next top-level export.
const start = display.indexOf("export function CodeBlock(");
assert.notEqual(start, -1, "display.tsx has no export function CodeBlock");
const next = display.indexOf("\nexport ", start + 1);
const body = display.slice(start, next === -1 ? undefined : next);

// The opening tag of the copy button (the one that calls onCopy).
const button = body.match(/<button\b[^>]*onClick=\{onCopy\}[^>]*>/)?.[0] ?? "";

describe("CodeBlock copy button", () => {
  it("exists", () => {
    assert.notEqual(button, "", "CodeBlock has no copy button calling onCopy");
  });

  it("shows a tooltip with the same text as its accessible name", () => {
    assert.match(button, /aria-label=\{t\("copy"\)\}/, "copy button must keep its Copy accessible name");
    assert.match(button, /title=\{t\("copy"\)\}/, "copy button must show a Copy tooltip");
  });

  it("hides the Check and Copy icons from assistive technology", () => {
    assert.match(body, /<Check className="[^"]*" aria-hidden \/>/, "Check icon must be aria-hidden");
    assert.match(body, /<Copy className="[^"]*" aria-hidden \/>/, "Copy icon must be aria-hidden");
  });
});
