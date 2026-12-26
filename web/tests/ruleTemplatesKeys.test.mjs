import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const src = readFileSync(new URL("../src/components/RuleTemplates.tsx", import.meta.url), "utf8");

describe("Rule template picker", () => {
  it("is a radio group with arrow key handling and one tab stop", () => {
    assert.match(src, /role="radiogroup"/, "the template list must be a radio group");
    assert.match(src, /onKeyDown=\{tplKeys\.onKeyDown\}/, "the radio group must handle the arrow keys");
    assert.match(
      src,
      /const tplKeys = radioKeys\(templateIds, sel \|\| null, setSel\);/,
      "the list must use radioKeys over the template ids and the chosen one",
    );
    assert.match(src, /tabIndex=\{tplKeys\.tabIndex\(x\.id\)\}/, "only one template may be a tab stop");
  });

  it("marks each template as a radio button with its checked state", () => {
    assert.match(src, /role="radio"/, "each template must be a radio button");
    assert.match(src, /aria-checked=\{sel === x\.id\}/, "each template must report whether it is checked");
    assert.match(src, /onClick=\{\(\) => setSel\(x\.id\)\}/, "choosing with the mouse must still set the template");
  });

  it("no longer announces a list box without the keys to use it", () => {
    assert.doesNotMatch(src, /role="listbox"/, "a list box must not be announced without arrow keys");
    assert.doesNotMatch(src, /role="option"/, "options belong to a list box, not a radio group");
    assert.doesNotMatch(src, /aria-selected=/, "a radio group reports aria-checked instead");
  });
});
