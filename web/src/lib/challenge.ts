import type { Key, TFn } from "../i18n";

// Challenge limits (control/internal/validate/rules.go).
export const CH_DIFFICULTY = { min: 12, max: 24, def: 16 } as const;
export const CH_TTLS = [300, 1800, 3600, 21600, 86400, 259200, 604800] as const;

export const DIFFICULTY_OPTIONS = Array.from(
  { length: CH_DIFFICULTY.max - CH_DIFFICULTY.min + 1 },
  (_, i) => CH_DIFFICULTY.min + i,
);

const ttlKeys: Record<number, Key> = {
  300: "chTtl5m",
  1800: "chTtl30m",
  3600: "chTtl1h",
  21600: "chTtl6h",
  86400: "chTtl24h",
  259200: "chTtl3d",
  604800: "chTtl7d",
};

export const ttlLabel = (t: TFn, s: number): string =>
  ttlKeys[s] ? t(ttlKeys[s]) : t("chTtlSeconds", { n: s });
