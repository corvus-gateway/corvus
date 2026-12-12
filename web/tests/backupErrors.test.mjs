import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

// #773: the server rejects a file that is not a Corvus backup with one fixed sentence
// (backup.NotABackup). The console must know that exact message (the FIXED map in
// ErrorHint.tsx) and show it in every console language. The files are read as text:
// ErrorHint.tsx contains JSX, which node cannot load directly.
const read = (path) => readFileSync(new URL(path, import.meta.url), "utf8");

const goConst = /const NotABackup = ((?:"[^"]*"(?: \+\s*)?)+)/.exec(read("../../control/internal/backup/backup.go"));
const serverMessage = "invalid backup: " + [...goConst[1].matchAll(/"([^"]*)"/g)].map((m) => m[1]).join("");

const fixedBlock = /const FIXED: Record<string, Key> = \{([\s\S]*?)\n\};/.exec(read("../src/components/ErrorHint.tsx"))[1];
const fixed = Object.fromEntries([...fixedBlock.matchAll(/"([^"]+)": "(\w+)"/g)].map((m) => [m[1], m[2]]));

describe("not a Corvus backup message", () => {
  it("is mapped to a console key", () => {
    assert.match(serverMessage, /^invalid backup: this is not a backup downloaded from Corvus; choose a corvus-backup-/);
    assert.equal(fixed[serverMessage], "errNotABackup");
  });

  it("is translated into Korean and every console language", () => {
    assert.match(read("../src/locales/console.i18n.ts"), /^\s*errNotABackup: "[^"]*[가-힣]/m);
    for (const lang of ["en", "de", "es", "fr", "ja", "nl", "ru", "zh"]) {
      assert.match(read(`../src/locales/${lang}/console.ts`), /^\s*errNotABackup: "[^"]*corvus-backup-[^"]*\.tar\.gz/m, `${lang} has no errNotABackup text`);
    }
  });
});
