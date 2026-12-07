import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { assignableRoles, roleCaps } from "../src/lib/roleCaps.ts";

describe("roleCaps", () => {
  it("lets admins do everything", () => {
    assert.deepEqual(roleCaps("admin"), { isAdmin: true, can: true });
  });

  it("lets operators edit but not administer", () => {
    assert.deepEqual(roleCaps("operator"), { isAdmin: false, can: true });
  });

  it("keeps viewers read-only", () => {
    assert.deepEqual(roleCaps("viewer"), { isAdmin: false, can: false });
  });

  it("treats an empty or unknown role as read-only", () => {
    assert.deepEqual(roleCaps(""), { isAdmin: false, can: false });
    assert.deepEqual(roleCaps("owner"), { isAdmin: false, can: false });
    assert.deepEqual(roleCaps("Admin"), { isAdmin: false, can: false });
  });

  it("offers a token creator only roles at or below their own", () => {
    const cases = [
      ["admin", ["admin", "operator", "viewer"]],
      ["operator", ["operator", "viewer"]],
      ["viewer", ["viewer"]],
      ["", []],
      ["owner", []],
    ];
    for (const [role, want] of cases) {
      assert.deepEqual(assignableRoles(role), want, `assignableRoles(${JSON.stringify(role)})`);
    }
  });
});
