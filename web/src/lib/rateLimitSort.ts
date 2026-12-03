// Sorting for the Rate limits page, kept out of the component so it can be unit tested.
import type { RateLimit } from "../api";

export interface RateLimitSort { key: "name" | "rps" | "hosts"; dir: 1 | -1 }

// Policies without a host count stay last in both directions.
export function sortRateLimits(a: RateLimit, b: RateLimit, s: RateLimitSort): number {
  if (s.key === "name") return a.name.localeCompare(b.name) * s.dir;
  if (s.key === "rps") return (a.requests_per_second - b.requests_per_second) * s.dir;
  if (a.hosts == null || b.hosts == null) return (a.hosts == null ? 1 : 0) - (b.hosts == null ? 1 : 0);
  return (a.hosts - b.hosts) * s.dir;
}
