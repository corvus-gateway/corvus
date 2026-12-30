import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const page = readFileSync(new URL("../src/pages/Certificates.tsx", import.meta.url), "utf8");
const api = readFileSync(new URL("../../control/internal/api/resources.go", import.meta.url), "utf8");

describe("Certificate form limits", () => {
  it("caps the name at 100 characters to match certNameMaxRunes", () => {
    assert.match(page, /<Input id=\{id\} value=\{upload\.name\} maxLength=\{100\}/);
    assert.match(api, /certNameMaxRunes = 100/, "server name limit changed, update the form");
  });
});
