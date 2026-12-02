import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { sortSigninUsers } from "../src/lib/signinUserSort.ts";

const user = (id, username, lastLogin) => ({ id, username, last_login_at: lastLogin });

const ada = user(1, "Ada", "2026-10-01T00:00:00Z");
const zoe = user(2, "zoe", "2026-11-01T00:00:00Z");
const grace = user(3, "grace", null);
const bo = user(4, "Bo", null);

const all = [ada, zoe, grace, bo];
const sorted = (key, dir = 1) => [...all].sort((a, b) => sortSigninUsers(a, b, { key, dir }));
const ids = (rows) => rows.map((u) => u.id);

describe("sortSigninUsers", () => {
  it("sorts usernames in ascending and descending order", () => {
    // Locale order: Ada, Bo, grace, zoe.
    assert.deepEqual(ids(sorted("username")), [1, 4, 3, 2]);
    assert.deepEqual(ids(sorted("username", -1)), [2, 3, 4, 1]);
  });

  it("sorts last sign-in and keeps users who never signed in last in both directions", () => {
    assert.deepEqual(ids(sorted("lastLogin")), [1, 2, 3, 4]);
    assert.deepEqual(ids(sorted("lastLogin", -1)), [2, 1, 3, 4]);
  });

  it("keeps users that never signed in in their original order", () => {
    const rows = [user(1, "A", null), user(2, "B", null)];
    assert.deepEqual(ids([...rows].sort((a, b) => sortSigninUsers(a, b, { key: "lastLogin", dir: -1 }))), [1, 2]);
  });
});
