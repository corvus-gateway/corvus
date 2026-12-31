import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const page = readFileSync(new URL("../src/pages/Alerts.tsx", import.meta.url), "utf8");
const api = readFileSync(new URL("../../control/internal/api/alerts.go", import.meta.url), "utf8");

describe("Alert channel form limits", () => {
  it("caps the channel name at the 64 characters the server accepts", () => {
    assert.match(page, /<Input id=\{id\} maxLength=\{64\} value=\{f\.name\}/);
    assert.match(api, /DisplayName\(c\.Name, 64\)/, "server name limit changed, update the form");
  });
});
