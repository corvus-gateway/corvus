/** Latest and highest value of each series of a time chart, for its text alternative. */
export function chartSummary(
  points: readonly { v: Record<string, number> }[], series: readonly { key: string; label: string }[],
): { label: string; last: number; max: number }[] {
  return series.map((s) => {
    const vals = points.map((p) => p.v[s.key] ?? 0);
    return { label: s.label, last: vals.length ? vals[vals.length - 1] : 0, max: vals.length ? Math.max(...vals) : 0 };
  });
}

/** The curve segments through pts, without the leading move to pts[0]. */
export function curveSegments(pts: [number, number][]): string {
  const segs: string[] = [];
  for (let i = 0; i < pts.length - 1; i++) {
    const [x0, y0] = pts[i], [x1, y1] = pts[i + 1];
    const cx = (x0 + x1) / 2;
    segs.push(`C${cx},${y0} ${cx},${y1} ${x1},${y1}`);
  }
  return segs.join(" ");
}

/** The full path through pts: `M` at the first point and the curve segments. */
export function smoothPath(pts: [number, number][]): string {
  if (pts.length < 2) return pts.length ? `M${pts[0][0]},${pts[0][1]}` : "";
  return `M${pts[0][0]},${pts[0][1]} ${curveSegments(pts)}`;
}
