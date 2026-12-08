import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { describe, it } from "node:test";

const src = (rel) => readFileSync(new URL(`../src/${rel}`, import.meta.url), "utf8");

describe("CertificateDeleteDialog", () => {
  it("does not show the 'in use' text for an unused certificate", () => {
    const dialog = src("components/CertificateDeleteDialog.tsx");
    assert.doesNotMatch(
      dialog,
      /let description = t\("deleteCertDesc"\)/,
      "the default description must not be the 'Certificates in use cannot be deleted.' text",
    );
    assert.match(
      dialog,
      /let description = t\("deleteCertUnused"\)/,
      "an unused certificate needs its own description",
    );
  });

  it("defines the unused-certificate text in en and ko", () => {
    assert.match(src("locales/en.ts"), /deleteCertUnused: "/, "en.ts is missing deleteCertUnused");
    assert.match(src("locales/ko.ts"), /deleteCertUnused: "/, "ko.ts is missing deleteCertUnused");
  });
});
