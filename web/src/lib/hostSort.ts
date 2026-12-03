// Sorting for the Proxy hosts and Redirection hosts lists, kept out of the component so it can be unit tested.
export interface HostSort { key: "domain" | "updated"; dir: 1 | -1 }

export interface SortableHost {
  domains: string[];
  updated_at: string;
}

/** Sorts hosts by their first domain, or by updated_at compared as a string. */
export function sortHosts(a: SortableHost, b: SortableHost, sort: HostSort): number {
  const k = sort.key === "domain" ? (h: SortableHost) => h.domains[0] ?? "" : (h: SortableHost) => h.updated_at ?? "";
  return (sort.key === "domain" ? k(a).localeCompare(k(b)) : k(a) < k(b) ? -1 : k(a) > k(b) ? 1 : 0) * sort.dir;
}

/**
 * The next sort state after a click on a column header. Unlike toggleSort in sort.ts, Last updated starts
 * newest-first: updated goes descending, ascending, then back to the original order; domain goes ascending,
 * descending, then back. Clicking another column starts that column's own cycle.
 */
export function toggleHostSort(cur: HostSort | null, key: HostSort["key"]): HostSort | null {
  return cur?.key !== key ? { key, dir: key === "updated" ? -1 : 1 } : cur.dir === (key === "updated" ? -1 : 1) ? { key, dir: cur.dir === 1 ? -1 : 1 } : null;
}
