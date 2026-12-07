import type { Key, TFn } from "../i18n";

// Challenge settings shared by the security rule form and the under attack form.
// They match the server limits in control/internal/validate/rules.go
// (MinChallengeDifficulty / MaxChallengeDifficulty, MinChallengeTTL / MaxChallengeTTL).
export const CH_DIFFICULTY = { min: 12, max: 24, def: 16 } as const;

/** Pass lifetimes in seconds: 5 minutes to 7 days. */
export const CH_TTLS = [300, 1800, 3600, 21600, 86400, 259200, 604800] as const;

const ttlKeys: Record<number, Key> = { 300: "chTtl5m", 1800: "chTtl30m", 3600: "chTtl1h", 21600: "chTtl6h", 86400: "chTtl24h", 259200: "chTtl3d", 604800: "chTtl7d" };

/** Label of a pass lifetime; any value that is not listed in CH_TTLS shows its seconds. */
export const ttlLabel = (t: TFn, s: number) => (ttlKeys[s] ? t(ttlKeys[s]) : t("chTtlSeconds", { n: s }));
