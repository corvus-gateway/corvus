import type { AlertRuleInfo, AlertSettings } from "../api";

/**
 * Whether the rules form differs from the saved settings. A rule with no saved entry
 * counts as its default, so switching a rule on and back off is not a change.
 */
export function alertRulesDirty(form: AlertSettings, saved: AlertSettings, infos: Pick<AlertRuleInfo, "id" | "default">[]): boolean {
  const norm = (x: AlertSettings) => JSON.stringify({
    ...x,
    rules: Object.fromEntries(infos.map((r) => [r.id, x.rules[r.id] ?? r.default])),
  });
  return norm(form) !== norm(saved);
}
