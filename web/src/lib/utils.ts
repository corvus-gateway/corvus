import { localeTag, numberLocale, type Lang } from "../i18n";
import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";
import { toMs, fmtNum as fmtNumIn, fmtCompact as fmtCompactIn } from "./units";
import { relTime as relTimeIn, fmtDateTime as fmtDateTimeIn } from "./time";

export { toMs, fmtBytes, fmtMs, fmtUptime } from "./units";
export { daysUntil, fmtClock } from "./time";

export const cn = (...v: ClassValue[]) => twMerge(clsx(v));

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

export async function copyText(s: string): Promise<boolean> {
  try { await navigator.clipboard.writeText(s); return true; } catch {
    try {
      const ta = document.createElement("textarea");
      ta.value = s; ta.style.position = "fixed"; ta.style.opacity = "0";
      document.body.appendChild(ta); ta.select();
      const ok = document.execCommand("copy"); ta.remove(); return ok;
    } catch { return false; }
  }
}

/** A random password from characters that are easy to tell apart. */
export function genPassword(len = 20): string {
  const chars = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%^&*-_";
  const buf = new Uint32Array(len);
  crypto.getRandomValues(buf);
  return Array.from(buf, (n) => chars[n % chars.length]).join("");
}
