import { localeTag, numberLocale, type Lang } from "../i18n";
import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";
import { toMs, fmtBytes as fmtBytesIn, fmtMs as fmtMsIn, fmtNum as fmtNumIn, fmtCompact as fmtCompactIn, fmtFixed as fmtFixedIn } from "./units";
import { relTime as relTimeIn, fmtDateTime as fmtDateTimeIn } from "./time";

export { toMs, fmtUptime } from "./units";
export { daysUntil, fmtClock } from "./time";
export { copyText } from "./clipboard";
export { genPassword } from "./password";

export const cn = (...v: ClassValue[]) => twMerge(clsx(v));

export function fmtBytes(n: number | null | undefined): string {
  return fmtBytesIn(n, numberLocale());
}

export function fmtMs(n: number | null | undefined): string {
  return fmtMsIn(n, numberLocale());
}

/** Fixed-decimal number in the console locale, keeping trailing zeros. */
export function fmtFixed(n: number | null | undefined, digits: number): string {
  return fmtFixedIn(n, digits, numberLocale());
}

export function fmtNum(n: number | null | undefined, digits = 0): string {
  return fmtNumIn(n, digits, numberLocale());
}

export function fmtCompact(n: number | null | undefined): string {
  return fmtCompactIn(n, numberLocale());
}

/** Relative time of an ISO string or a numeric timestamp (seconds or ms, as toMs reads it). */
export function relTime(t: string | number | undefined, lang: Lang): string {
  const iso = typeof t === "number" ? new Date(toMs(t)).toISOString() : t;
  return relTimeIn(iso, localeTag(lang), Date.now());
}

/** Exact date and time of an ISO string or a numeric timestamp (seconds or ms, as toMs reads it). */
export function fmtDateTime(iso: string | number | undefined, lang: Lang): string {
  return fmtDateTimeIn(typeof iso === "number" ? toMs(iso) : iso, localeTag(lang));
}

export function download(name: string, content: string | Blob, type = "text/plain") {
  const blob = content instanceof Blob ? content : new Blob([content], { type });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url; a.download = name; a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
