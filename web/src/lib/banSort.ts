// Sorting for the Bans page, kept out of the component so it can be unit tested.
export interface BanSort { key: "offenses" | "since" | "expires"; dir: 1 | -1 }

export interface SortableBan {
  offenses: number;
  created_at: string;
  expires_at: string | null;
}

/** Permanent bans (expires_at null) sort as the latest possible expiry. */
export function sortBans(a: SortableBan, b: SortableBan, s: BanSort): number {
  if (s.key === "offenses") return (a.offenses - b.offenses) * s.dir;
  if (s.key === "since") return a.created_at.localeCompare(b.created_at) * s.dir;
  // Null is +infinity for expiry: last ascending, first descending.
  const av = a.expires_at, bv = b.expires_at;
  if (av === bv) return 0;
  if (av === null) return s.dir;
  if (bv === null) return -s.dir;
  return av.localeCompare(bv) * s.dir;
}
