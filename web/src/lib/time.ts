// Relative times and day counts for the console. Takes the locale and the current time as arguments.
// No imports, so the Node tests in web/tests can load this file directly.
export function relTimeIn(iso: string | undefined, locale: string, now: number): string {
  if (!iso) return "–";
  const diff = (now - Date.parse(iso)) / 1000;
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
  const abs = Math.abs(diff);
  const sign = diff > 0 ? -1 : 1;
  if (abs < 45) return rtf.format(0, "second");
  if (abs < 3600) return rtf.format(sign * Math.round(abs / 60), "minute");
  if (abs < 86400) return rtf.format(sign * Math.round(abs / 3600), "hour");
  if (abs < 86400 * 30) return rtf.format(sign * Math.round(abs / 86400), "day");
  return new Date(iso).toLocaleDateString(locale);
}

export function daysUntil(iso: string | undefined, now = Date.now()): number | null {
  if (!iso) return null;
  const t = Date.parse(iso);
  return Number.isNaN(t) ? null : Math.floor((t - now) / 86400000);
}
