import { useApp } from "./app";
import { roleCaps, type Role } from "./roleCaps";
import type { Key } from "../i18n";

export type { Role } from "./roleCaps";

export const roleKey: Record<string, Key> = { admin: "roleAdmin", operator: "roleOperator", viewer: "roleViewer" };

/** Role-derived capabilities for the signed-in user. Unknown roles are treated as read-only. */
export function useCan() {
  const role = useApp().user.role as Role;
  return { role, ...roleCaps(role) };
}
