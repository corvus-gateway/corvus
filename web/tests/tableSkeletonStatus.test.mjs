import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const display = readFileSync(new URL("../src/components/ui/display.tsx", import.meta.url), "utf8");

// The body of TableSkeleton, from its signature to the next top-level export.
const start = display.indexOf("export function TableSkeleton(");
assert.notEqual(start, -1, "display.tsx has no export function TableSkeleton");
const next = display.indexOf("\nexport ", start + 1);
const body = display.slice(start, next === -1 ? undefined : next);

describe("TableSkeleton loading status", () => {
  it("is a status region", () => {
    assert.match(body, /role="status"/, "TableSkeleton must keep role=\"status\"");
  });

  it("gives screen readers the translated Loading text", () => {
    assert.match(body, /<span className="sr-only">\{\w+ \? t\("loadingData"\) : ""\}<\/span>/, "TableSkeleton must hold a visually hidden loadingData text");
  });

  it("puts the text in after the empty region is on the page, so it is announced", () => {
    // Text that arrives together with a new live region is often not read out (checked with
    // Narrator and Edge); a change inside a region that is already there is.
    assert.match(body, /useEffect\(/, "the text must be set from an effect, after mounting");
    assert.match(body, /setTimeout\(/, "the text must be set a moment after mounting");
    assert.match(body, /clearTimeout\(/, "the timer must be cleared when the skeleton goes away");
  });

  it("does not hold back the announcement with aria-busy", () => {
    assert.doesNotMatch(body, /aria-busy="true"/, "aria-busy=\"true\" keeps screen readers from reading the status");
  });
});
