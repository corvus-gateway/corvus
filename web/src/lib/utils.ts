import { localeTag, numberLocale, type Lang } from "../i18n";
import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";
import { toMs, fmtNum as fmtNumIn, fmtCompact as fmtCompactIn } from "./units";

export { toMs, fmtBytes, fmtMs, fmtUptime } from "./units";

export const cn = (...v: ClassValue[]) => twMerge(clsx(v));

export function fmtNum(n: number | null | undefined, digits = 0): string {
  return fmtNumIn(n, digits, numberLocale());
}

export function fmtCompact(n: number | null | undefined): string {
  return fmtCompactIn(n, numberLocale());
}

export function relTime(iso: string | undefined, lang: Lang): string {
  if (!iso) return "–";
  const diff = (Date.now() - Date.parse(iso)) / 1000;
  const rtf = new Intl.RelativeTimeFormat(localeTag(lang), { numeric: "auto" });
  const abs = Math.abs(diff);
  const sign = diff > 0 ? -1 : 1;
  if (abs < 45) return rtf.format(0, "second");
  if (abs < 3600) return rtf.format(sign * Math.round(abs / 60), "minute");
  if (abs < 86400) return rtf.format(sign * Math.round(abs / 3600), "hour");
  if (abs < 86400 * 30) return rtf.format(sign * Math.round(abs / 86400), "day");
  return new Date(iso).toLocaleDateString(localeTag(lang));
}

export function fmtDateTime(iso: string | number | undefined, lang: Lang): string {
  if (iso == null || iso === "") return "–";
  const d = typeof iso === "number" ? new Date(toMs(iso)) : new Date(iso);
  if (Number.isNaN(d.getTime())) return "–";
  return d.toLocaleString(localeTag(lang), { dateStyle: "medium", timeStyle: "medium" });
}

export function daysUntil(iso: string | undefined): number | null {
  if (!iso) return null;
  const t = Date.parse(iso);
  return Number.isNaN(t) ? null : Math.floor((t - Date.now()) / 86400000);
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

/** HH:MM(:SS) in 24h, independent of locale quirks (ko-KR renders "13시 3분"). */
export function fmtClock(ms: number, seconds = true): string {
  const d = new Date(ms);
  const p = (n: number) => String(n).padStart(2, "0");
  return `${p(d.getHours())}:${p(d.getMinutes())}${seconds ? ":" + p(d.getSeconds()) : ""}`;
}
