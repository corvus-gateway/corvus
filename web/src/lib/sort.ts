// Column sort state shared by the list pages.
export interface SortState<K extends string> { key: K; dir: 1 | -1 }

/** Ascending -> descending -> original order. */
export function toggleSort<K extends string>(cur: SortState<K> | null, key: K): SortState<K> | null {
  if (cur?.key !== key) return { key, dir: 1 };
  return cur.dir === 1 ? { key, dir: -1 } : null;
}
