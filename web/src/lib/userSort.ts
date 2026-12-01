// Sorting for the Users page, kept out of the component so it can be unit tested.
import type { User } from "../api";
import type { Role } from "./rbac";

export type UserSort = { key: "name" | "role" | "lastLogin"; dir: 1 | -1 };

const RANK: Record<Role, number> = { viewer: 1, operator: 2, admin: 3 };
const rank = (role: string): number | undefined => RANK[role as Role];

/**
 * Sorts by the same values the cells show. Users who never signed in, and roles this
 * console does not know, stay last in both directions.
 */
export function sortUsers(a: User, b: User, s: UserSort): number {
  if (s.key === "name") return (a.name || a.email).localeCompare(b.name || b.email) * s.dir;
  if (s.key === "role") {
    const ra = rank(a.role);
    const rb = rank(b.role);
    if (ra === undefined || rb === undefined) return (ra === undefined ? 1 : 0) - (rb === undefined ? 1 : 0);
    return (ra - rb) * s.dir;
  }
  const la = a.last_login_at;
  const lb = b.last_login_at;
  if (!la || !lb) return (la ? 0 : 1) - (lb ? 0 : 1);
  return (la < lb ? -1 : la > lb ? 1 : 0) * s.dir;
}

/** Ascending -> descending -> original order. */
export function toggleSort(cur: UserSort | null, key: UserSort["key"]): UserSort | null {
  if (cur?.key !== key) return { key, dir: 1 };
  return cur.dir === 1 ? { key, dir: -1 } : null;
}
