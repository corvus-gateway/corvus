// Sorting for the Certificates page, kept out of the component so it can be unit tested.
import type { Certificate } from "../api";

export interface CertSort { key: "name" | "expires"; dir: 1 | -1 }

// Certificates without an expiry date stay last in both directions.
export function sortCerts(a: Certificate, b: Certificate, s: CertSort): number {
  if (s.key === "name") return a.name.localeCompare(b.name) * s.dir;
  if (!a.not_after || !b.not_after) return (a.not_after ? 0 : 1) - (b.not_after ? 0 : 1);
  return (a.not_after < b.not_after ? -1 : a.not_after > b.not_after ? 1 : 0) * s.dir;
}
