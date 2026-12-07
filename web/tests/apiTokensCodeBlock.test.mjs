import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const page = readFileSync(new URL("../src/pages/ApiTokens.tsx", import.meta.url), "utf8");
const display = readFileSync(new URL("../src/components/ui/display.tsx", import.meta.url), "utf8");

// Returns the text of every `<CodeBlock ...>` or `<CodeBlock ... />` tag, including tags that
// span several lines. Braces are tracked so that `>` inside `{...}` (e.g. "<token>") is skipped.
function codeBlockTags(src) {
  const tags = [];
  const re = /<CodeBlock\b/g;
  let m;
  while ((m = re.exec(src)) !== null) {
    let depth = 0;
    let i = m.index;
    for (; i < src.length; i++) {
      const c = src[i];
      if (c === "{") depth++;
      else if (c === "}") depth--;
      else if (c === ">" && depth === 0) break;
    }
    tags.push(src.slice(m.index, i + 1));
  }
  return tags;
}

// The body of an exported function, from its signature to the next top-level export.
function functionBody(src, name) {
  const start = src.indexOf(`export function ${name}(`);
  assert.notEqual(start, -1, `display.tsx has no export function ${name}`);
  const next = src.indexOf("\nexport ", start + 1);
  return src.slice(start, next === -1 ? undefined : next);
}

describe("API tokens scrape config", () => {
  it("does not define a page-local CodeBlock (function or const)", () => {
    assert.equal(/\b(function|const|let|var|class)\s+CodeBlock\b/.test(page), false,
      "ApiTokens still defines its own CodeBlock");
  });

  it("imports the shared CodeBlock from the display module, even across lines", () => {
    const imp = /import\s*\{[^}]*\bCodeBlock\b[^}]*\}\s*from\s*"\.\.\/components\/ui\/display"/;
    assert.match(page, imp, "ApiTokens does not import the shared CodeBlock");
  });

  it("uses the shared CodeBlock exactly twice, each with code={scrapeConfig(...)}", () => {
    const tags = codeBlockTags(page);
    assert.equal(tags.length, 2, `expected 2 CodeBlock uses (Prometheus card and token dialog), found ${tags.length}`);
    for (const tag of tags) {
      assert.match(tag, /\scode=\{scrapeConfig\(/, `CodeBlock does not get code={scrapeConfig(...)}: ${tag}`);
      assert.doesNotMatch(tag, /\stext=/, `CodeBlock still uses the old text prop: ${tag}`);
    }
  });

  it("the shared CodeBlock is keyboard-scrollable and copies with the toast", () => {
    const body = functionBody(display, "CodeBlock");
    assert.match(body, /tabIndex=\{0\}/, "shared CodeBlock region is not focusable");
    assert.match(body, /role="region"/, "shared CodeBlock region has no role=region");
    assert.match(body, /overflow-auto/, "shared CodeBlock region is not scrollable");
    assert.match(body, /aria-label=\{t\("codeRegion"\)\}/, "shared CodeBlock region is not labelled");
    assert.match(body, /toast\.success\(t\("copied"\)\)/, "shared CodeBlock copy does not show the copied toast");
  });
});
