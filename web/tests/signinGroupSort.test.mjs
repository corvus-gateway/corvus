import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { sortSigninGroups } from "../src/lib/signinUserSort.ts";

const group = (name, members, hosts) => ({ name, user_ids: Array(members).fill(0), hosts });

const family = group("Family", 4, 1);
const team = group("Team", 2, 3);
const customers = group("Customers", 9, 0);
const all = [family, team, customers];
const sorted = (key, dir = 1) => [...all].sort((a, b) => sortSigninGroups(a, b, { key, dir }));
const names = (rows) => rows.map((g) => g.name);

describe("sortSigninGroups", () => {
  it("sorts names in ascending and descending order", () => {
    assert.deepEqual(names(sorted("name")), ["Customers", "Family", "Team"]);
    assert.deepEqual(names(sorted("name", -1)), ["Team", "Family", "Customers"]);
  });

  it("sorts by member count", () => {
    assert.deepEqual(names(sorted("members")), ["Team", "Family", "Customers"]);
    assert.deepEqual(names(sorted("members", -1)), ["Customers", "Family", "Team"]);
  });

  it("sorts by host count", () => {
    assert.deepEqual(names(sorted("hosts")), ["Customers", "Family", "Team"]);
    assert.deepEqual(names(sorted("hosts", -1)), ["Team", "Family", "Customers"]);
  });

  it("leaves the original order when no sort is applied", () => {
    assert.deepEqual(names(all), ["Family", "Team", "Customers"]);
  });
});
