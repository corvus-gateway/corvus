import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { keepEdit } from "../src/lib/formSync.ts";

describe("keepEdit", () => {
  it("takes the server value on the first load", () => {
    assert.equal(keepEdit("", undefined, "X-Real-IP"), "X-Real-IP");
    assert.deepEqual(keepEdit([], undefined, ["10.0.0.0/8"]), ["10.0.0.0/8"]);
  });

  it("takes the new server value while the field has no unsaved edit", () => {
    assert.equal(keepEdit("not_found", "not_found", "redirect"), "redirect");
    assert.deepEqual(keepEdit(["10.0.0.0/8"], ["10.0.0.0/8"], ["10.0.0.0/8", "192.0.2.0/24"]), ["10.0.0.0/8", "192.0.2.0/24"]);
  });

  it("keeps an unsaved edit when the data is loaded again", () => {
    // e.g. Network: "Refresh list" reloads the page data while a trusted proxy was added but not saved
    assert.deepEqual(keepEdit(["10.0.0.0/8"], [], []), ["10.0.0.0/8"]);
    // e.g. Block & error pages: saving the block page reloads the unknown hosts card
    assert.equal(keepEdit("redirect", "not_found", "not_found"), "redirect");
    assert.equal(keepEdit("https://www.example.com/", "", ""), "https://www.example.com/");
  });

  it("compares objects by content, not identity", () => {
    const pp = { enabled: false, http_port: 8080, https_port: 8443, trusted: [] };
    const next = { ...pp, trusted: ["10.0.0.0/8"] };
    assert.equal(keepEdit({ ...pp }, { ...pp }, next), next);
    const edited = { ...pp, enabled: true };
    assert.equal(keepEdit(edited, { ...pp }, next), edited);
  });
});
