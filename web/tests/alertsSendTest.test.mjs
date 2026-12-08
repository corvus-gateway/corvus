import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const alerts = readFileSync(new URL("../src/pages/Alerts.tsx", import.meta.url), "utf8");

describe("Alerts send test", () => {
  it("shows progress on the channel and blocks a second send while a test runs", () => {
    assert.match(alerts, /loading=\{testing\.includes\(c\.id\)\}/,
      "Send test must show a spinner on that channel's button while the test runs");
    assert.match(alerts, /disabled: testing\.includes\(c\.id\)/,
      "Send test must disable that channel's menu item while the test runs");
    assert.match(alerts, /if \(testingRef\.current\.has\(c\.id\)\) return;/,
      "Send test must not send a second message while the same channel is already being tested");
  });
});
