import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const audit = readFileSync(new URL("../src/pages/Audit.tsx", import.meta.url), "utf8");

describe("Audit log details button", () => {
  it("names each Details button after its entry's action and target", () => {
    assert.match(
      audit,
      /aria-label=\{`\$\{t\("details"\)\}: \$\{actionLabel\(a\.action, lang\)\}\$\{a\.target \? ` \$\{a\.target\}` : ""\}`\}/,
      "Details button must include the action label and the target",
    );
    assert.doesNotMatch(audit, /aria-label=\{t\("details"\)\}/, "Details button must not use the bare Details label");
  });

  it("hides the chevron icon from assistive technology", () => {
    assert.match(audit, /<ChevronDown className=\{cn\("h-4 w-4 transition", isOpen && "rotate-180"\)\} aria-hidden \/>/);
  });
});
