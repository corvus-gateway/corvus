// Role-to-capability mapping, kept free of React imports so it can be unit tested.

/** Anything other than "admin" or "operator" (viewer, empty, unknown) is read-only. */
export function roleCaps(role: string): { isAdmin: boolean; can: boolean } {
  const isAdmin = role === "admin";
  return { isAdmin, can: isAdmin || role === "operator" };
}
