import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { describe, it } from "node:test";
import { areaLabels, verbLabels } from "../src/lib/auditLabels.ts";

const repo = new URL("../../", import.meta.url);

function goFiles(relDir) {
  const out = [];
  for (const entry of readdirSync(new URL(relDir, repo), { withFileTypes: true })) {
    const child = `${relDir}${entry.name}`;
    if (entry.isDirectory()) {
      out.push(...goFiles(`${child}/`));
    } else if (entry.name.endsWith(".go") && !entry.name.endsWith("_test.go")) {
      out.push(child);
    }
  }
  return out;
}

function collectServerActions() {
  const actions = new Set([
    // Passed via variables or maps rather than direct literals at the call site:
    "ip_list.create",
    "ip_list.update",
    "page.update",
    "page.reset",
    "signin_user.end_sessions",
    "signin_user.reset_mfa",
    "under_attack.activate",
    "under_attack.deactivate",
    "exception.create",
    "exception.update",
    "exception.enable",
    "exception.disable",
    "exception.delete",
  ]);
  const apiAuditRe = /\bs\.audit\([^,]+,\s*"([a-z0-9_]+\.[a-z0-9_]+)"/g;
  const storeAuditRe = /\bAudit\([^,]+,\s*[^,]+,\s*"([a-z0-9_]+\.[a-z0-9_]+)"/g;

  for (const file of goFiles("control/")) {
    const src = readFileSync(new URL(file, repo), "utf8");
    for (const re of [apiAuditRe, storeAuditRe]) {
      for (const m of src.matchAll(re)) {
        actions.add(m[1]);
      }
    }
  }
  return [...actions].sort();
}

describe("auditLabels", () => {
  it("keeps en and ko areaLabels keys identical", () => {
    assert.deepEqual(
      Object.keys(areaLabels.en ?? {}).sort(),
      Object.keys(areaLabels.ko ?? {}).sort(),
    );
  });

  it("keeps en and ko verbLabels keys identical", () => {
    assert.deepEqual(
      Object.keys(verbLabels.en ?? {}).sort(),
      Object.keys(verbLabels.ko ?? {}).sort(),
    );
  });

  it("defines an English area and verb label for every server audit action", () => {
    const enAreas = areaLabels.en ?? {};
    const enVerbs = verbLabels.en ?? {};
    const missing = [];
    for (const action of collectServerActions()) {
      const [area, verb] = action.split(".");
      if (!enAreas[area] || !enVerbs[verb]) {
        missing.push(
          `${action} (missing:${!enAreas[area] ? ` area=${area}` : ""}${!enVerbs[verb] ? ` verb=${verb}` : ""})`,
        );
      }
    }
    assert.deepEqual(missing, [], `Missing audit labels for: ${missing.join(", ")}`);
  });
});
