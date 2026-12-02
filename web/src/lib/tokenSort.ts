// Sorting for the API tokens page, kept out of the component so it can be unit tested.
export interface TokenSort { key: "name" | "lastUsed" | "expires"; dir: 1 | -1 }

export interface SortableToken {
  name: string;
  last_used_at: string | null;
  expires_at: string | null;
}

/**
 * Sorts API tokens by name, last-used time, or expiry.
 * Tokens that were never used or have no expiry stay last in both directions.
 */
export function sortTokens(a: SortableToken, b: SortableToken, s: TokenSort): number {
  if (s.key === "name") return a.name.localeCompare(b.name) * s.dir;
  const av = s.key === "lastUsed" ? a.last_used_at : a.expires_at;
  const bv = s.key === "lastUsed" ? b.last_used_at : b.expires_at;
  if (!av || !bv) return (av ? 0 : 1) - (bv ? 0 : 1);
  return (av < bv ? -1 : av > bv ? 1 : 0) * s.dir;
}
