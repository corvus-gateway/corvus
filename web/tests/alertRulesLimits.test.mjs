import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const page = readFileSync(new URL("../src/pages/Alerts.tsx", import.meta.url), "utf8");
const rules = page.slice(page.indexOf("function Rules("), page.indexOf("function History("));
const server = readFileSync(new URL("../../control/internal/alerts/settings.go", import.meta.url), "utf8");
const inputs = rules.match(/<NumberInput\b[\s\S]*?\/>/g) ?? [];

function field(value) {
  const input = inputs.find((tag) => tag.includes(value));
  assert.ok(input, "missing Rules input for " + value);
  return input;
}

describe("alert Rules form", () => {
  it("submits Save rules through the form", () => {
    const form = rules.match(/<form\b[\s\S]*?<\/form>/)?.[0];
    assert.ok(form);
    assert.match(form, /<form\b[^>]*\bonSubmit=/);
    assert.match(form, /<Button\b[^>]*\btype="submit"[^>]*>[\s\S]*?\bt\("rulesSave"\)/);
  });

  it("locks the cooldown limits in minutes to the server limits in seconds", () => {
    const cooldown = field("s.cooldown_s");
    const range = server.match(/s\.CooldownS\s*<\s*(\d+)\s*\|\|\s*s\.CooldownS\s*>\s*(\d+)/);
    assert.ok(range, "missing cooldown range in settings.go");
    assert.match(cooldown, /\bmin=\{1\}/);
    assert.match(cooldown, /\bmax=\{1440\}/);
    assert.deepEqual(range.slice(1).map(Number), [60, 1440 * 60]);
  });

  it("bounds threshold and minimum requests and keeps the per-rule window limits", () => {
    for (const value of ["cfg.threshold", "cfg.min_requests"]) {
      assert.match(field(value), /\bmin=\{0\}/);
      assert.match(field(value), /\bmax=\{1000000000\}/);
    }
    assert.match(server, /r\.Threshold < 0 \|\| r\.Threshold > 1e9/);
    assert.match(server, /r\.MinRequests < 0 \|\| r\.MinRequests > 1e9/);
    const window = field("cfg.window_s");
    assert.match(window, /\bmin=\{1\}/);
    assert.match(window, /\bmax=\{HOUR_WINDOW_RULES\.has\(info\.id\) \? 60 : 1440\}/);
  });
});
