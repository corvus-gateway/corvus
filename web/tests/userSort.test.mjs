import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { sortUsers, toggleSort } from "../src/lib/userSort.ts";

const user = (id, name, email, role, lastLogin) => ({
  id, name, email, role, ...(lastLogin === undefined ? {} : { last_login_at: lastLogin }),
});

const admin = user(1, "Ada", "ada@example.com", "admin", "2026-10-01T00:00:00Z");
const viewer = user(2, "", "zoe@example.com", "viewer", "2026-11-01T00:00:00Z");
const operator = user(3, "grace", "grace@example.com", "operator", undefined);
const unknown = user(4, "Bo", "bo@example.com", "owner", undefined);

const all = [admin, viewer, operator, unknown];
const sorted = (key, dir = 1) => [...all].sort((a, b) => sortUsers(a, b, { key, dir }));
const ids = (rows) => rows.map((u) => u.id);

describe("sortUsers", () => {
  it("sorts names by the text the Name cell shows", () => {
    // Locale order: Ada, Bo, grace, zoe@example.com (the row with no name shows its email).
    assert.deepEqual(ids(sorted("name")), [1, 4, 3, 2]);
    assert.deepEqual(ids(sorted("name", -1)), [2, 3, 4, 1]);
  });

  it("falls back to the email when the name is empty", () => {
    const rows = [user(1, "", "a@example.com", "viewer", undefined), user(2, "Zed", "z@example.com", "viewer", undefined)];
    assert.deepEqual(ids([...rows].sort((a, b) => sortUsers(a, b, { key: "name", dir: 1 }))), [1, 2]);
  });

  it("ranks roles admin > operator > viewer and keeps unknown roles at the bottom", () => {
    assert.deepEqual(ids(sorted("role")), [2, 3, 1, 4]);
    assert.deepEqual(ids(sorted("role", -1)), [1, 3, 2, 4]);
  });

  it("sorts last sign-in and keeps users who never signed in last in both directions", () => {
    assert.deepEqual(ids(sorted("lastLogin")), [1, 2, 3, 4]);
    assert.deepEqual(ids(sorted("lastLogin", -1)), [2, 1, 3, 4]);
  });

  it("keeps users that never signed in in their original order", () => {
    const rows = [user(1, "A", "a@example.com", "viewer", undefined), user(2, "B", "b@example.com", "viewer", undefined)];
    assert.deepEqual(ids([...rows].sort((a, b) => sortUsers(a, b, { key: "lastLogin", dir: -1 }))), [1, 2]);
  });
});

describe("toggleSort", () => {
  it("goes ascending -> descending -> original order", () => {
    const asc = toggleSort(null, "name");
    assert.deepEqual(asc, { key: "name", dir: 1 });
    assert.deepEqual(toggleSort(asc, "name"), { key: "name", dir: -1 });
    assert.equal(toggleSort({ key: "name", dir: -1 }, "name"), null);
  });

  it("starts ascending when another column is active", () => {
    assert.deepEqual(toggleSort({ key: "name", dir: -1 }, "lastLogin"), { key: "lastLogin", dir: 1 });
  });
});
