/**
 * Index of the radio button that should be checked and focused after `key` is pressed in a
 * radio group of `count` enabled options, following the ARIA radio group pattern
 * (Right/Down next, Left/Up previous, both wrap). `current` is -1 when none is checked.
 * Returns null when the key does not move between options.
 */
export function nextRadioIndex(key: string, current: number, count: number): number | null {
  if (count <= 0 || current < -1 || current >= count) return null;
  switch (key) {
    case "ArrowRight": case "ArrowDown": return (current + 1) % count;
    case "ArrowLeft": case "ArrowUp": return current <= 0 ? count - 1 : current - 1;
    default: return null;
  }
}

/**
 * Index of the tab that should get focus after `key` is pressed on the tab at `current`,
 * following the ARIA tabs pattern (Left/Right wrap around, Home/End jump to the ends).
 * Returns null when the key does not move between tabs.
 */
export function nextTabIndex(key: string, current: number, count: number): number | null {
  if (count <= 0 || current < 0 || current >= count) return null;
  switch (key) {
    case "ArrowRight": return (current + 1) % count;
    case "ArrowLeft": return (current - 1 + count) % count;
    case "Home": return 0;
    case "End": return count - 1;
    default: return null;
  }
}
