/** Latest and highest value of each series of a time chart, for its text alternative. */
export function chartSummary(
  points: readonly { v: Record<string, number> }[], series: readonly { key: string; label: string }[],
): { label: string; last: number; max: number }[] {
  return series.map((s) => {
    const vals = points.map((p) => p.v[s.key] ?? 0);
    return { label: s.label, last: vals.length ? vals[vals.length - 1] : 0, max: vals.length ? Math.max(...vals) : 0 };
  });
}
