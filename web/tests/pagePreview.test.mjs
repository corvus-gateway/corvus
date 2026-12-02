import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { escapeHtml, previewPage } from "../src/lib/pagePreview.ts";

const fixedNow = new Date("2026-12-02T12:00:00Z");

describe("escapeHtml", () => {
  it("escapes HTML special characters", () => {
    assert.equal(
      escapeHtml("<a href=\"x\">'&'</a>"),
      "&lt;a href=&quot;x&quot;&gt;&#39;&amp;&#39;&lt;/a&gt;",
    );
  });
});

describe("previewPage", () => {
  const tpl = "<h1>{{STATUS}}</h1><p>{{RID}} {{HOST}} {{IP}} {{TIME}}</p>";

  it("substitutes all five placeholders for the block page using the supplied time", () => {
    assert.equal(
      previewPage(tpl, "block", fixedNow),
      "<h1>403</h1><p>4f6c1e0b9a2d4c7e8b3a5f1d2c6e9a0b www.example.com 203.0.113.7 Wed, 02 Dec 2026 12:00:00 GMT</p>",
    );
  });

  it("uses status 502 for the error page", () => {
    assert.equal(
      previewPage(tpl, "error", fixedNow),
      "<h1>502</h1><p>4f6c1e0b9a2d4c7e8b3a5f1d2c6e9a0b www.example.com 203.0.113.7 Wed, 02 Dec 2026 12:00:00 GMT</p>",
    );
  });

  it("replaces unknown uppercase placeholders with empty string", () => {
    assert.equal(previewPage("before[{{FOO}}]after", "block", fixedNow), "before[]after");
  });

  it("leaves lowercase or spaced placeholders and template HTML untouched", () => {
    const raw = "<div class=\"x\">{{host}} and {{ HOST }}</div>";
    assert.equal(previewPage(raw, "block", fixedNow), raw);
  });
});
