// Sorting for the Rate limits page, kept out of the component so it can be unit tested.
import type { RateLimit } from "../api";

export interface RateLimitSort { key: "name" | "rps" | "hosts"; dir: 1 | -1 }

/** The policy's rate in requests per second (a per-minute rate divided by 60). */
export function ratePerSecond(r: Pick<RateLimit, "requests_per_second" | "requests_per_minute">): number {
  return r.requests_per_minute ? r.requests_per_minute / 60 : r.requests_per_second;
}

/** The policy's rate as shown: "10 r/s" or "30 r/m". */
export function rateLabel(r: Pick<RateLimit, "requests_per_second" | "requests_per_minute">): string {
  return r.requests_per_minute ? `${r.requests_per_minute} r/m` : `${r.requests_per_second} r/s`;
}

// Policies without a host count stay last in both directions.
export function sortRateLimits(a: RateLimit, b: RateLimit, s: RateLimitSort): number {
  if (s.key === "name") return a.name.localeCompare(b.name) * s.dir;
  if (s.key === "rps") return (ratePerSecond(a) - ratePerSecond(b)) * s.dir;
  if (a.hosts == null || b.hosts == null) return (a.hosts == null ? 1 : 0) - (b.hosts == null ? 1 : 0);
  return (a.hosts - b.hosts) * s.dir;
}
