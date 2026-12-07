// Role-to-capability mapping, kept free of React imports so it can be unit tested.

export type Role = "admin" | "operator" | "viewer";

/** Every console role, highest privilege first. */
export const ROLES: Role[] = ["admin", "operator", "viewer"];

/** Privilege rank: a higher number may do everything a lower one may. */
export const RANK: Record<Role, number> = { viewer: 1, operator: 2, admin: 3 };

/** Badge colour for each role. */
export const roleTone = { admin: "brand", operator: "info", viewer: "neutral" } as const;

/** Anything other than "admin" or "operator" (viewer, empty, unknown) is read-only. */
export function roleCaps(role: string): { isAdmin: boolean; can: boolean } {
  const isAdmin = role === "admin";
  return { isAdmin, can: isAdmin || role === "operator" };
}

/** Roles a creator may grant: a token cannot have more privileges than its creator. */
export function assignableRoles(myRole: string): Role[] {
  return ROLES.filter((r) => RANK[r] <= (RANK[myRole as Role] ?? 0));
}
