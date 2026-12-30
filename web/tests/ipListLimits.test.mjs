import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const page = readFileSync(new URL("../src/pages/IpLists.tsx", import.meta.url), "utf8");
const rules = readFileSync(new URL("../../control/internal/validate/rules.go", import.meta.url), "utf8");

describe("IP list form limits", () => {
  it("caps the name at 64 characters to match validate.IPList", () => {
    assert.match(page, /<Input id=\{id\} value=\{f\.name\} disabled=\{ro\} maxLength=\{64\}/);
    assert.match(rules, /DisplayName\(l\.Name, 64\)/, "server name limit changed, update the form");
  });
});
