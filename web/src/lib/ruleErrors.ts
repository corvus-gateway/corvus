// Maps server-side field errors onto the rule editor's row keys.
import type { CondRow, RuleErrors } from "./rules";

/** Maps server field errors (e.g. `expression.groups[1][0].value`, `expression.groups.1.0.name`) onto editor keys. */
export function mapServerErrors(fields: { field: string; message: string }[], rows: CondRow[]): RuleErrors {
  const e: RuleErrors = {};
  // index of the first row of each group
  const starts: number[] = [];
  rows.forEach((r, i) => { if (i === 0 || r.or) starts.push(i); });
  const add = (k: string, msg: string) => { e[k] = e[k] ? `${e[k]} / ${msg}` : msg; };
  for (const f of fields) {
    if (!f.field) continue;
    const m = /groups\D*(\d+)\D+(\d+)(?:\]?\.?(\w+))?/.exec(f.field);
    if (m) {
      const idx = (starts[Number(m[1])] ?? -1) + Number(m[2]);
      if (idx >= 0 && idx < rows.length) { add(m[3] === "name" ? `rowName:${idx}` : `row:${idx}`, f.message); continue; }
    }
    if (f.field.startsWith("expression")) { add("expression", f.message); continue; }
    if (f.field === "scope" || f.field.startsWith("host_ids")) { add("host_ids", f.message); continue; }
    add(f.field.split(/[.[]/)[0], f.message);
  }
  return e;
}
