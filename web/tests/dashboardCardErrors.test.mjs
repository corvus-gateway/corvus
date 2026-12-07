import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const dashboard = readFileSync(new URL("../src/pages/Dashboard.tsx", import.meta.url), "utf8");

describe("Dashboard card error states", () => {
  it("imports ErrorBox and RefreshError from common", () => {
    assert.match(
      dashboard,
      /import\s*\{[^}]*\bErrorBox\b[^}]*\bRefreshError\b[^}]*\}\s*from\s*"\.\.\/components\/common"/,
      "Dashboard must import ErrorBox and RefreshError",
    );
  });

  for (const { name, res, emptyKey, missingKey } of [
    { name: "Live traffic", res: "ts", emptyKey: "noTrafficYet", missingKey: "comingSoon" },
    { name: "Recent activity", res: "audit", emptyKey: "noActivity", missingKey: "noActivity" },
    { name: "Expiring certificates", res: "certs", emptyKey: "noExpiring", missingKey: "noExpiring" },
  ]) {
    it(`${name} (${res}) shows ErrorBox on failed initial load and RefreshError on failed poll`, () => {
      assert.match(
        dashboard,
        new RegExp(`<RefreshError res=\\{${res}\\}`),
        `${name} card must render RefreshError for failed polls`,
      );
      const errBranch = new RegExp(
        `${res}\\.loading\\s*\\?[\\s\\S]*?${res}\\.error && !${res}\\.data && !${res}\\.missing\\s*\\?\\s*\\([\\s\\S]*?<ErrorBox error=\\{${res}\\.error\\} \\/>[\\s\\S]*?\\)\\s*:`,
      );
      assert.match(
        dashboard,
        errBranch,
        `${name} card must render ErrorBox before falling through to empty state when ${res}.error && !${res}.data && !${res}.missing`,
      );
      assert.match(
        dashboard,
        new RegExp(`t\\("${emptyKey}"\\)`),
        `${name} card must keep its ${emptyKey} empty state`,
      );
      assert.match(
        dashboard,
        new RegExp(`t\\("${missingKey}"\\)`),
        `${name} card must keep its ${missingKey} state when endpoint is missing`,
      );
    });
  }
});
