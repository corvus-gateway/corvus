import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { alertRulesDirty } from "../src/lib/alertRules.ts";

const infos = [
  { id: "error_rate", default: { enabled: false, threshold: 5, window_s: 300, severity: "warning" } },
  { id: "exploit", default: { enabled: true, severity: "critical" } },
];
const saved = () => ({
  cooldown_s: 900,
  language: "ko",
  rules: { error_rate: { enabled: true, threshold: 5, window_s: 300, severity: "warning" } },
});

describe("alertRulesDirty", () => {
  it("is clean when the form equals the saved settings", () => {
    assert.equal(alertRulesDirty(saved(), saved(), infos), false);
  });

  it("is dirty when a saved value changes", () => {
    const form = saved();
    form.rules.error_rate.threshold = 10;
    assert.equal(alertRulesDirty(form, saved(), infos), true);
  });

  it("is dirty when a global setting changes", () => {
    const form = saved();
    form.cooldown_s = 60;
    assert.equal(alertRulesDirty(form, saved(), infos), true);
  });

  it("is clean when a rule is switched on and back off without a saved entry", () => {
    const form = saved();
    form.rules.exploit = { enabled: true, severity: "critical" };
    form.rules.exploit.enabled = false;
    form.rules.exploit.enabled = true;
    assert.equal(alertRulesDirty(form, saved(), infos), false);
  });

  it("is dirty when a rule without a saved entry is changed", () => {
    const form = saved();
    form.rules.exploit = { enabled: false, severity: "critical" };
    assert.equal(alertRulesDirty(form, saved(), infos), true);
  });
});
