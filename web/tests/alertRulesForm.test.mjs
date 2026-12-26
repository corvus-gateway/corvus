import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const src = (rel) => readFileSync(new URL(`../src/${rel}`, import.meta.url), "utf8");

describe("Alerts Rules tab field limits", () => {
  it("checks the cooldown range against settings.go (60..86400 seconds = 1..1440 minutes)", () => {
    const go = src("../../control/internal/alerts/settings.go");
    const page = src("pages/Alerts.tsx");
    const match = go.match(/CooldownS < (\d+) \|\| s\.CooldownS > (\d+)/);
    assert.ok(match, "settings.go cooldown bounds not found");
    const minMinutes = Number(match[1]) / 60;
    const maxMinutes = Number(match[2]) / 60;
    assert.equal(minMinutes, 1);
    assert.equal(maxMinutes, 1440);
    assert.match(page, new RegExp(`min=\\{${minMinutes}\\} max=\\{${maxMinutes}\\} value=\\{Math\\.round\\(s\\.cooldown_s / 60\\)\\}`),
      "cooldown field must use the server's minute range");
  });

  it("checks threshold and minimum requests against the 1e9 server limit", () => {
    const go = src("../../control/internal/alerts/settings.go");
    const page = src("pages/Alerts.tsx");
    assert.match(go, /Threshold > 1e9/, "settings.go threshold limit not found");
    assert.match(go, /MinRequests > 1e9/, "settings.go min_requests limit not found");
    assert.equal((page.match(/max=\{1000000000\}/g) || []).length, 2,
      "threshold and min_requests must both cap at 1e9");
  });

  it("saves through a form submit so the browser enforces min/max and Enter saves", () => {
    const page = src("pages/Alerts.tsx");
    assert.match(page, /<form onSubmit=\{\(e\) => \{ e\.preventDefault\(\); void save\(\); \}\}/,
      "Rules tab must wrap its fields in a form that submits");
    assert.match(page, /<Button type="submit" variant="primary" loading=\{busy\} disabled=\{!dirty\}>/,
      "Save must be a submit button");
    assert.doesNotMatch(page, /onClick=\{save\}/, "Save must not bypass form validation");
  });
});
