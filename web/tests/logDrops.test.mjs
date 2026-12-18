import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

// Access log records the gateway could not deliver (their security events were not
// counted) must be visible: a note on the dashboard and the log_dropped alert rule.
const src = (p) => readFileSync(new URL(p, import.meta.url), "utf8");
const dashboard = src("../src/pages/Dashboard.tsx");
const alerts = src("../src/pages/Alerts.tsx");

describe("dropped access log records", () => {
  it("the dashboard shows the count of the last hour", () => {
    assert.match(dashboard, /overview\?\.gateway\?\.log_dropped_1h\s*&&/);
    assert.match(dashboard, /t\("logDropsNote", \{ n: fmtNum\(overview\.gateway\.log_dropped_1h\) \}\)/);
  });

  it("the alert rule is listed, with a window of at most an hour", () => {
    assert.match(alerts, /const RULE_IDS = \[[^\]]*"log_dropped"/);
    assert.match(alerts, /HOUR_WINDOW_RULES = new Set\(\[[^\]]*"log_dropped"/);
  });

  it("the strings exist in Korean and English", () => {
    for (const f of ["../src/locales/ko.ts", "../src/locales/en.ts"]) assert.match(src(f), /logDropsNote: "[^"]*\{n\}/);
    for (const f of ["../src/locales/alerts.ts", "../src/locales/alerts.en.ts"]) {
      assert.match(src(f), /rule_log_dropped: "/);
      assert.match(src(f), /alt_log_dropped: "/);
    }
  });
});
