export function toMs(t: number | string): number {
  if (typeof t === "number") return t > 1e12 ? t : t * 1000;
  const n = Number(t);
  if (!Number.isNaN(n)) return n > 1e12 ? n : n * 1000;
  return Date.parse(t);
}

/** Format a number with a fixed number of decimals in the console's locale, without grouping. */
export function fmtFixed(n: number | null | undefined, digits: number, locale = "en-US"): string {
  if (n == null || Number.isNaN(n)) return "–";
  // Round with toFixed so English output stays exactly as before; Intl only supplies the decimal mark.
  return Number(n.toFixed(digits)).toLocaleString(locale, {
    minimumFractionDigits: digits, maximumFractionDigits: digits, useGrouping: false,
  });
}

export function fmtBytes(n: number | null | undefined, locale = "en-US"): string {
  if (n == null || Number.isNaN(n)) return "–";
  const u = ["B", "KB", "MB", "GB", "TB"];
  let i = 0; let v = n;
  while (Math.abs(v) >= 1024 && i < u.length - 1) { v /= 1024; i++; }
  // Round at the precision the value will actually be shown with before deciding
  // whether to promote the unit: 1023.6 KB displays as 1024 KB (0 decimals), so
  // it belongs to MB; 99.97 KB displays as 100 KB (not 100.0 KB).
  const digitsFor = (x: number) => Math.abs(x) >= 100 ? 0 : 1;
  let shown = Number(v.toFixed(1));
  let digits = i === 0 ? 0 : digitsFor(shown);
  shown = Number(v.toFixed(digits));
  if (i < u.length - 1 && Math.abs(shown) >= 1024) {
    i += 1;
    v = n / 1024 ** i;
    shown = Number(v.toFixed(1));
    digits = digitsFor(shown);
    shown = Number(v.toFixed(digits));
  }
  return `${fmtFixed(shown, digits, locale)} ${u[i]}`;
}

export function fmtMs(n: number | null | undefined, locale = "en-US"): string {
  if (n == null || Number.isNaN(n)) return "–";
  // 999.6 ms rounds to 1000 ms, so move to seconds first.
  if (n >= 999.5) return fmtFixed(n / 1000, 2, locale) + " s";
  return fmtFixed(n, 0, locale) + " ms";
}

export function fmtUptime(s: number): string {
  const d = Math.floor(s / 86400), h = Math.floor((s % 86400) / 3600), m = Math.floor((s % 3600) / 60);
  if (d) return `${d}d ${h}h`;
  if (h) return `${h}h ${m}m`;
  return `${m}m ${Math.floor(s % 60)}s`;
}

export function fmtNum(n: number | null | undefined, digits = 0, locale = "en-US"): string {
  if (n == null || Number.isNaN(n)) return "–";
  return n.toLocaleString(locale, { maximumFractionDigits: digits });
}

export function fmtCompact(n: number | null | undefined, locale = "en-US"): string {
  if (n == null || Number.isNaN(n)) return "–";
  const a = Math.abs(n);
  if (a < 1e4) return fmtNum(n, a < 10 && n % 1 ? 1 : 0, locale);
  // Round first: 999,950 rounds to "1000.0" K, which belongs to the next unit (1M).
  const units: [number, string][] = [[1e3, "K"], [1e6, "M"], [1e9, "B"]];
  let i = a >= 1e9 ? 2 : a >= 1e6 ? 1 : 0;
  let shown = Number((n / units[i][0]).toFixed(1));
  if (i < units.length - 1 && Math.abs(shown) >= 1000) {
    i += 1;
    shown = Number((n / units[i][0]).toFixed(1));
  }
  return shown.toLocaleString(locale, { maximumFractionDigits: 1, useGrouping: false }) + units[i][1];
}
