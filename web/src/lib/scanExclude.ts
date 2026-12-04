// Entries of the automatic bans' scanner exclusions (scan_exclude): a domain, or a domain
// and a path prefix ("app.example.com/api/auth/"). Mirrors normalizeScanExclude in
// control/internal/autoban/scanexclude.go; the server has the final word.
// No imports, so the Node tests in web/tests can load this file directly.
const label = "[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?";
const domain = new RegExp(`^(\\*\\.)?(${label}\\.)*${label}$`);

// normalizeScanExclude returns the entry as the server stores it, or null when it is not
// a valid entry.
export function normalizeScanExclude(raw: string): string | null {
  const e = raw.trim().replace(/^https?:\/\//, "");
  if (!e) return null;
  const i = e.indexOf("/");
  const d = (i < 0 ? e : e.slice(0, i)).toLowerCase();
  let p = i < 0 ? "" : e.slice(i);
  if (d.length > 253 || !domain.test(d)) return null;
  if (p === "/") p = "";
  // logged paths are decoded, so a percent-encoded prefix could never match
  // eslint-disable-next-line no-control-regex
  if (p.length > 200 || /[\x00-\x20\x7f?#%]/.test(p)) return null;
  return d + p;
}

export const isScanExclude = (raw: string) => normalizeScanExclude(raw) !== null;
