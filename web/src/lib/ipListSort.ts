// Sorting for the IP lists page, kept out of the component so it can be unit tested.
import type { IpList } from "../api";

/** Entries of a list: IP lists fed from a URL keep them in a file and report only the count. */
export const countOf = (r: IpList) => r.item_count ?? r.items?.length ?? 0;
export const updatedOf = (r: IpList) => (r.source_url ? r.fetched_at : r.updated_at);
export interface IpListSort { key: "name" | "entries" | "updated"; dir: 1 | -1 }

// Lists without an update time stay last in both directions.
export function sortIpLists(a: IpList, b: IpList, s: IpListSort): number {
  if (s.key === "name") return a.name.localeCompare(b.name) * s.dir;
  if (s.key === "entries") return (countOf(a) - countOf(b)) * s.dir;
  const ua = updatedOf(a);
  const ub = updatedOf(b);
  if (!ua || !ub) return (ua ? 0 : 1) - (ub ? 0 : 1);
  return (ua < ub ? -1 : ua > ub ? 1 : 0) * s.dir;
}
