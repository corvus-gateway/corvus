// Keeping unsaved form edits across reloads; no imports so the Node tests can load it.

/**
 * What a form field shows after the server data it was filled from has been loaded again:
 * the new server value `next` while the field still shows `synced` (the server value it was
 * last filled from, undefined before the first load), else the field's own value `cur`, an
 * unsaved edit that a reload must not throw away. Values are compared as JSON.
 */
export function keepEdit<T>(cur: T, synced: T | undefined, next: T): T {
  return synced === undefined || JSON.stringify(cur) === JSON.stringify(synced) ? next : cur;
}
