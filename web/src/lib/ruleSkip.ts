/** Checks a "skip" security rule leaves out (validate.skipFeatures in corvus-control). */

/** Attack-pattern categories of the gateway's request-line check (validate.ExploitCategories). */
export const EXPLOIT_CATEGORIES = ["traversal", "dotfile", "scanner", "sqli", "xss", "lfi", "php-cgi", "php-code", "log4shell"] as const;

/** Body signature ids (rule bundle) and results of bodies that could not be inspected. */
export const SIGNATURE_RE = /^(?:[a-z0-9][a-z0-9-]{0,63}|too_large)$/;

export type SkipScope = "none" | "all" | "some";
export interface SkipState {
  challenge: boolean;
  exploits: SkipScope; categories: string[];
  body: SkipScope; signatures: string[];
}

const scopeOf = (list: string[], kind: string): [SkipScope, string[]] => {
  if (list.includes(kind)) return ["all", []];
  const parts = list.filter((f) => f.startsWith(kind + ":")).map((f) => f.slice(kind.length + 1));
  return [parts.length ? "some" : "none", parts];
};

export function fromSkip(list: readonly string[] | null | undefined): SkipState {
  const l = [...(list ?? [])];
  const [exploits, categories] = scopeOf(l, "exploits");
  const [body, signatures] = scopeOf(l, "body");
  return { challenge: l.includes("challenge"), exploits, categories, body, signatures };
}

export function toSkip(s: SkipState): string[] {
  const out: string[] = [];
  if (s.challenge) out.push("challenge");
  if (s.exploits === "all") out.push("exploits");
  else if (s.exploits === "some") out.push(...s.categories.map((c) => `exploits:${c}`));
  if (s.body === "all") out.push("body");
  else if (s.body === "some") out.push(...s.signatures.map((c) => `body:${c}`));
  return out;
}

/** Signature ids typed as a list ("react2shell, log4shell"): trimmed, lower case, without duplicates. */
export const parseSignatures = (text: string): string[] =>
  [...new Set(text.split(/[\s,]+/).map((s) => s.trim().toLowerCase()).filter(Boolean))];

/** Results of bodies that could not be inspected completely: never skipped, by rules or
 * exceptions (detections.Evasion in corvus-control; possible evasion attempts). */
export const EVASION_RESULTS = ["unreadable", "items-overflow", "unsupported-charset", "unparsed-json", "regex-error", "multipart-anomaly"] as const;
export const evasionIn = (s: SkipState): string[] => (s.body === "some" ? s.signatures.filter((x) => (EVASION_RESULTS as readonly string[]).includes(x)) : []);

/** Problem with a skip list for the form: "required" (nothing chosen), "signature" (an id
 * that cannot exist) or "evasion" (a result that is never skipped). */
export function skipError(s: SkipState): "required" | "signature" | "evasion" | null {
  if (s.signatures.some((x) => !SIGNATURE_RE.test(x))) return s.body === "some" ? "signature" : null;
  if (evasionIn(s).length) return "evasion";
  return toSkip(s).length ? null : "required";
}
