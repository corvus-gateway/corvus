// IP and CIDR checks for IP list entries and ip.src rule values.
// No imports, so the Node tests in web/tests can load this file directly.
const v4 = /^(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}$/;
export function isV6(raw: string) {
  if (!/^[0-9a-fA-F:.]+$/.test(raw) || !raw.includes(":")) return false;
  let s = raw;
  const lc = s.lastIndexOf(":");
  const last = s.slice(lc + 1);
  if (last.includes(".")) { if (!v4.test(last)) return false; s = s.slice(0, lc + 1) + "0:0"; }
  const halves = s.split("::");
  if (halves.length > 2) return false;
  const parts = halves.flatMap((h) => (h ? h.split(":") : []));
  if (!parts.every((p) => /^[0-9a-fA-F]{1,4}$/.test(p))) return false;
  return halves.length === 2 ? parts.length < 8 : parts.length === 8;
}
export function isIpOrCidr(raw: string): boolean {
  const s = raw.trim();
  const [ip, bits, extra] = s.split("/");
  if (extra !== undefined || !ip) return false;
  const six = ip.includes(":");
  if (six ? !isV6(ip) : !v4.test(ip)) return false;
  if (bits === undefined) return true;
  if (!/^\d{1,3}$/.test(bits)) return false;
  return Number(bits) <= (six ? 128 : 32);
}
export const isListRef = (v: string) => /^list:\d+$/.test(v);
// Request-log search text for a client key of an alert: an IPv4 address as is, an IPv6
// /64 key ("2001:db8:1:2::/64") as the start its addresses share in the log
// ("2001:db8:1:2:"). A /64 whose third or fourth group is zero is searched by what
// stays before "::" (wider than the /64).
export function logQueryFor(key: string): string {
  const m = /^([0-9a-fA-F:]+)::\/64$/.exec(key);
  if (!m) return key;
  return m[1].split(":").length === 4 ? m[1] + ":" : m[1];
}
