/** Copies text to the clipboard. Where the Clipboard API is missing (plain HTTP) or refused, the
 *  copy command writes it through the copy event instead: nothing is selected and focus stays
 *  where it is. The refusal arrives later, when the user may have moved on (opened the next
 *  menu, say); selecting a hidden field then would take focus away and close what they opened. */
export async function copyText(s: string): Promise<boolean> {
  try { await navigator.clipboard.writeText(s); return true; } catch {
    let wrote = false;
    const onCopy = (e: ClipboardEvent) => {
      if (!e.clipboardData) return;
      e.clipboardData.setData("text/plain", s);
      e.preventDefault();
      wrote = true;
    };
    document.addEventListener("copy", onCopy);
    try { return document.execCommand("copy") && wrote; } catch { return false; } finally { document.removeEventListener("copy", onCopy); }
  }
}
