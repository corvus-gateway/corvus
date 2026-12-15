// Sorting for the Sign-in users page, kept out of the component so it can be unit tested.
import type { SigninUser } from "../api";

export interface SigninUserSort { key: "username" | "lastLogin"; dir: 1 | -1 }

/**
 * Sorts by the same values the cells show. Users who never signed in stay last in both directions.
 */
export function sortSigninUsers(a: SigninUser, b: SigninUser, s: SigninUserSort): number {
  if (s.key === "username") return a.username.localeCompare(b.username) * s.dir;
  const la = a.last_login_at;
  const lb = b.last_login_at;
  if (!la || !lb) return (la ? 0 : 1) - (lb ? 0 : 1);
  return (la < lb ? -1 : la > lb ? 1 : 0) * s.dir;
}

export interface SigninGroupSort { key: "name" | "members" | "hosts"; dir: 1 | -1 }

export interface SortableSigninGroup { name: string; user_ids: number[]; hosts: number }

/** Sorts groups by the values the cells show: name, member count or host count. */
export function sortSigninGroups(a: SortableSigninGroup, b: SortableSigninGroup, s: SigninGroupSort): number {
  if (s.key === "name") return a.name.localeCompare(b.name) * s.dir;
  if (s.key === "members") return (a.user_ids.length - b.user_ids.length) * s.dir;
  return (a.hosts - b.hosts) * s.dir;
}
